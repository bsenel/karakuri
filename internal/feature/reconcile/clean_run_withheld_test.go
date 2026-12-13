package reconcile

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

func withheldRows(t *testing.T, f *fixture, obj objective.Objective) []storage.ToolEvent {
	t.Helper()
	rows, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
		ObjectiveID: string(obj.ID),
		Kind:        storage.ToolEventCleanRunWithheld,
	})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	return rows
}

// The resume path: the pass that read third-party text says why it did not count.
func TestResumedPassAfterThirdPartyTextWritesOneWithheldRow(t *testing.T) {
	f := newFixture(t, Config{})
	obj := declareClimber(t, f)
	approvedConvergedPass(t, f, obj, true)

	f.clock = f.clock.Add(time.Hour)
	f.pass(t, obj.ID, "")

	rows := withheldRows(t, f, obj)
	if len(rows) != 1 {
		t.Fatalf("%d clean_run_withheld rows, want 1", len(rows))
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(rows[0].PayloadJSON), &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if payload["loop_id"] != "loop-x" {
		t.Errorf("payload loop_id = %v, want loop-x", payload["loop_id"])
	}
	if payload["reason"] != "read_third_party" || rows[0].EscalationReason != "read_third_party" {
		t.Errorf("reason = %v / %q, want read_third_party", payload["reason"], rows[0].EscalationReason)
	}
}

// The control writes no withheld row.
func TestResumedPassWithoutThirdPartyTextWritesNoWithheldRow(t *testing.T) {
	f := newFixture(t, Config{})
	obj := declareClimber(t, f)
	approvedConvergedPass(t, f, obj, false)

	f.clock = f.clock.Add(time.Hour)
	f.pass(t, obj.ID, "")

	if n := len(withheldRows(t, f, obj)); n != 0 {
		t.Errorf("%d clean_run_withheld rows for an unmarked pass, want 0", n)
	}
}

// The finish path: the loop runs and converges inside the same reconcile.
func TestConvergedRunThatReadThirdPartyTextIsWithheld(t *testing.T) {
	f := newFixture(t, Config{})
	obj := declareClimber(t, f)
	f.loops.criteriaMet = 1.0
	f.loops.readThirdParty = true

	f.clock = f.clock.Add(time.Hour)
	f.pass(t, obj.ID, "")

	st := f.state(t, obj.ID)
	if st.CleanRuns != 0 {
		t.Errorf("clean_runs = %d, want 0 after a converged run that read third-party text", st.CleanRuns)
	}
	if st.Autonomy != objective.AutonomyPropose {
		t.Errorf("autonomy = %q, want propose", st.Autonomy)
	}
	promotions, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
		ObjectiveID: string(obj.ID),
		Kind:        storage.ToolEventPromotion,
	})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	if len(promotions) != 0 {
		t.Errorf("%d promotion rows, want 0", len(promotions))
	}
	if n := len(withheldRows(t, f, obj)); n != 1 {
		t.Errorf("%d clean_run_withheld rows, want 1", n)
	}
}

// Control: the same converged run, unmarked, counts as today.
func TestConvergedRunWithoutThirdPartyTextCounts(t *testing.T) {
	f := newFixture(t, Config{})
	obj := declareClimber(t, f)
	f.loops.criteriaMet = 1.0

	f.clock = f.clock.Add(time.Hour)
	f.pass(t, obj.ID, "")

	st := f.state(t, obj.ID)
	if st.CleanRuns != 1 {
		t.Errorf("clean_runs = %d, want 1", st.CleanRuns)
	}
	if n := len(withheldRows(t, f, obj)); n != 0 {
		t.Errorf("%d clean_run_withheld rows for an unmarked run, want 0", n)
	}
}
