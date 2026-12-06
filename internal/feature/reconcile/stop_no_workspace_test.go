package reconcile

import (
	"context"
	"encoding/json"
	"regexp"
	"testing"

	featureloop "github.com/bsenel/karakuri/internal/feature/loop"
)

// Phase 39 step 4: no audit row, core type or API field names a workspace.
// A stopped action is named, on the wire and in its loop_stop audit row, by
// its capability, environment, whether it ended and the branch the plan gave
// it; the worktree it ran in is the software pack's and stays in the pack.
// These tests hold the stop's API answer and its audit row, payload included,
// to no key naming a workdir, worktree or workspace.

var workspaceKey = regexp.MustCompile(`(?i)workdir|worktree|workspace`)

// workspaceKeysIn is every key, dotted from the root, of a decoded JSON value
// whose name names a workspace.
func workspaceKeysIn(v any, at string) []string {
	var found []string
	switch x := v.(type) {
	case map[string]any:
		for k, sub := range x {
			path := k
			if at != "" {
				path = at + "." + k
			}
			if workspaceKey.MatchString(k) {
				found = append(found, path)
			}
			found = append(found, workspaceKeysIn(sub, path)...)
		}
	case []any:
		for _, sub := range x {
			found = append(found, workspaceKeysIn(sub, at+"[]")...)
		}
	}
	return found
}

// jsonValue marshals v and decodes it back to maps and lists.
func jsonValue(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %T: %v", v, err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal %T: %v", v, err)
	}
	return out
}

func TestAStoppedActionNamesNoWorkspaceOnTheWire(t *testing.T) {
	cut := cutDelegation
	res := featureloop.StopResult{
		LoopID:    "loop-oneshot",
		Found:     featureloop.StopFoundRunning,
		Completed: []featureloop.StopAction{completedRead},
		Cut:       &cut,
	}
	for what, v := range map[string]any{
		"the stop's API answer": res,
		"a completed action":    completedRead,
		"the cut action":        cut,
	} {
		for _, k := range workspaceKeysIn(jsonValue(t, v), "") {
			t.Errorf("%s has the field %q; a stopped action's worktree is the pack's and stays in the pack", what, k)
		}
	}
}

func TestAStopsAuditRowNamesNoWorkspace(t *testing.T) {
	f, _, _, loopID := oneShotLoop(t, featureloop.StopResult{
		Found:     featureloop.StopFoundRunning,
		Completed: []featureloop.StopAction{completedRead},
		Cut:       &cutDelegation,
	})
	if _, err := f.svc.StopLoop(context.Background(), loopID, "alice", "wrong branch"); err != nil {
		t.Fatalf("StopLoop: %v", err)
	}
	ev := onlyStopEvent(t, stopEvents(t, f.store), "StopLoop of a loop with an action in flight")

	// The payload is checked decoded, so a key nested in an action is seen,
	// and the row is checked as the audit export marshals it.
	row := ev.row
	row.PayloadJSON = ""
	for what, v := range map[string]any{
		"the loop_stop row":     jsonValue(t, row),
		"the loop_stop payload": jsonValue(t, ev.payload),
	} {
		for _, k := range workspaceKeysIn(v, "") {
			t.Errorf("%s has the field %q; the audit row holds the call, the caller, the authority and the result, no workspace", what, k)
		}
	}
	if _, ok := ev.payload["cut_action"]; !ok {
		t.Fatalf("payload has no cut_action: %v; the check above saw no action", ev.payload)
	}
}
