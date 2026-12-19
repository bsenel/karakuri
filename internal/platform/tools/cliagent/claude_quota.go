package cliagent

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
)

// claudeExitError is the Claude Code CLI exiting non-zero. It is a type of its
// own so Delegate looks for a quota refusal only there, never in a failure to
// start or a configuration error; the wording is the one the audit log has
// always carried.
type claudeExitError struct {
	code   int
	stderr string
}

func (e *claudeExitError) Error() string {
	return fmt.Sprintf("claude_code: exit %d (stderr: %s)", e.code, e.stderr)
}

// claudePlanLimit is the CLI's plan-limit refusal, "you've hit your <window>
// limit · resets <time>". It copies planLimit in internal/platform/llm/claude.go,
// which this package does not import; change both together. The reset is what
// makes it a quota refusal: a limit that does not reset is a real failure.
var claudePlanLimit = regexp.MustCompile(`(?i)hit your [^.]{0,40}\blimit\b.*\bresets\b`)

// claudeReset reads the reset in three forms, each with the zone in parentheses
// optional:
//   - a time of day, "resets 4:20pm (Europe/Paris)", recorded on 2026-11-14;
//   - a month and day, "resets Nov 18, 12pm", which EB-012 (docs/roadmap.md)
//     quotes from a weekly refusal;
//   - a weekday, "resets Mon 12:00am", as the CLI's errors page showed the
//     weekly refusal when read on 2026-12-19.
//
// Any other form gives no time. The groups are month, day, weekday, hour,
// minute, am or pm, and zone.
var claudeReset = regexp.MustCompile(`(?i)\bresets\s+` +
	`(?:(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)\s+(\d{1,2}),\s*|(sun|mon|tue|wed|thu|fri|sat)\s+)?` +
	`(\d{1,2})(?::(\d{2}))?\s*(am|pm)(?:\s*\(([^()]+)\))?`)

// claudeMonths and claudeWeekdays give claudeReset's names, lower-cased.
var (
	claudeMonths = map[string]time.Month{
		"jan": time.January, "feb": time.February, "mar": time.March, "apr": time.April,
		"may": time.May, "jun": time.June, "jul": time.July, "aug": time.August,
		"sep": time.September, "oct": time.October, "nov": time.November, "dec": time.December,
	}
	claudeWeekdays = map[string]time.Weekday{
		"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
		"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
	}
)

// claudeWeeklyHorizon is the furthest a date or weekday reset may be: a weekly
// window resets within seven days, plus a day of slack.
const claudeWeeklyHorizon = 8 * 24 * time.Hour

// classifyClaudeExit names a non-zero exit whose stderr or last output holds
// the CLI's plan-limit refusal as the domain's rate limit, wrapping err so its
// message, with the last output, is kept. Any other err is returned unchanged.
//
// The reset comes from, in order: the text, when it names its time zone, as that
// is what the person read; else the run's session log, whose resetsAt is an
// exact time; else the text without a zone, whose zone is only inferred.
// logPath is that log, "" when unknown.
func classifyClaudeExit(err error, now time.Time, logPath string) error {
	var exit *claudeExitError
	if !errors.As(err, &exit) {
		return err
	}
	// err's text is the stderr and the output tail withOutputTail added.
	text := err.Error()
	if !claudePlanLimit.MatchString(text) {
		return err
	}
	retry, zoned := untilClaudeReset(text, now)
	if !zoned {
		if logged := untilLoggedReset(logPath, now); logged > 0 {
			retry = logged
		}
	}
	return &coreerrors.ProviderRateLimitError{
		Provider:   "claude_code",
		RetryAfter: retry,
		Cause:      err,
	}
}

// untilClaudeReset is how long from now until the reset text names, in one of
// claudeReset's forms; 0 when it cannot be read. A time of day is its next
// occurrence. A date or a weekday must fall after now and within
// claudeWeeklyHorizon, otherwise it is 0, so the session log or the probe
// backoff decides: a wrong long hold is worse than a probe. With no zone named,
// the zone is now's: it is inferred, not recorded, that the CLI then means the
// local time of its host, which is the server's. zoned is true only for a reset
// that was read and whose text named its zone, so that the session log's exact
// time wins over an inferred one.
func untilClaudeReset(text string, now time.Time) (until time.Duration, zoned bool) {
	m := claudeReset.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	month, weekday := strings.ToLower(m[1]), strings.ToLower(m[3])
	hour, err := strconv.Atoi(m[4])
	if err != nil || hour < 1 || hour > 12 {
		return 0, false
	}
	minute := 0
	if m[5] != "" {
		if minute, err = strconv.Atoi(m[5]); err != nil || minute > 59 {
			return 0, false
		}
	}
	hour %= 12
	if strings.EqualFold(m[6], "pm") {
		hour += 12
	}
	loc := now.Location()
	if m[7] != "" {
		if loc, err = time.LoadLocation(m[7]); err != nil {
			return 0, false
		}
	}
	local := now.In(loc)
	// on is the reset's time of day on the given date.
	on := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, hour, minute, 0, 0, loc)
	}
	var reset time.Time
	switch {
	case month != "":
		day, err := strconv.Atoi(m[2])
		if err != nil {
			return 0, false
		}
		year := local.Year()
		if !on(year, claudeMonths[month], day).After(now) {
			year++ // kept only if within the horizon: Dec 30 to Jan 2
		}
		reset = on(year, claudeMonths[month], day)
		// time.Date normalizes a date that does not exist, Feb 31 to March.
		if reset.Day() != day {
			return 0, false
		}
	case weekday != "":
		ahead := int(claudeWeekdays[weekday]-local.Weekday()+7) % 7
		reset = on(local.Year(), local.Month(), local.Day()+ahead)
	default:
		reset = on(local.Year(), local.Month(), local.Day())
		if !reset.After(now) {
			reset = on(local.Year(), local.Month(), local.Day()+1)
		}
	}
	until = reset.Sub(now)
	if until <= 0 || ((month != "" || weekday != "") && until > claudeWeeklyHorizon) {
		return 0, false
	}
	return until, m[7] != ""
}
