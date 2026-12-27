package cliagent

import (
	"errors"
	"fmt"
	"time"

	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/platform/claudelimit"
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
	if !claudelimit.Refusal.MatchString(text) {
		return err
	}
	retry, zoned := claudelimit.UntilReset(text, now)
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
