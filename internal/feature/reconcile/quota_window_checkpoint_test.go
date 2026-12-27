package reconcile

// Phase 53 step 6, with two windows at once: a question or a decision about one
// reset says nothing about a later one.

import (
	"context"
	"slices"
	"testing"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// twoWindows is a five-hour window over the bar and a week that is under it
// (96 h old, 52% used, so 91%) until two hours later (57%, so 98%).
type twoWindows struct {
	week, hotWeek, five providerquota.Window
}

func (w twoWindows) calm() reserveReader {
	return reserveReader{windows: []providerquota.Window{w.five, w.week}}
}

func (w twoWindows) hot() reserveReader {
	return reserveReader{windows: []providerquota.Window{w.five, w.hotWeek}}
}

// askedAboutFiveHours raises the five-hour question from delivery's pass.
// below is how many passes of the lower streams ran earlier in the week.
func askedAboutFiveHours(
	t *testing.T, cfg Config, below int,
) (*fixture, twoWindows, corecheckpoint.Checkpoint) {
	t.Helper()
	f := reserveFixture(t, cfg, nil)
	f.loops.criteriaMet = 1.0
	t0 := f.clock
	w := twoWindows{
		week:    spanning(t0, "seven_day", 0.52, 96*time.Hour, 72*time.Hour),
		hotWeek: spanning(t0.Add(2*time.Hour), "seven_day", 0.57, 98*time.Hour, 70*time.Hour),
		five:    spanning(t0, "five_hour", 0.3, time.Hour, 4*time.Hour),
	}
	f.svc.WithQuotaReader(w.calm())
	for i := range below {
		countedPass(t, f, quotaHeldStreams[i%len(quotaHeldStreams)], i,
			t0.Add(-2*day+time.Duration(i)*time.Minute), true)
	}
	countedPass(t, f, "delivery", 0, t0.Add(-30*time.Minute), true)

	f.pass(t, "delivery", "")

	cp := theQuotaCheckpoint(t, f)
	if cp.ExpiresAt == nil || !cp.ExpiresAt.Equal(*w.five.ResetsAt) {
		t.Fatalf("ExpiresAt = %v, want the five-hour reset %v", cp.ExpiresAt, w.five.ResetsAt)
	}
	return f, w, cp
}

func wantStatus(t *testing.T, f *fixture, id string, want corecheckpoint.Status) {
	t.Helper()
	cp, err := f.store.GetCheckpoint(context.Background(), id)
	if err != nil {
		t.Fatalf("get checkpoint: %v", err)
	}
	if cp.Status != want {
		t.Errorf("checkpoint %s is %q, want %q", id, cp.Status, want)
	}
}

func TestTheWeekIsAskedAboutWhileTheFiveHourQuestionIsOpen(t *testing.T) {
	f, w, short := askedAboutFiveHours(t, checkpointConfig(), 0)

	f.clock = f.clock.Add(2 * time.Hour)
	f.svc.WithQuotaReader(w.hot())
	passHeld(t, f)
	passAll(t, f)

	long := theQuotaCheckpoint(t, f)
	if long.ExpiresAt == nil || !long.ExpiresAt.Equal(*w.hotWeek.ResetsAt) {
		t.Errorf("ExpiresAt = %v, want the weekly reset %v", long.ExpiresAt, w.hotWeek.ResetsAt)
	}
	wantStatus(t, f, short.ID, corecheckpoint.StatusSuperseded)
}

// The bound is far off, so only the priority streams' estimate asks, and with
// many lower passes earlier in the week it asks about the five hours only.
func TestRejectingTheShortQuestionKeepsWhatTheWeekHolds(t *testing.T) {
	cfg := checkpointConfig()
	cfg.QuotaCheckpointAfter = 1000 * time.Hour
	f, w, short := askedAboutFiveHours(t, cfg, 30)

	f.pass(t, "ux", reconcile.TriggerManual)
	wantDeferred(t, f, "ux", reasonQuotaReserved, *w.five.ResetsAt)
	f.clock = f.clock.Add(2 * time.Hour)
	f.svc.WithQuotaReader(w.hot())
	f.pass(t, "backlog", reconcile.TriggerManual)
	wantDeferred(t, f, "backlog", reasonQuotaReserved, *w.hotWeek.ResetsAt)
	wantQuotaCheckpoints(t, f, 1, 0)

	answer(t, f, short.ID, corecheckpoint.ChoiceReject)
	f.clock = f.clock.Add(time.Minute)
	f.pass(t, "discovery", reconcile.TriggerManual)
	wantDeferred(t, f, "discovery", reasonQuotaReserved, *w.hotWeek.ResetsAt)

	// A later reading has the week under the bar again, so what is woken runs.
	f.svc.WithQuotaReader(w.calm())
	ran := sorted(tickAndSettle(t, f))
	wantStillHeld(t, f, *w.hotWeek.ResetsAt, "backlog", "discovery")
	if !slices.Contains(ran, objective.ObjectiveID("ux")) {
		t.Errorf("ran %v, want ux, which only the five hours held", ran)
	}
}

// Two answered questions are both ahead of their reset, and a restart reads
// them from the store: the one that covers the week decides for the week.
func TestAfterARestartTheCoveringDecisionIsUsed(t *testing.T) {
	f, w, short := askedAboutFiveHours(t, checkpointConfig(), 0)
	answer(t, f, short.ID, corecheckpoint.ChoiceReject)
	f.clock = f.clock.Add(2 * time.Hour)
	f.svc.WithQuotaReader(w.hot())
	f.pass(t, "ux", reconcile.TriggerManual)
	f.pass(t, "discovery", reconcile.TriggerManual)
	wantQuotaCheckpoints(t, f, 1, 1)
	open, _ := quotaCheckpoints(t, f)
	answer(t, f, open[0].ID, corecheckpoint.ChoiceModify, quotaOrder("discovery"))

	restart(t, f, w.hot())
	f.clock = f.clock.Add(time.Minute)

	// Delivery and review are due by their cadence too.
	wantRan(t, "the next tick", sorted(tickAndSettle(t, f)), "delivery", "discovery", "review")
	wantStillHeld(t, f, *w.hotWeek.ResetsAt, "ux")
	f.pass(t, "backlog", reconcile.TriggerManual)
	wantDeferred(t, f, "backlog", reasonQuotaReserved, *w.hotWeek.ResetsAt)
}

// A provider may report the same reset a few seconds apart between reads.
func TestAResetThatMovesBySecondsIsNotAskedAgain(t *testing.T) {
	for _, choice := range []string{"", corecheckpoint.ChoiceReject} {
		t.Run("answered "+choice, func(t *testing.T) {
			f, week, cp := asked(t, checkpointConfig())
			if choice != "" {
				answer(t, f, cp.ID, choice)
			}
			later := week.ResetsAt.Add(20 * time.Second)
			week.ResetsAt = &later
			restart(t, f, reserveReader{windows: []providerquota.Window{week}})
			f.clock = f.clock.Add(time.Minute)

			// Forced: none of them is due, and a pass that is not due asks nothing.
			for _, id := range quotaHeldStreams {
				f.pass(t, id, reconcile.TriggerManual)
			}

			if choice == "" {
				if got := theQuotaCheckpoint(t, f); got.ID != cp.ID {
					t.Errorf("checkpoint %s, want still %s", got.ID, cp.ID)
				}
				return
			}
			wantQuotaCheckpoints(t, f, 0, 1)
			for _, id := range quotaHeldStreams {
				if o := latestOutcome(t, f, id); o.Deferred != "" {
					t.Errorf("%s: deferred %q, want the reject to cover the moved reset", id, o.Deferred)
				}
			}
		})
	}
}
