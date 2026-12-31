package reconcile

import (
	"context"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
	"github.com/bsenel/karakuri/quota/cost"
)

// EB-019: a drift pass put off by the minimum interval, the quiet hours or a
// spent budget keeps its cause. The fixture's clock starts at 2026-03-04
// 12:00 UTC.

// intervalFloor is when a ten-minute minimum interval lets a stream that
// reconciled at 12:00 reconcile again.
var intervalFloor = time.Date(2026, 3, 4, 12, 10, 0, 0, time.UTC)

// budgetReset is when a budget spent on the fixture's first day comes back.
var budgetReset = time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)

func putOffStream(t *testing.T, f *fixture, cadence objective.Cadence) objective.Objective {
	t.Helper()
	f.use(t, map[string]string{"git": "aaa"})
	f.loops.criteriaMet = 1.0
	return f.declare(t, objective.Objective{
		TwinID:   "twin-1",
		Cadence:  &cadence,
		Autonomy: &objective.Autonomy{Level: objective.AutonomyAct, Ceiling: objective.AutonomyAct},
		Budget:   &objective.Budget{Daily: 10},
	})
}

// reconciledStream has converged on git=aaa at 12:00, so the floor of its
// minimum interval is intervalFloor. It leaves the clock at 12:01.
//
// The first pass is forced because a stream with no schedule has nothing else
// to start it over a world that has not moved.
func reconciledStream(t *testing.T, dailyAt string) (*fixture, objective.Objective) {
	t.Helper()
	f := newFixture(t, Config{})
	obj := putOffStream(t, f, objective.Cadence{Sense: "1m", MinInterval: "10m", DailyAt: dailyAt})
	f.pass(t, obj.ID, reconcile.TriggerManual)
	wantRuns(t, f, 1)
	f.clock = f.clock.Add(time.Minute)
	return f, obj
}

// spentStream has a baseline on git=aaa and a spent budget. With a daily slot
// it has also reconciled once, at 12:00, so the slot is a later one. It leaves
// the clock at 12:01.
func spentStream(t *testing.T, dailyAt string) (*fixture, objective.Objective) {
	t.Helper()
	f := newFixture(t, Config{})
	ledger := cost.NewMemoryLedger()
	f.svc.quota = karakuriquota.Deps{Costs: &karakuriquota.Recorder{Ledger: ledger}}
	obj := putOffStream(t, f, objective.Cadence{Sense: "1m", MinInterval: "1s", DailyAt: dailyAt})
	f.pass(t, obj.ID, "")
	if err := ledger.Record(context.Background(), cost.Event{
		Subject:      karakuriquota.CostSubject("twin-1"),
		ResourceType: "objective",
		ResourceID:   string(obj.ID),
		Provider:     "claude",
		Units:        1,
		UnitKind:     cost.UnitTokens,
		Cost:         12,
		OccurredAt:   f.clock,
	}); err != nil {
		t.Fatalf("seed ledger: %v", err)
	}
	f.clock = f.clock.Add(time.Minute)
	return f, obj
}

func wantRuns(t *testing.T, f *fixture, want int) {
	t.Helper()
	if got := f.loops.count(); got != want {
		t.Fatalf("the loop has run %d times at %s, want %d", got, f.clock.Format(time.TimeOnly), want)
	}
}

func newest(t *testing.T, f *fixture, id objective.ObjectiveID) reconcile.Outcome {
	t.Helper()
	history, err := f.svc.History(context.Background(), id, 1)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) == 0 {
		t.Fatal("no outcome recorded")
	}
	return history[0]
}

func wantTrigger(t *testing.T, f *fixture, id objective.ObjectiveID, want reconcile.Trigger) {
	t.Helper()
	if got := newest(t, f, id).Trigger; got != want {
		t.Errorf("the history records the trigger %q at %s, want %q", got, f.clock.Format(time.TimeOnly), want)
	}
}

func wantTime(t *testing.T, what string, got *time.Time, want time.Time) {
	t.Helper()
	if got == nil || !got.Equal(want) {
		t.Errorf("%s = %v, want %s", what, got, want)
	}
}

func wantBudgetRecorded(t *testing.T, f *fixture, id objective.ObjectiveID, trigger reconcile.Trigger) {
	t.Helper()
	o := newest(t, f, id)
	if o.Deferred != "budget_exhausted" || o.Trigger != trigger || !o.DeferredUntil.Equal(budgetReset) {
		t.Errorf("outcome deferred=%q trigger=%q until=%s, want budget_exhausted, %q, %s",
			o.Deferred, o.Trigger, o.DeferredUntil, trigger, budgetReset)
	}
}

// ── the minimum interval and the quiet hours ──────────────────────────────

func TestDriftInsideTheMinimumIntervalRunsLaterAsDrift(t *testing.T) {
	f, obj := reconciledStream(t, "")
	f.move("git", "bbb")
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 1)

	f.clock = intervalFloor
	f.pass(t, obj.ID, "")

	wantRuns(t, f, 2)
	wantTrigger(t, f, obj.ID, reconcile.TriggerDrift)
	if !newest(t, f, obj.ID).Drift.Changed {
		t.Error("the history does not record the drift the pass answered")
	}
}

func TestDriftGoneBeforeTheMinimumIntervalIsOverStartsNoPass(t *testing.T) {
	f, obj := reconciledStream(t, "")
	f.move("git", "bbb")
	f.pass(t, obj.ID, "")

	f.move("git", "aaa")
	f.clock = intervalFloor
	f.pass(t, obj.ID, "")

	wantRuns(t, f, 1)
}

func TestDriftPutOffByTheMinimumIntervalLeavesTheDailySlot(t *testing.T) {
	f, obj := reconciledStream(t, "18:00")
	slot := time.Date(2026, 3, 4, 18, 0, 0, 0, time.UTC)
	f.move("git", "bbb")
	f.pass(t, obj.ID, "")

	wantTime(t, "next reconcile after a put-off drift", f.state(t, obj.ID).NextReconcileAt, slot)

	f.clock = intervalFloor
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 2)
	wantTrigger(t, f, obj.ID, reconcile.TriggerDrift)

	f.clock = slot
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 3)
	wantTrigger(t, f, obj.ID, reconcile.TriggerSchedule)
}

func TestDriftPutOffByQuietHoursRunsAtTheOpeningAsDrift(t *testing.T) {
	f := newFixture(t, Config{})
	obj := putOffStream(t, f, objective.Cadence{Sense: "1m", Quiet: []string{"12:05-13:00"}})
	f.pass(t, obj.ID, "") // the baseline
	f.move("git", "bbb")
	f.clock = f.clock.Add(10 * time.Minute)
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 0)

	f.clock = time.Date(2026, 3, 4, 13, 0, 0, 0, time.UTC)
	f.pass(t, obj.ID, "")

	wantRuns(t, f, 1)
	wantTrigger(t, f, obj.ID, reconcile.TriggerDrift)
}

// ── the spent budget ──────────────────────────────────────────────────────

func TestDriftOverBudgetRunsAtTheResetAsDrift(t *testing.T) {
	f, obj := spentStream(t, "")
	f.move("git", "bbb")
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 0)
	wantBudgetRecorded(t, f, obj.ID, reconcile.TriggerDrift)

	f.clock = budgetReset
	f.pass(t, obj.ID, "")

	wantRuns(t, f, 1)
	wantTrigger(t, f, obj.ID, reconcile.TriggerDrift)
}

func TestDriftGoneBeforeTheBudgetResetsStartsNoPass(t *testing.T) {
	f, obj := spentStream(t, "")
	f.move("git", "bbb")
	f.pass(t, obj.ID, "")
	wantBudgetRecorded(t, f, obj.ID, reconcile.TriggerDrift)

	f.move("git", "aaa")
	f.clock = budgetReset
	f.pass(t, obj.ID, "")

	wantRuns(t, f, 0)
}

// The slot is after the reset, so it is not one the spent budget puts off.
func TestDriftOverBudgetLeavesTheDailySlot(t *testing.T) {
	f, obj := spentStream(t, "06:00")
	slot := time.Date(2026, 3, 5, 6, 0, 0, 0, time.UTC)
	wantRuns(t, f, 1)
	f.move("git", "bbb")
	f.pass(t, obj.ID, "")

	wantBudgetRecorded(t, f, obj.ID, reconcile.TriggerDrift)
	wantTime(t, "next reconcile after a put-off drift", f.state(t, obj.ID).NextReconcileAt, slot)

	f.clock = budgetReset
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 2)
	wantTrigger(t, f, obj.ID, reconcile.TriggerDrift)

	f.clock = slot
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 3)
	wantTrigger(t, f, obj.ID, reconcile.TriggerSchedule)
}

// ── scheduled and forced passes are put off as before ─────────────────────

func TestScheduledPassInsideTheMinimumIntervalIsPutOff(t *testing.T) {
	f := newFixture(t, Config{})
	obj := putOffStream(t, f, objective.Cadence{Sense: "1m", Every: "5m", MinInterval: "10m"})
	f.pass(t, obj.ID, "")
	f.clock = f.clock.Add(5 * time.Minute)
	f.pass(t, obj.ID, "")

	wantRuns(t, f, 1)
	st := f.state(t, obj.ID)
	wantTime(t, "next due", st.NextDueAt, intervalFloor)
	wantTime(t, "next reconcile", st.NextReconcileAt, intervalFloor)

	f.clock = intervalFloor
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 2)
	wantTrigger(t, f, obj.ID, reconcile.TriggerSchedule)
}

func TestForcedPassInsideTheMinimumIntervalIsPutOff(t *testing.T) {
	f, obj := reconciledStream(t, "18:00")
	f.pass(t, obj.ID, reconcile.TriggerManual)

	wantRuns(t, f, 1)
	st := f.state(t, obj.ID)
	wantTime(t, "next due", st.NextDueAt, intervalFloor)
	wantTime(t, "next reconcile", st.NextReconcileAt, intervalFloor)

	f.clock = intervalFloor
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 2)
	wantTrigger(t, f, obj.ID, reconcile.TriggerSchedule)
}

func TestScheduledPassOverBudgetIsPutOff(t *testing.T) {
	f, obj := spentStream(t, "18:00")
	f.clock = time.Date(2026, 3, 4, 18, 0, 0, 0, time.UTC)
	f.pass(t, obj.ID, "")

	wantRuns(t, f, 1)
	wantBudgetRecorded(t, f, obj.ID, reconcile.TriggerSchedule)
	wantTime(t, "next due", f.state(t, obj.ID).NextDueAt, budgetReset)

	f.clock = budgetReset
	f.pass(t, obj.ID, "")
	wantRuns(t, f, 2)
	wantTrigger(t, f, obj.ID, reconcile.TriggerSchedule)
}

func TestForcedPassOverBudgetIsPutOff(t *testing.T) {
	f, obj := spentStream(t, "18:00")
	f.pass(t, obj.ID, reconcile.TriggerManual)

	wantRuns(t, f, 1)
	wantBudgetRecorded(t, f, obj.ID, reconcile.TriggerManual)
	wantTime(t, "next due", f.state(t, obj.ID).NextDueAt, budgetReset)
}

// ── a put-off drift waits ─────────────────────────────────────────────────

// The due-wheel is what Tick reads, so a stream that is not listed is not
// looked at.
func TestPutOffDriftIsNotLookedAtBeforeItsTime(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stream func(*testing.T, string) (*fixture, objective.Objective)
		until  time.Time
	}{
		{"minimum interval", reconciledStream, intervalFloor},
		{"spent budget", spentStream, budgetReset},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj := tc.stream(t, "")
			f.move("git", "bbb")
			f.pass(t, obj.ID, "")

			due := func(at time.Time) bool {
				states, err := f.store.ListDueReconcileStates(context.Background(), f.svc.holder, at, 10)
				if err != nil {
					t.Fatalf("list due: %v", err)
				}
				return len(states) > 0
			}
			for _, at := range []time.Time{f.clock.Add(30 * time.Second), f.clock.Add(2 * time.Minute), tc.until.Add(-time.Second)} {
				if due(at) {
					t.Errorf("due at %s, before the %s it was put off to", at.Format(time.TimeOnly), tc.until.Format(time.TimeOnly))
				}
			}
			if !due(tc.until) {
				t.Errorf("not due at %s, the time it was put off to", tc.until.Format(time.TimeOnly))
			}
		})
	}
}
