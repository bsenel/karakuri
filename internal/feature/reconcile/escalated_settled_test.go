package reconcile

// EB-013: an escalated pass is recorded when its checkpoint is raised, with the
// score from before any work. When its loop ends, that same row says how.

import (
	"context"
	"testing"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// escalatedPass runs one pass that stops at a checkpoint, and returns the
// objective, the row the pass recorded and the checkpoint.
func escalatedPass(t *testing.T, f *fixture) (objective.Objective, reconcile.Outcome, string) {
	t.Helper()
	obj := declareClimberFrom(t, f, objective.AutonomyActWithNotice, objective.AutonomyAct)
	cp, err := featurecp.NewService(f.store, event.NewHub()).Create(
		context.Background(), obj.ID, obj.TwinID, "authority_exceeded", "wants to merge the pull request",
		[]string{"approve", "reject"}, featurecp.CreateOptions{})
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	f.loops.paused = true
	f.loops.checkpoint = cp.ID
	f.pass(t, obj.ID, reconcile.TriggerManual)

	loopID := f.state(t, obj.ID).ActiveLoopID
	if loopID == "" {
		t.Fatal("the escalated pass left no active loop; the fixture does not reach the case")
	}
	row := onlyRow(t, f, obj, loopID)
	if !row.Escalated || row.CheckpointID != cp.ID || row.CriteriaMet != 0 {
		t.Fatalf("escalated row = %+v; the fixture does not reach the case", row)
	}
	return obj, row, cp.ID
}

func onlyRow(t *testing.T, f *fixture, obj objective.Objective, loopID string) reconcile.Outcome {
	t.Helper()
	history, err := f.svc.History(context.Background(), obj.ID, 50)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	var rows []reconcile.Outcome
	for _, o := range history {
		if o.LoopID == loopID {
			rows = append(rows, o)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("%d history rows for loop %s, want exactly 1", len(rows), loopID)
	}
	return rows[0]
}

// answerAndFinish resolves the checkpoint and lets the loop run on to its end.
func answerAndFinish(t *testing.T, f *fixture, loopID, cpID, choice string, score float64) {
	t.Helper()
	ctx := context.Background()
	if err := f.store.ResolveCheckpoint(ctx, cpID, corecheckpoint.Decision{Choice: choice}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	ls, err := f.store.GetLoopState(ctx, loopID)
	if err != nil {
		t.Fatalf("get loop state: %v", err)
	}
	ls.Completed, ls.Paused = true, false
	ls.Status = objective.StatusCompleted
	if choice == "reject" {
		ls.Status = objective.StatusFailed
	}
	ls.CriteriaMet = score
	if err := f.store.SaveLoopState(ctx, ls); err != nil {
		t.Fatalf("save loop state: %v", err)
	}
	f.loops.paused, f.loops.checkpoint = false, ""
}

func TestTheEscalatedRowRecordsHowTheLoopEnded(t *testing.T) {
	for _, tc := range []struct {
		name      string
		choice    string
		score     float64
		converged bool
	}{
		{"approved and met", "approve", 1, true},
		{"rejected", "reject", 0, false},
		{"approved and not met", "approve", 0.5, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, Config{})
			obj, before, cpID := escalatedPass(t, f)
			answerAndFinish(t, f, before.LoopID, cpID, tc.choice, tc.score)

			f.clock = f.clock.Add(6 * time.Minute)
			readAt := f.clock
			f.pass(t, obj.ID, "")

			row := onlyRow(t, f, obj, before.LoopID)
			if row.ID != before.ID {
				t.Errorf("row id = %q, want the escalated pass's own row %q", row.ID, before.ID)
			}
			if !row.Escalated || row.CheckpointID != cpID {
				t.Errorf("escalated = %v checkpoint = %q, want both kept", row.Escalated, row.CheckpointID)
			}
			if row.CriteriaMet != tc.score {
				t.Errorf("criteria_met = %v, want %v", row.CriteriaMet, tc.score)
			}
			if row.Converged != tc.converged {
				t.Errorf("converged = %v, want %v", row.Converged, tc.converged)
			}
			if row.Decision != tc.choice {
				t.Errorf("decision = %q, want %q", row.Decision, tc.choice)
			}
			if !row.StartedAt.Equal(before.StartedAt) {
				t.Errorf("started_at = %v, want %v unchanged", row.StartedAt, before.StartedAt)
			}
			if !row.EndedAt.Equal(readAt) {
				t.Errorf("ended_at = %v, want %v, when the loop's end was read", row.EndedAt, readAt)
			}
			if row.EscalatedAt == nil || !row.EscalatedAt.Equal(before.EndedAt) {
				t.Errorf("escalated_at = %v, want %v, when it escalated", row.EscalatedAt, before.EndedAt)
			}
		})
	}
}

// A loop can stop at more than one checkpoint. It then holds the last one, and
// the row must show that checkpoint beside its choice.
func TestTheEscalatedRowShowsTheCheckpointItsDecisionAnswered(t *testing.T) {
	f := newFixture(t, Config{})
	obj, before, _ := escalatedPass(t, f)
	ctx := context.Background()
	second, err := featurecp.NewService(f.store, event.NewHub()).Create(
		ctx, obj.ID, obj.TwinID, "authority_exceeded", "wants to merge again",
		[]string{"approve", "reject"}, featurecp.CreateOptions{})
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	ls, err := f.store.GetLoopState(ctx, before.LoopID)
	if err != nil {
		t.Fatalf("get loop state: %v", err)
	}
	ls.CheckpointID = second.ID
	if err := f.store.SaveLoopState(ctx, ls); err != nil {
		t.Fatalf("save loop state: %v", err)
	}
	answerAndFinish(t, f, before.LoopID, second.ID, "approve", 1)

	f.clock = f.clock.Add(6 * time.Minute)
	f.pass(t, obj.ID, "")

	row := onlyRow(t, f, obj, before.LoopID)
	if row.CheckpointID != second.ID || row.Decision != "approve" {
		t.Errorf("checkpoint = %q decision = %q, want %q and approve", row.CheckpointID, row.Decision, second.ID)
	}
}

// A checkpoint answered before the supervisor saw the loop wait leaves the
// finished loop holding its ID. That is not an escalation, and a failed pass
// names the checkpoint.
func TestAFinishedLoopWithACheckpointIsNotRecordedAsEscalated(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    objective.ObjectiveStatus
		score     float64
		converged bool
		wantError string
	}{
		{"converged", objective.StatusCompleted, 1, true, ""},
		{"failed", objective.StatusFailed, 0, false, "loop ended failed after checkpoint cp-answered"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, Config{})
			obj := declareClimber(t, f)
			f.loops.checkpoint = "cp-answered"
			f.loops.status, f.loops.criteriaMet = tc.status, tc.score

			f.pass(t, obj.ID, reconcile.TriggerManual)

			history, err := f.svc.History(context.Background(), obj.ID, 50)
			if err != nil || len(history) != 1 {
				t.Fatalf("history = %+v, %v; want one row", history, err)
			}
			row := history[0]
			if row.Escalated || row.Converged != tc.converged || row.Error != tc.wantError ||
				row.CheckpointID != "cp-answered" {
				t.Errorf("row = %+v", row)
			}
			if st := f.state(t, obj.ID); st.ActiveLoopID != "" || st.Phase == reconcile.PhaseWaiting {
				t.Errorf("state = %+v, want nothing waiting", st)
			}
		})
	}
}

func TestALoopStillWaitingLeavesTheRowUnchanged(t *testing.T) {
	f := newFixture(t, Config{})
	obj, before, _ := escalatedPass(t, f)

	f.clock = f.clock.Add(6 * time.Minute)
	f.pass(t, obj.ID, "")

	row := onlyRow(t, f, obj, before.LoopID)
	if row.ID != before.ID || row.CriteriaMet != before.CriteriaMet || row.Converged ||
		row.Decision != "" || !row.EndedAt.Equal(before.EndedAt) {
		t.Errorf("row = %+v, want it as the escalation left it: %+v", row, before)
	}
}

func TestASettledLoopWithNoHistoryRowDoesNotFailThePass(t *testing.T) {
	f := newFixture(t, Config{})
	obj := declareClimber(t, f)
	approvedConvergedPass(t, f, obj, false)

	f.clock = f.clock.Add(time.Hour)
	f.pass(t, obj.ID, "")

	st := f.state(t, obj.ID)
	if st.ActiveLoopID != "" || st.CriteriaMet != 1 {
		t.Errorf("active loop = %q criteria_met = %v, want the loop settled", st.ActiveLoopID, st.CriteriaMet)
	}
}

// A restart keeps today's behaviour: the escalated row is left alone and the
// cut-off pass gets a row of its own.
func TestARestartEndedLoopLeavesTheEscalatedRowAlone(t *testing.T) {
	f := newFixture(t, Config{})
	obj, before, _ := escalatedPass(t, f)
	endByRestart(t, f, before.LoopID)

	f.clock = f.clock.Add(6 * time.Minute)
	f.pass(t, obj.ID, "")

	history, err := f.svc.History(context.Background(), obj.ID, 50)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	var escalated, cutOff int
	for _, o := range history {
		if o.LoopID != before.LoopID {
			continue
		}
		if o.ID == before.ID {
			escalated++
			if o.CriteriaMet != 0 || o.Converged || o.Decision != "" || o.EscalatedAt != nil ||
				!o.EndedAt.Equal(before.EndedAt) {
				t.Errorf("escalated row = %+v, want unchanged", o)
			}
		} else if o.Ending == string(coreloop.RunInterruptedByRestart) {
			cutOff++
		}
	}
	if escalated != 1 || cutOff != 1 {
		t.Errorf("escalated rows = %d cut-off rows = %d, want 1 and 1", escalated, cutOff)
	}
}

func TestAPassThatNeverEscalatedHasNoDecisionOrEscalationTime(t *testing.T) {
	f := newFixture(t, Config{})
	obj := declareClimber(t, f)
	f.loops.criteriaMet = 1.0
	f.pass(t, obj.ID, reconcile.TriggerManual)

	history, err := f.svc.History(context.Background(), obj.ID, 5)
	if err != nil || len(history) != 1 {
		t.Fatalf("history = %d rows, err %v, want 1", len(history), err)
	}
	if history[0].Decision != "" || history[0].EscalatedAt != nil {
		t.Errorf("decision = %q escalated_at = %v, want both absent", history[0].Decision, history[0].EscalatedAt)
	}
}

// Recording the end on the row moves no counter a second time: they move once,
// at the settle, and a later tick leaves them.
func TestSettlingAnEscalatedPassMovesTheCountersOnce(t *testing.T) {
	const streak = 2
	for _, tc := range []struct {
		name          string
		choice        string
		score         float64
		wantClean     int
		wantStreak    int
		wantDemotions int
		wantLevel     objective.AutonomyLevel
	}{
		{"approved and met", "approve", 1, 1, 0, 0, objective.AutonomyActWithNotice},
		{"rejected", "reject", 0, 0, streak, 1, objective.AutonomyPropose},
		{"approved and not met", "approve", 0.5, 0, streak, 0, objective.AutonomyActWithNotice},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, Config{})
			obj, before, cpID := escalatedPass(t, f)
			st := f.state(t, obj.ID)
			st.ScoreStreak = streak
			if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
				t.Fatalf("save state: %v", err)
			}
			answerAndFinish(t, f, before.LoopID, cpID, tc.choice, tc.score)

			for tick := 1; tick <= 2; tick++ {
				f.clock = f.clock.Add(6 * time.Minute)
				f.pass(t, obj.ID, "")

				st = f.state(t, obj.ID)
				if st.CleanRuns != tc.wantClean || st.ScoreStreak != tc.wantStreak {
					t.Errorf("tick %d: clean_runs = %d score_streak = %d, want %d and %d",
						tick, st.CleanRuns, st.ScoreStreak, tc.wantClean, tc.wantStreak)
				}
				if got := st.EffectiveAutonomy(obj.AutonomyDeclaration()); got != tc.wantLevel {
					t.Errorf("tick %d: autonomy = %q, want %q", tick, got, tc.wantLevel)
				}
				demotions, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
					ObjectiveID: string(obj.ID), Kind: storage.ToolEventDemotion,
				})
				if err != nil {
					t.Fatalf("list audit: %v", err)
				}
				if len(demotions) != tc.wantDemotions {
					t.Errorf("tick %d: %d demotion rows, want %d", tick, len(demotions), tc.wantDemotions)
				}
			}
		})
	}
}
