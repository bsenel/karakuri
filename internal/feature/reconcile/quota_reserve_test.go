package reconcile

// Phase 53 step 4: the last of a quota window goes to the streams that come
// first, and no pass starts while a short window is nearly full. Both are
// deferrals, filed like a spent budget: sensed, recorded, scheduled at the
// reset, and held against nobody.

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

const (
	reasonQuotaReserved   = "quota_reserved"
	reasonQuotaWindowFull = "quota_window_full"
	reserveThreshold      = 30
)

// reserveStreams are the five streams of the roadmap's acceptance. Review sits
// exactly at the threshold, so it is not below it.
var reserveStreams = []struct {
	id       objective.ObjectiveID
	priority int
}{
	{"delivery", 50},
	{"review", reserveThreshold},
	{"ux", 20},
	{"backlog", 15},
	{"discovery", 10},
}

type reserveReader struct {
	windows []providerquota.Window
	err     error
}

func (r reserveReader) Windows(context.Context) ([]providerquota.Window, error) {
	return r.windows, r.err
}

// spanning is a window that started elapsed before now, resets left after it,
// and was observed now.
func spanning(now time.Time, name string, used float64, elapsed, left time.Duration) providerquota.Window {
	start, reset := now.Add(-elapsed), now.Add(left)
	return providerquota.Window{Name: name, UsedShare: &used, StartsAt: &start, ResetsAt: &reset, ObservedAt: now}
}

// burningWeek is at 80% with three of its seven days left: it projects 140%.
func burningWeek(now time.Time) providerquota.Window {
	return spanning(now, "seven_day", 0.8, 4*day, 3*day)
}

func reserveConfig() Config {
	return Config{
		QuotaReservePriority:     reserveThreshold,
		QuotaProjectionMargin:    0.05,
		QuotaShortWindowMaxShare: 0.9,
	}
}

func reserveFixture(t *testing.T, cfg Config, reader providerquota.Reader) *fixture {
	t.Helper()
	f := newFixture(t, cfg)
	f.use(t, map[string]string{"git": "aaa"})
	if reader != nil {
		f.svc.WithQuotaReader(reader)
	}
	for _, s := range reserveStreams {
		f.declare(t, objective.Objective{
			ID:       s.id,
			Priority: s.priority,
			Cadence:  &objective.Cadence{Every: "1h"},
			Autonomy: &objective.Autonomy{Level: objective.AutonomyAct, Ceiling: objective.AutonomyAct},
		})
	}
	return f
}

// passAll runs one pass of each stream and returns those the loop ran for.
func passAll(t *testing.T, f *fixture) map[objective.ObjectiveID]bool {
	t.Helper()
	before := f.loops.count()
	for _, s := range reserveStreams {
		f.pass(t, s.id, "")
	}
	ran := map[objective.ObjectiveID]bool{}
	for _, id := range f.ranSince(before) {
		ran[id] = true
	}
	return ran
}

func wantAllRan(t *testing.T, ran map[objective.ObjectiveID]bool) {
	t.Helper()
	for _, s := range reserveStreams {
		if !ran[s.id] {
			t.Errorf("%s started no loop, want it to run", s.id)
		}
	}
}

// wantDeferred checks a stream's pass was filed as a deferral until reset.
func wantDeferred(t *testing.T, f *fixture, id objective.ObjectiveID, reason string, reset time.Time) {
	t.Helper()
	o := latestOutcome(t, f, id)
	if o.Deferred != reason || !o.DeferredUntil.Equal(reset) {
		t.Errorf("%s: outcome deferred %q until %v, want %q until %v", id, o.Deferred, o.DeferredUntil, reason, reset)
	}
	if o.LoopID != "" || o.Error != "" {
		t.Errorf("%s: outcome loop %q error %q, want neither", id, o.LoopID, o.Error)
	}
	st := f.state(t, id)
	if st.NextReconcileAt == nil || !st.NextReconcileAt.Equal(reset) {
		t.Errorf("%s: NextReconcileAt = %v, want the reset %v", id, st.NextReconcileAt, reset)
	}
	if st.NextDueAt == nil || !st.NextDueAt.Equal(reset) {
		t.Errorf("%s: NextDueAt = %v, want the reset %v", id, st.NextDueAt, reset)
	}
}

// quotaRows is the payloads of the stream's quota deferral audit rows.
func quotaRows(t *testing.T, f *fixture, id objective.ObjectiveID) []map[string]any {
	t.Helper()
	rows, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
		ObjectiveID: string(id),
		Kind:        storage.ToolEventQuotaDeferral,
	})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		if err := json.Unmarshal([]byte(row.PayloadJSON), &out[i]); err != nil {
			t.Fatalf("audit payload %q: %v", row.PayloadJSON, err)
		}
	}
	return out
}

func wantRow(t *testing.T, f *fixture, id objective.ObjectiveID, want map[string]any, reset time.Time) {
	t.Helper()
	rows := quotaRows(t, f, id)
	if len(rows) != 1 {
		t.Errorf("%s: %d quota audit rows, want 1", id, len(rows))
		return
	}
	for key, w := range want {
		got := rows[0][key]
		if wf, ok := w.(float64); ok {
			if gf, ok := got.(float64); !ok || math.Abs(gf-wf) > 1e-9 {
				t.Errorf("%s: audit %s = %v, want %v", id, key, got, wf)
			}
		} else if got != w {
			t.Errorf("%s: audit %s = %v, want %v", id, key, got, w)
		}
	}
	said, _ := rows[0]["resets_at"].(string)
	if at, err := time.Parse(time.RFC3339, said); err != nil || !at.Equal(reset) {
		t.Errorf("%s: audit resets_at = %v, want %v", id, rows[0]["resets_at"], reset)
	}
}

// The roadmap's acceptance.
func TestTheLastOfAWeeklyWindowGoesToTheFirstStreams(t *testing.T) {
	f := reserveFixture(t, reserveConfig(), nil)
	week := burningWeek(f.clock)
	f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{week}})
	events, unsub := f.svc.hub.Subscribe(context.Background(), "obj:ux")
	defer unsub()

	ran := passAll(t, f)

	for _, id := range []objective.ObjectiveID{"delivery", "review"} {
		if !ran[id] {
			t.Errorf("%s started no loop, want it to keep its cadence", id)
		}
		if rows := quotaRows(t, f, id); len(rows) != 0 {
			t.Errorf("%s: quota audit rows %v, want none", id, rows)
		}
	}
	for _, s := range reserveStreams[2:] {
		if ran[s.id] {
			t.Errorf("%s started a loop, want it held", s.id)
		}
		wantDeferred(t, f, s.id, reasonQuotaReserved, *week.ResetsAt)
		wantRow(t, f, s.id, map[string]any{
			"reason":          reasonQuotaReserved,
			"window":          "seven_day",
			"used_share":      0.8,
			"projected_share": 1.4,
			"priority":        float64(s.priority),
			"threshold":       float64(reserveThreshold),
		}, *week.ResetsAt)
		wantBlockers(t, f.state(t, s.id),
			reconcile.Blocker{Kind: reconcile.BlockerDeferredQuota, Subject: string(s.id), Count: 1})
	}

	var sensed, deferred bool
	for done := false; !done; {
		select {
		case e := <-events:
			switch e.Type {
			case event.TypeReconcileSensed:
				sensed = true
			case event.TypeReconcileDeferred:
				deferred = e.Payload["reason"] == reasonQuotaReserved
			}
		default:
			done = true
		}
	}
	if !sensed || !deferred {
		t.Errorf("sensed %v, deferred event %v; want both: a held stream still looks and says why it did not run", sensed, deferred)
	}
}

func TestABurnThatLastsTheWindowHoldsNobody(t *testing.T) {
	f := reserveFixture(t, reserveConfig(), nil)
	// 40% after four of seven days projects 70%.
	f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{
		spanning(f.clock, "seven_day", 0.4, 4*day, 3*day),
	}})
	wantAllRan(t, passAll(t, f))
}

// Half the window has passed, so the projection is twice the share, and with a
// margin of 0.25 the reserve starts at exactly 0.75.
func TestTheProjectionMarginDecidesAtItsBoundary(t *testing.T) {
	for _, tc := range []struct {
		name   string
		margin float64
		used   float64
		held   bool
	}{
		{"at one less the margin", 0.25, 0.375, true},
		{"just under it", 0.25, 0.374, false},
		{"same burn, no margin", 0, 0.375, false},
		{"exactly exhaustion, no margin", 0, 0.5, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := reserveConfig()
			cfg.QuotaProjectionMargin = tc.margin
			f := reserveFixture(t, cfg, nil)
			week := spanning(f.clock, "seven_day", tc.used, 84*time.Hour, 84*time.Hour)
			f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{week}})

			f.pass(t, "ux", "")

			if !tc.held {
				if got := f.loops.count(); got != 1 {
					t.Errorf("ux ran %d loops, want 1", got)
				}
				return
			}
			if got := f.loops.count(); got != 0 {
				t.Errorf("ux ran %d loops, want 0", got)
			}
			wantDeferred(t, f, "ux", reasonQuotaReserved, *week.ResetsAt)
		})
	}
}

// Of several windows that project exhaustion, the stream waits for the last.
func TestAReservedStreamWaitsForTheLatestReset(t *testing.T) {
	for _, order := range []string{"short first", "long first"} {
		t.Run(order, func(t *testing.T) {
			f := reserveFixture(t, reserveConfig(), nil)
			short := spanning(f.clock, "five_hour", 0.6, 2*time.Hour, 3*time.Hour)
			week := burningWeek(f.clock)
			windows := []providerquota.Window{short, week}
			if order == "long first" {
				windows = []providerquota.Window{week, short}
			}
			f.svc.WithQuotaReader(reserveReader{windows: windows})

			f.pass(t, "ux", "")

			wantDeferred(t, f, "ux", reasonQuotaReserved, *week.ResetsAt)
		})
	}
}

func TestAThresholdOfZeroHoldsNobody(t *testing.T) {
	cfg := reserveConfig()
	cfg.QuotaReservePriority = 0
	f := reserveFixture(t, cfg, nil)
	f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{burningWeek(f.clock)}})
	wantAllRan(t, passAll(t, f))
}

// A short window above the share holds every stream, whatever its priority and
// whether or not the reserve is on.
func TestANearlyFullShortWindowHoldsEveryStream(t *testing.T) {
	for _, tc := range []struct {
		name      string
		threshold int
		length    time.Duration
	}{
		{"five hours", reserveThreshold, 5 * time.Hour},
		{"five hours, reserve off", 0, 5 * time.Hour},
		{"a day is still short", 0, day},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := reserveConfig()
			cfg.QuotaReservePriority = tc.threshold
			f := reserveFixture(t, cfg, nil)
			short := spanning(f.clock, "five_hour", 0.95, tc.length-time.Hour, time.Hour)
			f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{short}})

			if ran := passAll(t, f); len(ran) != 0 {
				t.Errorf("loops ran for %v, want none", ran)
			}
			for _, s := range reserveStreams {
				wantDeferred(t, f, s.id, reasonQuotaWindowFull, *short.ResetsAt)
				wantRow(t, f, s.id, map[string]any{
					"reason":     reasonQuotaWindowFull,
					"window":     "five_hour",
					"used_share": 0.95,
					"priority":   float64(s.priority),
					"threshold":  0.9,
				}, *short.ResetsAt)
			}
		})
	}
}

// With the reserve off, only the short-window rule could hold anybody here.
func TestOnlyAShortWindowAboveTheShareIsFull(t *testing.T) {
	for _, tc := range []struct {
		name   string
		max    float64
		window func(now time.Time) providerquota.Window
	}{
		{"at the share", 0.9, func(now time.Time) providerquota.Window {
			return spanning(now, "five_hour", 0.9, 4*time.Hour, time.Hour)
		}},
		{"below the share", 0.9, func(now time.Time) providerquota.Window {
			return spanning(now, "five_hour", 0.5, 4*time.Hour, time.Hour)
		}},
		{"share not said", 0.9, func(now time.Time) providerquota.Window {
			w := spanning(now, "five_hour", 0, 4*time.Hour, time.Hour)
			w.UsedShare = nil
			return w
		}},
		{"rule off", 0, func(now time.Time) providerquota.Window {
			return spanning(now, "five_hour", 1, 4*time.Hour, time.Hour)
		}},
		{"a week is not short", 0.9, func(now time.Time) providerquota.Window {
			return spanning(now, "seven_day", 0.95, 7*day-time.Hour, time.Hour)
		}},
		{"longer than a day is not short", 0.9, func(now time.Time) providerquota.Window {
			return spanning(now, "w", 0.95, 24*time.Hour, time.Hour)
		}},
		{"unknown length is not short", 0.9, func(now time.Time) providerquota.Window {
			w := spanning(now, "overage", 0.95, 4*time.Hour, time.Hour)
			w.StartsAt = nil
			return w
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := reserveConfig()
			cfg.QuotaReservePriority = 0
			cfg.QuotaShortWindowMaxShare = tc.max
			f := reserveFixture(t, cfg, nil)
			f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{tc.window(f.clock)}})
			wantAllRan(t, passAll(t, f))
		})
	}
}

func TestAnUnknownQuotaHoldsNobody(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reader providerquota.Reader
	}{
		{"no reader", nil},
		{"unsupported", reserveReader{err: providerquota.ErrUnsupported}},
		{"failing", reserveReader{err: errors.New("boom")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := reserveFixture(t, reserveConfig(), tc.reader)
			wantAllRan(t, passAll(t, f))
		})
	}
}

func TestAWindowWhoseResetHasPassedHoldsNobody(t *testing.T) {
	f := reserveFixture(t, reserveConfig(), nil)
	windows := []providerquota.Window{
		spanning(f.clock, "five_hour", 1, 5*time.Hour+time.Minute, -time.Minute),
		spanning(f.clock, "seven_day", 1, 7*day+time.Minute, -time.Minute),
	}
	// Observed while they still ran, so that only the clock says they are over.
	for i := range windows {
		windows[i].ObservedAt = f.clock.Add(-time.Hour)
	}
	f.svc.WithQuotaReader(reserveReader{windows: windows})
	wantAllRan(t, passAll(t, f))
}

func TestAHeldStreamRunsAgainOnceTheResetPasses(t *testing.T) {
	f := reserveFixture(t, reserveConfig(), nil)
	week := burningWeek(f.clock)
	f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{week}})

	f.pass(t, "ux", "")
	if got := f.loops.count(); got != 0 {
		t.Fatalf("ux ran %d loops while reserved, want 0", got)
	}

	f.clock = week.ResetsAt.Add(time.Second)
	f.pass(t, "ux", "")
	if got := f.loops.count(); got != 1 {
		t.Errorf("ux ran %d loops after the reset, want 1", got)
	}
}

// A deferral is nobody's failure and nobody's stall, however often it happens.
func TestAQuotaDeferralMovesNoBreakerOrStallCount(t *testing.T) {
	for _, tc := range []struct {
		reason string
		window func(now time.Time) providerquota.Window
	}{
		{reasonQuotaReserved, burningWeek},
		{reasonQuotaWindowFull, func(now time.Time) providerquota.Window {
			return spanning(now, "five_hour", 0.95, 4*time.Hour, time.Hour)
		}},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			f := reserveFixture(t, reserveConfig(), nil)
			window := tc.window(f.clock)
			f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{window}})
			st := f.state(t, "ux")
			st.ConsecutiveFailures, st.ScoreStreak = 2, 2
			if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
				t.Fatalf("seed counts: %v", err)
			}

			for range 4 {
				f.pass(t, "ux", reconcile.TriggerManual)
			}

			if got := latestOutcome(t, f, "ux").Deferred; got != tc.reason {
				t.Errorf("deferred %q, want %q", got, tc.reason)
			}
			st = f.state(t, "ux")
			if st.ConsecutiveFailures != 2 || st.ScoreStreak != 2 || st.Paused {
				t.Errorf("consecutive_failures %d, score_streak %d, paused %v; want 2, 2, false",
					st.ConsecutiveFailures, st.ScoreStreak, st.Paused)
			}
			if got := f.loops.count(); got != 0 {
				t.Errorf("ux ran %d loops, want 0", got)
			}
		})
	}
}
