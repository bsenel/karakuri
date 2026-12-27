package reconcile

// Phase 53 step 6: what the owner decides at the quota checkpoint applies from
// the next tick and only until the reset. Approve keeps the default hold,
// reject lifts the reserve, and modify names another reserve priority or the
// streams that run first. reserveStreams: delivery 50 and review 30 are at or
// above the reserve, ux 20, backlog 15 and discovery 10 are held.

import (
	"context"
	"slices"
	"testing"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
)

var firstStreams = []objective.ObjectiveID{"delivery", "review"}

func reservePriority(n int) corecheckpoint.Modifications {
	return corecheckpoint.Modifications{QuotaReservePriority: &n}
}

func quotaOrder(ids ...string) corecheckpoint.Modifications {
	return corecheckpoint.Modifications{QuotaOrder: ids}
}

// releasing are the decisions that let held streams run before the reset.
var releasing = []struct {
	name     string
	choice   string
	mods     []corecheckpoint.Modifications
	released []objective.ObjectiveID
}{
	{"reject", corecheckpoint.ChoiceReject, nil, quotaHeldStreams},
	{"modify priority", corecheckpoint.ChoiceModify,
		[]corecheckpoint.Modifications{reservePriority(20)}, []objective.ObjectiveID{"ux"}},
	{"modify order", corecheckpoint.ChoiceModify,
		[]corecheckpoint.Modifications{quotaOrder("discovery")}, []objective.ObjectiveID{"discovery"}},
}

// asked is the five streams after one pass each on a burning week, with the
// quota checkpoint raised and not yet answered.
func asked(t *testing.T, cfg Config) (*fixture, providerquota.Window, corecheckpoint.Checkpoint) {
	t.Helper()
	f, week := checkpointFixture(t, cfg, burningWeek)
	passAll(t, f)
	return f, week, theQuotaCheckpoint(t, f)
}

// settle runs a few ticks and returns what they ran, sorted.
func settle(t *testing.T, f *fixture) []objective.ObjectiveID {
	t.Helper()
	var ran []objective.ObjectiveID
	for range 3 {
		ran = append(ran, tickAndSettle(t, f)...)
	}
	return sorted(ran)
}

func wantRan(t *testing.T, when string, got []objective.ObjectiveID, want ...objective.ObjectiveID) {
	t.Helper()
	if !slices.Equal(got, sorted(want)) {
		t.Errorf("%s: ran %v, want %v", when, got, sorted(want))
	}
}

// wantStillHeld checks each stream is deferred by the reserve until reset.
func wantStillHeld(t *testing.T, f *fixture, reset time.Time, ids ...objective.ObjectiveID) {
	t.Helper()
	for _, id := range ids {
		wantDeferred(t, f, id, reasonQuotaReserved, reset)
	}
}

func without(ids []objective.ObjectiveID, drop []objective.ObjectiveID) []objective.ObjectiveID {
	return slices.DeleteFunc(slices.Clone(ids), func(id objective.ObjectiveID) bool {
		return slices.Contains(drop, id)
	})
}

func TestApprovingKeepsTheDefaultHold(t *testing.T) {
	run := func(choice string) (ticks [][]objective.ObjectiveID) {
		f, week, cp := asked(t, checkpointConfig())
		t0 := f.clock
		if choice != "" {
			answer(t, f, cp.ID, choice)
		}
		for _, after := range []time.Duration{time.Minute, 2 * time.Hour, day, 3*day - time.Minute} {
			f.clock = t0.Add(after)
			ticks = append(ticks, settle(t, f))
			wantStillHeld(t, f, *week.ResetsAt, quotaHeldStreams...)
		}
		return ticks
	}

	unanswered, approved := run(""), run(corecheckpoint.ChoiceApprove)

	if !slices.EqualFunc(unanswered, approved, slices.Equal) {
		t.Errorf("approved ticks ran %v, want the same as with no answer %v", approved, unanswered)
	}
}

// The next tick after the answer runs what the decision released, which then
// keeps its cadence until the reset. The other held streams stay held.
func TestTheDecisionReleasesStreamsOnTheNextTick(t *testing.T) {
	for _, tc := range releasing {
		t.Run(tc.name, func(t *testing.T) {
			f, week, cp := asked(t, checkpointConfig())
			held := without(quotaHeldStreams, tc.released)

			answer(t, f, cp.ID, tc.choice, tc.mods...)
			f.clock = f.clock.Add(time.Minute)

			wantRan(t, "the next tick", sorted(tickAndSettle(t, f)), tc.released...)
			wantStillHeld(t, f, *week.ResetsAt, held...)

			for _, hour := range []string{"an hour later", "two hours later"} {
				f.clock = f.clock.Add(time.Hour + time.Minute)
				wantRan(t, hour, settle(t, f), append(slices.Clone(firstStreams), tc.released...)...)
			}
			wantStillHeld(t, f, *week.ResetsAt, held...)
		})
	}
}

// The question was about the reserve only: a short window that is nearly full
// still holds, and once it resets the lifted reserve no longer does.
func TestRejectingDoesNotLiftTheShortWindowRule(t *testing.T) {
	f, week, cp := asked(t, checkpointConfig())
	f.clock = f.clock.Add(time.Minute)
	short := spanning(f.clock, "five_hour", 0.95, 3*time.Hour, 2*time.Hour)
	f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{week, short}})
	for _, id := range quotaHeldStreams {
		f.pass(t, id, reconcile.TriggerManual)
		wantDeferred(t, f, id, reasonQuotaWindowFull, *short.ResetsAt)
	}

	answer(t, f, cp.ID, corecheckpoint.ChoiceReject)
	f.clock = f.clock.Add(time.Minute)
	for _, id := range settle(t, f) {
		if slices.Contains(quotaHeldStreams, id) {
			t.Errorf("%s ran while the short window is full", id)
		}
	}

	f.clock = short.ResetsAt.Add(time.Second)
	ran := settle(t, f)
	for _, id := range quotaHeldStreams {
		if !slices.Contains(ran, id) {
			t.Errorf("%s did not run after the short window reset, with the reserve rejected; ran %v", id, ran)
		}
	}
}

func TestARaisedReservePriorityHoldsARunningStream(t *testing.T) {
	f, week, cp := asked(t, checkpointConfig())

	answer(t, f, cp.ID, corecheckpoint.ChoiceModify, reservePriority(40))
	f.clock = f.clock.Add(time.Hour + time.Minute)

	wantRan(t, "once the cadence is due", settle(t, f), "delivery")
	wantDeferred(t, f, "review", reasonQuotaReserved, *week.ResetsAt)
	rows := quotaRows(t, f, "review")
	if len(rows) != 1 {
		t.Fatalf("review: %d quota audit rows, want 1", len(rows))
	}
	if rows[0]["threshold"] != float64(40) {
		t.Errorf("review: audit threshold = %v, want the decided 40", rows[0]["threshold"])
	}
}

// With one slot, the listed streams start first, in the listed order, before
// streams of a higher priority.
func TestTheDecidedOrderStartsFirst(t *testing.T) {
	cfg := checkpointConfig()
	cfg.MaxConcurrent = 1
	f, _, cp := asked(t, cfg)

	answer(t, f, cp.ID, corecheckpoint.ChoiceModify, quotaOrder("discovery", "ux"))
	f.clock = f.clock.Add(time.Hour + time.Minute)
	var ran []objective.ObjectiveID
	for range 6 {
		ran = append(ran, tickAndSettle(t, f)...)
	}

	want := []objective.ObjectiveID{"discovery", "ux", "delivery", "review"}
	if !slices.Equal(ran, want) {
		t.Errorf("the ticks started %v, want %v", ran, want)
	}
}

// After the reset the configured reserve holds the same streams again.
func TestTheDecisionEndsAtTheReset(t *testing.T) {
	for _, tc := range releasing {
		t.Run(tc.name, func(t *testing.T) {
			f, week, cp := asked(t, checkpointConfig())
			answer(t, f, cp.ID, tc.choice, tc.mods...)
			f.clock = f.clock.Add(time.Minute)
			wantRan(t, "before the reset", settle(t, f), tc.released...)

			f.clock = week.ResetsAt.Add(time.Hour)
			next := burningWeek(f.clock)
			f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{next}})
			wantRan(t, "after the reset", settle(t, f), firstStreams...)
			wantStillHeld(t, f, *next.ResetsAt, quotaHeldStreams...)
		})
	}
}

// A higher reserve priority ends at the reset too.
func TestARaisedReservePriorityEndsAtTheReset(t *testing.T) {
	f, week, cp := asked(t, checkpointConfig())
	answer(t, f, cp.ID, corecheckpoint.ChoiceModify, reservePriority(40))
	f.clock = f.clock.Add(time.Hour + time.Minute)
	wantRan(t, "before the reset", settle(t, f), "delivery")

	f.clock = week.ResetsAt.Add(time.Hour)
	next := burningWeek(f.clock)
	f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{next}})
	wantRan(t, "after the reset", settle(t, f), firstStreams...)
	wantStillHeld(t, f, *next.ResetsAt, quotaHeldStreams...)
}

func TestTheDecisionSurvivesARestart(t *testing.T) {
	for _, tc := range releasing {
		t.Run(tc.name, func(t *testing.T) {
			f, week, cp := asked(t, checkpointConfig())

			answer(t, f, cp.ID, tc.choice, tc.mods...)
			restart(t, f, reserveReader{windows: []providerquota.Window{week}})
			f.clock = f.clock.Add(time.Minute)

			wantRan(t, "the first tick after the restart", sorted(tickAndSettle(t, f)), tc.released...)
			wantStillHeld(t, f, *week.ResetsAt, without(quotaHeldStreams, tc.released)...)
		})
	}
}

func TestRejectingLeavesAPausedStreamPaused(t *testing.T) {
	f, _, cp := asked(t, checkpointConfig())
	if err := f.svc.Pause(context.Background(), "ux", "owner", "not now"); err != nil {
		t.Fatalf("pause: %v", err)
	}

	answer(t, f, cp.ID, corecheckpoint.ChoiceReject)
	f.clock = f.clock.Add(time.Minute)

	wantRan(t, "after the rejection", settle(t, f), "backlog", "discovery")
	if !f.state(t, "ux").Paused {
		t.Error("ux is no longer paused")
	}
}

// Only the quota hold is the decision's to lift.
func TestRejectingDoesNotWakeAnotherDeferral(t *testing.T) {
	f, _, cp := asked(t, checkpointConfig())
	until := f.clock.Add(2 * day)
	seedDue(t, f, "spent", 5, until, until)
	if err := f.store.SaveReconcileOutcome(context.Background(), reconcile.Outcome{
		ID: "spent-1", ObjectiveID: "spent", TwinID: f.state(t, "spent").TwinID,
		Trigger: reconcile.TriggerSchedule, Deferred: "budget_exhausted", DeferredUntil: until,
		StartedAt: f.clock, EndedAt: f.clock,
	}); err != nil {
		t.Fatalf("save outcome: %v", err)
	}

	answer(t, f, cp.ID, corecheckpoint.ChoiceReject)
	f.clock = f.clock.Add(time.Minute)

	wantRan(t, "after the rejection", settle(t, f), quotaHeldStreams...)
	wantScheduled(t, f, "spent", until)
}

func TestRejectingAnotherCheckpointReleasesNobody(t *testing.T) {
	f, week, _ := asked(t, checkpointConfig())
	svc := featurecp.NewService(f.store, f.svc.hub)
	other, err := svc.Create(context.Background(), "delivery", f.state(t, "delivery").TwinID, "stalled", "s",
		[]string{corecheckpoint.ChoiceApprove, corecheckpoint.ChoiceReject}, featurecp.CreateOptions{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	answer(t, f, other.ID, corecheckpoint.ChoiceReject)
	f.clock = f.clock.Add(time.Minute)

	wantRan(t, "after the other rejection", settle(t, f))
	wantStillHeld(t, f, *week.ResetsAt, quotaHeldStreams...)
}

// The quota did not come back for a stream the owner released.
func TestAReleasedStreamGetsNoQuotaReturnedEvent(t *testing.T) {
	for _, tc := range releasing {
		t.Run(tc.name, func(t *testing.T) {
			f, week, cp := asked(t, checkpointConfig())
			events := watch(t, f)
			var got []event.Event
			tick := func() []objective.ObjectiveID {
				ran := tickAndSettle(t, f)
				got = append(got, events(event.TypeQuotaReturned)...)
				return ran
			}

			answer(t, f, cp.ID, tc.choice, tc.mods...)
			f.clock = f.clock.Add(time.Minute)
			wantRan(t, "the next tick", sorted(tick()), tc.released...)

			f.clock = week.ResetsAt.Add(time.Second)
			for range len(reserveStreams) + 1 {
				tick()
			}
			for _, e := range got {
				if slices.Contains(tc.released, objective.ObjectiveID(e.ObjectiveID)) {
					t.Errorf("quota_returned for the released stream %s: %+v", e.ObjectiveID, e.Payload)
				}
			}
		})
	}
}
