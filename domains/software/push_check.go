package software

// The repository's own check runs before a delegated push (Phase 45). With a
// push_check declared on the cli_agents instance the CLI may not push; after it
// exits successfully the pack runs the check in the worktree and pushes HEAD to
// the action's branch only when the check exits 0. The pack's workspaces stay
// behind its own server (AGENTS.md rule 3): nothing here is known to the
// orchestrator.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// pushDenyEntry is what a delegation with a declared check may not run: the
// push is Karakuri's, made after the check passes; the run's pre-push hook
// refuses any other push (a CLI that ignores DisallowedTools included).
const pushDenyEntry = "Bash(git push:*)"

// agentPushedNote rewrites a failed check's reason when origin's branch is not
// where it was before the run: Karakuri pushes only after a check passes, so
// the agent moved it itself (a push with --no-verify skips the pre-push hook
// that refuses it). The reason then says so instead of "nothing was pushed".
// A branch that cannot be read leaves the reason as it was.
func agentPushedNote(ctx context.Context, worktree, branch string, before map[string]string, reason string) string {
	if branch == "" || before == nil {
		return reason
	}
	after, err := readRemoteRefs(ctx, worktree)
	if err != nil || after[headsPrefix+branch] == before[headsPrefix+branch] {
		return reason
	}
	return "the agent pushed " + branch + " before the push check ran (its pre-push hook was bypassed); " +
		strings.Replace(strings.Replace(reason, "; nothing was pushed.", "; Karakuri pushed nothing.", 1),
			"nothing was checked or pushed.", "Karakuri checked and pushed nothing.", 1)
}

// pushCheckUncommittedKey is the delta key listing the paths that stopped a push check.
const pushCheckUncommittedKey = "push_check_uncommitted"

// maxUncommittedListed bounds the paths named in the reason.
const maxUncommittedListed = 20

// uncommittedPaths lists what the worktree holds that HEAD does not, one path
// per entry. The pack's pre-push hook and its log live in a temporary
// directory outside the worktree (installPushLog), so they never show here.
// It reads porcelain with -z and untrimmed: without -z a path with a space is
// quoted and a rename prints "old -> new", and a trim eats the leading space of
// a first-line unstaged edit.
func uncommittedPaths(ctx context.Context, worktree string) ([]string, error) {
	out, err := gitRaw(ctx, worktree, nil, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var paths []string
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		entry := fields[i]
		if len(entry) <= 3 {
			continue
		}
		paths = append(paths, entry[3:])
		if entry[0] == 'R' || entry[0] == 'C' {
			i++ // the next field is the original path
		}
	}
	return paths, nil
}

// pushCheckOutputLines is how much of a failed check's output the result keeps.
const pushCheckOutputLines = 40

// pushCheckWaitDelay is how long a killed check's output pipes are waited for,
// so a grandchild holding them cannot keep the action alive.
const pushCheckWaitDelay = 5 * time.Second

// tailLines is the last n lines of s.
func tailLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// runPushCheck runs the declared check and, on exit 0, pushes the worktree's
// HEAD to refs/heads/<branch> on origin. It returns what to record on the
// result's StateDelta and the reason the action failed, "" when it did not.
// ctx bounds the whole of it; the check gets its own timeout inside ctx.
func runPushCheck(ctx context.Context, pc pushCheck, worktree, branch string) (map[string]any, string) {
	delta := map[string]any{"push_check_declared": true, "push_check_cmd": pc.Cmd}
	if branch == "" {
		return delta, "a push_check is declared but the action has no params.branch to push to"
	}
	// The check sees the working tree but the push sends HEAD; a tree with
	// uncommitted work would vouch for a commit nobody checked.
	dirty, err := uncommittedPaths(ctx, filepath.Clean(worktree))
	if err != nil {
		return delta, "the worktree's status could not be read, so the push check would not be known to test what would be pushed; nothing was checked or pushed: " + err.Error()
	}
	if len(dirty) > 0 {
		delta[pushCheckUncommittedKey] = dirty
		listed := dirty
		more := ""
		if len(listed) > maxUncommittedListed {
			more = fmt.Sprintf(" and %d more", len(listed)-maxUncommittedListed)
			listed = listed[:maxUncommittedListed]
		}
		return delta, "the worktree has uncommitted changes, so the push check would not test what would be pushed; nothing was checked or pushed. Uncommitted: " + strings.Join(listed, ", ") + more
	}
	timeout := time.Duration(pc.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = defaultPushCheckTimeoutSeconds * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	c := exec.CommandContext(cctx, "/bin/sh", "-c", pc.Cmd) // #nosec G204 -- the command is the operator's own push_check option, run in the delegation's worktree and never built from a plan or an agent's text
	c.Dir = filepath.Clean(worktree)
	c.Env = childEnv(nil)
	c.WaitDelay = pushCheckWaitDelay
	var out bytes.Buffer
	c.Stdout = &out
	c.Stderr = &out
	start := time.Now()
	runErr := c.Run()
	delta["push_check_duration_ms"] = time.Since(start).Milliseconds()
	tail := tailLines(out.String(), pushCheckOutputLines)

	if runErr != nil {
		exitCode := -1
		var exit *exec.ExitError
		if errors.As(runErr, &exit) {
			exitCode = exit.ExitCode()
		}
		delta["push_check_exit_code"] = exitCode
		delta["push_check_output"] = tail
		why := fmt.Sprintf("the push check %q failed with exit code %d", pc.Cmd, exitCode)
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			delta["push_check_timed_out"] = true
			why = fmt.Sprintf("the push check %q timed out after %s", pc.Cmd, timeout)
		} else if exitCode == -1 {
			why = fmt.Sprintf("the push check %q did not run: %v", pc.Cmd, runErr)
		}
		return delta, why + "; nothing was pushed. Last output:\n" + tail
	}
	delta["push_check_exit_code"] = 0

	if _, err := gitOutput(ctx, filepath.Clean(worktree), nil, "push", "origin", "HEAD:"+headsPrefix+branch); err != nil {
		return delta, "the push check passed but pushing HEAD to " + branch + " failed: " + err.Error()
	}
	delta["push_check_pushed"] = branch
	return delta, ""
}
