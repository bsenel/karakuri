package reconcile

// Phase 53 step 6: the owner is asked about the quota trade-off through one
// checkpoint for the whole deployment. Nothing waits for the answer: the hold
// of step 4 is the default.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/platform/storage"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

const reasonQuotaTradeoff = "quota_tradeoff"

var quotaHeldStreams = []objective.ObjectiveID{"ux", "backlog", "discovery"}

func checkpointConfig() Config {
	cfg := reserveConfig()
	cfg.QuotaCheckpointAfter = day
	return cfg
}

// checkpointFixture is the five streams on the given window.
func checkpointFixture(t *testing.T, cfg Config, window func(time.Time) providerquota.Window) (*fixture, providerquota.Window) {
	t.Helper()
	f := reserveFixture(t, cfg, nil)
	f.loops.criteriaMet = 1.0
	w := window(f.clock)
	f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{w}})
	return f, w
}

// passHeld runs a pass of the streams below the reserve priority only, so no
// loop runs and there is no pass to count.
func passHeld(t *testing.T, f *fixture) {
	t.Helper()
	for _, id := range quotaHeldStreams {
		f.pass(t, id, "")
		if o := latestOutcome(t, f, id); o.Deferred != reasonQuotaReserved {
			t.Fatalf("%s: outcome deferred %q, want %q", id, o.Deferred, reasonQuotaReserved)
		}
	}
}

func quotaCheckpoints(t *testing.T, f *fixture) (pending, resolved []corecheckpoint.Checkpoint) {
	t.Helper()
	ctx := context.Background()
	open, err := f.store.ListPendingCheckpoints(ctx, "")
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	closed, err := f.store.ListResolvedCheckpoints(ctx, storage.ResolvedCheckpointFilter{})
	if err != nil {
		t.Fatalf("list resolved: %v", err)
	}
	for _, cp := range open {
		if cp.Reason == reasonQuotaTradeoff {
			pending = append(pending, cp)
		}
	}
	for _, cp := range closed {
		if cp.Reason == reasonQuotaTradeoff {
			resolved = append(resolved, cp)
		}
	}
	return pending, resolved
}

func wantQuotaCheckpoints(t *testing.T, f *fixture, pending, resolved int) {
	t.Helper()
	open, closed := quotaCheckpoints(t, f)
	if len(open) != pending || len(closed) != resolved {
		t.Fatalf("quota_tradeoff checkpoints: %d pending and %d resolved, want %d and %d",
			len(open), len(closed), pending, resolved)
	}
}

func theQuotaCheckpoint(t *testing.T, f *fixture) corecheckpoint.Checkpoint {
	t.Helper()
	wantQuotaCheckpoints(t, f, 1, 0)
	open, _ := quotaCheckpoints(t, f)
	return open[0]
}

func answer(t *testing.T, f *fixture, id, choice string, mods ...corecheckpoint.Modifications) {
	t.Helper()
	d := corecheckpoint.Decision{Choice: choice, Approver: "user:ada"}
	if len(mods) > 0 {
		d.Modifications = &mods[0]
	}
	err := featurecp.NewService(f.store, f.svc.hub).Resolve(context.Background(), id, d)
	if err != nil {
		t.Fatalf("resolve %s: %v", choice, err)
	}
}

// restart replaces the service with a new one on the same store.
func restart(t *testing.T, f *fixture, reader providerquota.Reader) {
	t.Helper()
	old := f.svc
	f.svc = NewService(f.store, f.loops, old.envReg, nil, featurecp.NewService(f.store, old.hub), old.hub,
		karakuriquota.Deps{}, old.cfg)
	f.svc.now = func() time.Time { return f.clock }
	f.svc.WithQuotaReader(reader)
}

// containsAny reports whether s holds one of the ways of writing a value.
func containsAny(s string, ways ...string) bool {
	return slices.ContainsFunc(ways, func(w string) bool { return strings.Contains(s, w) })
}

func TestALongQuotaHoldRaisesOneCheckpoint(t *testing.T) {
	f, week := checkpointFixture(t, checkpointConfig(), burningWeek)

	passHeld(t, f)

	cp := theQuotaCheckpoint(t, f)
	options := slices.Clone(cp.Options)
	slices.Sort(options)
	if want := []string{"approve", "modify", "reject"}; !slices.Equal(options, want) {
		t.Errorf("options = %v, want approve, modify, reject", cp.Options)
	}
	if cp.ExpiresAt == nil || !cp.ExpiresAt.Equal(*week.ResetsAt) {
		t.Errorf("ExpiresAt = %v, want the reset %v", cp.ExpiresAt, week.ResetsAt)
	}
	summary := strings.ToLower(cp.Summary)
	for what, ways := range map[string][]string{
		"the window":                {"seven_day"},
		"the used share":            {"80%", "0.8"},
		"the projected share":       {"140%", "1.4"},
		"the held stream ux":        {"ux"},
		"the held stream backlog":   {"backlog"},
		"the held stream discovery": {"discovery"},
		"until when":                {"2026-03-07"},
		"the default":               {"default"},
		"that the default holds":    {"hold", "held"},
	} {
		if !containsAny(summary, ways...) {
			t.Errorf("summary does not name %s (one of %q): %q", what, ways, cp.Summary)
		}
	}
}

func TestAHoldWithinTheBoundRaisesNoCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bound  time.Duration
		window func(time.Time) providerquota.Window
	}{
		{"half a day left, bound of a day", day, func(now time.Time) providerquota.Window {
			return spanning(now, "seven_day", 0.95, 6*day+12*time.Hour, 12*time.Hour)
		}},
		{"three days left, bound of four", 4 * day, burningWeek},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := checkpointConfig()
			cfg.QuotaCheckpointAfter = tc.bound
			f, _ := checkpointFixture(t, cfg, tc.window)

			passHeld(t, f)

			wantQuotaCheckpoints(t, f, 0, 0)
		})
	}
}

// Several streams, passes and ticks, and a restart, give one checkpoint for a
// reset, answered or not.
func TestOneQuotaCheckpointForEachReset(t *testing.T) {
	for _, choice := range []string{"", corecheckpoint.ChoiceApprove, corecheckpoint.ChoiceReject} {
		t.Run("answered "+choice, func(t *testing.T) {
			f, week := checkpointFixture(t, checkpointConfig(), burningWeek)
			reader := reserveReader{windows: []providerquota.Window{week}}
			t0 := f.clock

			passAll(t, f)
			first := theQuotaCheckpoint(t, f)
			pending, resolved := 1, 0
			if choice != "" {
				answer(t, f, first.ID, choice)
				pending, resolved = 0, 1
			}

			again := func() {
				t.Helper()
				f.clock = f.clock.Add(time.Hour)
				passAll(t, f)
				f.clock = f.clock.Add(time.Hour)
				tickAndSettle(t, f)
				tickAndSettle(t, f)
				wantQuotaCheckpoints(t, f, pending, resolved)
			}
			again()
			restart(t, f, reader)
			again()

			// After the reset a new long hold is a new question.
			if choice == "" {
				answer(t, f, first.ID, corecheckpoint.ChoiceReject)
				resolved = 1
			}
			f.clock = t0.Add(3*day + time.Hour)
			next := burningWeek(f.clock)
			f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{next}})
			passAll(t, f)
			passAll(t, f)

			wantQuotaCheckpoints(t, f, 1, resolved)
			open, _ := quotaCheckpoints(t, f)
			if open[0].ExpiresAt == nil || !open[0].ExpiresAt.Equal(*next.ResetsAt) {
				t.Errorf("ExpiresAt = %v, want the new reset %v", open[0].ExpiresAt, next.ResetsAt)
			}
		})
	}
}

// countedPass stores a pass of a stream that started at. An empty loop ID is a
// pass that only sensed.
func countedPass(t *testing.T, f *fixture, id objective.ObjectiveID, n int, at time.Time, loop bool) {
	t.Helper()
	o := reconcile.Outcome{
		ID:          fmt.Sprintf("counted-%s-%d-%d", id, n, at.Unix()),
		ObjectiveID: id,
		TwinID:      f.state(t, id).TwinID,
		Trigger:     reconcile.TriggerSchedule,
		StartedAt:   at,
		EndedAt:     at.Add(time.Minute),
	}
	if loop {
		o.LoopID = "loop-" + o.ID
	}
	if err := f.store.SaveReconcileOutcome(context.Background(), o); err != nil {
		t.Fatalf("save outcome: %v", err)
	}
}

// The bound is set far off, so only the priority streams' own projection can
// raise. burningWeek has used 0.8 and burns 0.6 more by the reset, so they run
// out (0.95 with the margin) when their share of the passes is a quarter.
func TestPriorityStreamsProjectedToRunOutRaiseTheCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name string
		// Loop-running passes in this window.
		first, below int
		// Passes that must not count.
		firstSensed, firstBefore int
		raised                   bool
	}{
		{name: "half of the passes", first: 5, below: 5, raised: true},
		{name: "within the margin of running out", first: 3, below: 7, raised: true},
		{name: "a fifth of the passes", first: 2, below: 8},
		{name: "no pass to count"},
		{name: "sense-only passes do not count", below: 5, firstSensed: 20},
		{name: "passes before the window do not count", first: 1, below: 9, firstBefore: 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := checkpointConfig()
			cfg.QuotaCheckpointAfter = 1000 * time.Hour
			f, week := checkpointFixture(t, cfg, burningWeek)
			inside := f.clock.Add(-2 * day)
			seed := func(ids []objective.ObjectiveID, n int, at time.Time, loop bool) {
				for i := range n {
					countedPass(t, f, ids[i%len(ids)], i, at.Add(time.Duration(i)*time.Minute), loop)
				}
			}
			first := []objective.ObjectiveID{"delivery", "review"}
			seed(first, tc.first, inside, true)
			seed(quotaHeldStreams, tc.below, inside.Add(time.Hour), true)
			seed(first, tc.firstSensed, inside.Add(2*time.Hour), false)
			seed(first, tc.firstBefore, week.StartsAt.Add(-day), true)

			passHeld(t, f)

			if !tc.raised {
				wantQuotaCheckpoints(t, f, 0, 0)
				return
			}
			cp := theQuotaCheckpoint(t, f)
			summary := strings.ToLower(cp.Summary)
			if !strings.Contains(summary, "estimate") || !strings.Contains(summary, "pass") {
				t.Errorf("summary does not call it an estimate from pass counts: %q", cp.Summary)
			}
		})
	}
}

// Nobody answers: the hold stands until the reset, the others keep their
// cadence, and no pass waits on the checkpoint.
func TestAnUnansweredQuotaCheckpointKeepsTheHold(t *testing.T) {
	f, week := checkpointFixture(t, checkpointConfig(), burningWeek)
	f.svc.WithCheckpointSweeper(featurecp.NewService(f.store, f.svc.hub))
	t0 := f.clock

	passAll(t, f)
	cp := theQuotaCheckpoint(t, f)
	for _, s := range reserveStreams {
		if st := f.state(t, s.id); st.ActiveLoopID != "" {
			t.Errorf("%s: waits on loop %q", s.id, st.ActiveLoopID)
		}
	}

	for _, after := range []time.Duration{2 * time.Hour, day, 3*day - time.Minute} {
		f.clock = t0.Add(after)
		ran := append(tickAndSettle(t, f), tickAndSettle(t, f)...)
		if got, want := sorted(ran), []objective.ObjectiveID{"delivery", "review"}; !slices.Equal(got, want) {
			t.Errorf("%v after: the ticks ran %v, want %v", after, got, want)
		}
		if got := theQuotaCheckpoint(t, f); got.ID != cp.ID {
			t.Errorf("%v after: checkpoint %s, want still %s", after, got.ID, cp.ID)
		}
	}

	f.clock = week.ResetsAt.Add(time.Second)
	var ran []objective.ObjectiveID
	for range 3 {
		ran = append(ran, tickAndSettle(t, f)...)
	}
	for _, id := range quotaHeldStreams {
		if !slices.Contains(ran, id) {
			t.Errorf("%s did not start after the reset; ran %v", id, ran)
		}
	}
}

func TestNoQuotaCheckpointWithoutAQuotaOrAReserve(t *testing.T) {
	week := burningWeek(time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC))
	off := checkpointConfig()
	off.QuotaReservePriority = 0
	for _, tc := range []struct {
		name   string
		cfg    Config
		reader providerquota.Reader
	}{
		{"unsupported", checkpointConfig(), reserveReader{err: providerquota.ErrUnsupported}},
		{"read error", checkpointConfig(), reserveReader{err: errors.New("boom")}},
		{"reserve off", off, reserveReader{windows: []providerquota.Window{week}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := reserveFixture(t, tc.cfg, tc.reader)

			passAll(t, f)

			wantQuotaCheckpoints(t, f, 0, 0)
		})
	}
}
