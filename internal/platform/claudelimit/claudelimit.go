// Package claudelimit reads the Claude Code CLI's plan-limit refusal, for the
// planner's adapter (internal/platform/llm) and the coding agent's
// (internal/platform/tools/cliagent).
package claudelimit

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Refusal matches the CLI's plan-limit refusal by its shape, "you've hit your
// <window> limit · resets <time>", so a new window name needs no new marker:
// "session" and "weekly" were listed one at a time, and "5-hour" reached a
// person as a placeholder plan for weeks before anyone added it (EB-008). The
// reset is what makes it a usage limit; a limit that does not reset (a file
// size, a context window) is a real failure.
var Refusal = regexp.MustCompile(`(?i)hit your [^.]{0,40}\blimit\b.*\bresets\b`)

// resetForm reads the reset in three forms, each with the zone in parentheses
// optional:
//   - a time of day, "resets 4:20pm (Europe/Paris)", recorded on 2026-11-14;
//   - a month and day, "resets Nov 18, 12pm", which EB-012 (docs/roadmap.md)
//     quotes from a weekly refusal;
//   - a weekday, "resets Mon 12:00am", as the CLI's errors page showed the
//     weekly refusal when read on 2026-12-19.
//
// Any other form gives no time. The groups are month, day, weekday, hour,
// minute, am or pm, and zone.
var resetForm = regexp.MustCompile(`(?i)\bresets\s+` +
	`(?:(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)\s+(\d{1,2}),\s*|(sun|mon|tue|wed|thu|fri|sat)\s+)?` +
	`(\d{1,2})(?::(\d{2}))?\s*(am|pm)(?:\s*\(([^()]+)\))?`)

// months and weekdays give resetForm's names, lower-cased.
var (
	months = map[string]time.Month{
		"jan": time.January, "feb": time.February, "mar": time.March, "apr": time.April,
		"may": time.May, "jun": time.June, "jul": time.July, "aug": time.August,
		"sep": time.September, "oct": time.October, "nov": time.November, "dec": time.December,
	}
	weekdays = map[string]time.Weekday{
		"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
		"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
	}
)

// weeklyHorizon is the furthest a date or weekday reset may be: a weekly window
// resets within seven days, plus a day of slack.
const weeklyHorizon = 8 * 24 * time.Hour

// UntilReset is how long from now until the reset text names, in one of
// resetForm's forms; 0 when it cannot be read. A time of day is its next
// occurrence. A date or a weekday must fall after now and within
// weeklyHorizon, otherwise it is 0, so the caller's fallback decides: a wrong
// long hold is worse than a probe. With no zone named, the zone is now's: it is
// inferred, not recorded, that the CLI then means the local time of its host,
// which is the server's. zoned is true only for a reset that was read and whose
// text named its zone, so that a caller with an exact time can prefer it over
// an inferred one.
func UntilReset(text string, now time.Time) (until time.Duration, zoned bool) {
	m := resetForm.FindStringSubmatch(text)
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
		if !on(year, months[month], day).After(now) {
			year++ // kept only if within the horizon: Dec 30 to Jan 2
		}
		reset = on(year, months[month], day)
		// time.Date normalizes a date that does not exist, Feb 31 to March.
		if reset.Day() != day {
			return 0, false
		}
	case weekday != "":
		ahead := int(weekdays[weekday]-local.Weekday()+7) % 7
		reset = on(local.Year(), local.Month(), local.Day()+ahead)
	default:
		reset = on(local.Year(), local.Month(), local.Day())
		if !reset.After(now) {
			reset = on(local.Year(), local.Month(), local.Day()+1)
		}
	}
	until = reset.Sub(now)
	if until <= 0 || ((month != "" || weekday != "") && until > weeklyHorizon) {
		return 0, false
	}
	return until, m[7] != ""
}
