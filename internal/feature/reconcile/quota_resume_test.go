package reconcile

// Phase 53 step 5: continuing after a quota hold is scheduled, not remembered.
// Every held stream carries the return time as its next reconcile, an event
// says the quota is back, and the held streams start in priority order.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// The short and the weekly reset the hold is run across.
var resumeResets = []struct {
	name  string
	until time.Duration
}{
	{"short window", 2 * time.Hour},
	{"weekly window", 74*time.Hour + 33*time.Minute + 54*time.Second},
}

// wantScheduled checks a stream's next reconcile and next due time are at.
func wantScheduled(t *testing.T, f *fixture, id objective.ObjectiveID, at time.Time) {
	t.Helper()
	st := f.state(t, id)
	if st.NextReconcileAt == nil || !st.NextReconcileAt.Equal(at) {
		t.Errorf("%s: NextReconcileAt = %v, want %v", id, st.NextReconcileAt, at)
	}
	if st.NextDueAt == nil || !st.NextDueAt.Equal(at) {
		t.Errorf("%s: NextDueAt = %v, want %v", id, st.NextDueAt, at)
	}
}

// seedDue declares a stream on an hourly cadence with the given schedule.
func seedDue(t *testing.T, f *fixture, id objective.ObjectiveID, priority int, due, reconcileAt time.Time) {
	t.Helper()
	f.declare(t, objective.Objective{
		ID:       id,
		Priority: priority,
		Cadence:  &objective.Cadence{Every: "1h"},
		Autonomy: &objective.Autonomy{Level: objective.AutonomyAct, Ceiling: objective.AutonomyAct},
	})
	st := f.state(t, id)
	st.NextDueAt, st.NextReconcileAt = &due, &reconcileAt
	if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("seed due state: %v", err)
	}
}

// watch subscribes to every event. The returned function drains what has been
// published since it was last called and keeps the events of the given type.
// Call it after each tick: the hub drops what a full channel cannot take.
func watch(t *testing.T, f *fixture) func(typ string) []event.Event {
	t.Helper()
	ch, unsub := f.svc.hub.Subscribe(context.Background(), "_global")
	t.Cleanup(unsub)
	return func(typ string) []event.Event {
		var out []event.Event
		for {
			select {
			case e := <-ch:
				if e.Type == typ {
					out = append(out, e)
				}
			default:
				return out
			}
		}
	}
}

// payloadTime reads a time from an event payload, as a time.Time or RFC 3339.
func payloadTime(v any) (time.Time, bool) {
	switch at := v.(type) {
	case time.Time:
		return at, true
	case string:
		parsed, err := time.Parse(time.RFC3339Nano, at)
		return parsed, err == nil
	}
	return time.Time{}, false
}

// wantReturned checks there is exactly one quota_returned event for each of
// ids, carrying that stream's IDs, why it was held and until when in
// "reason" and "held_until", and naming no other stream.
func wantReturned(t *testing.T, f *fixture, got []event.Event, reason string, until time.Time, ids ...objective.ObjectiveID) {
	t.Helper()
	byStream := map[objective.ObjectiveID][]event.Event{}
	for _, e := range got {
		id := objective.ObjectiveID(e.ObjectiveID)
		byStream[id] = append(byStream[id], e)
		if !slices.Contains(ids, id) {
			t.Errorf("quota_returned for %q, which was not held: %+v", id, e)
		}
	}
	for _, id := range ids {
		if len(byStream[id]) != 1 {
			t.Errorf("%s: %d quota_returned events, want 1", id, len(byStream[id]))
			continue
		}
		e := byStream[id][0]
		if twin := f.state(t, id).TwinID; e.TwinID != twin {
			t.Errorf("%s: event twin %q, want %q", id, e.TwinID, twin)
		}
		if e.Payload["reason"] != reason {
			t.Errorf("%s: event reason = %v, want %q", id, e.Payload["reason"], reason)
		}
		if at, ok := payloadTime(e.Payload["held_until"]); !ok || !at.Equal(until) {
			t.Errorf("%s: event held_until = %v, want %v", id, e.Payload["held_until"], until)
		}
		raw, err := json.Marshal(e.Payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		for _, other := range ids {
			if other != id && strings.Contains(string(raw), string(other)) {
				t.Errorf("%s: event payload names %q: %s", id, other, raw)
			}
		}
	}
}

// The stream whose own pass was refused is scheduled at the return time, not at
// its cadence's slot.
func TestAQuotaRefusedPassIsScheduledAtTheReturn(t *testing.T) {
	for _, tc := range resumeResets {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10})
			f.use(t, map[string]string{"git": "aaa"})
			t0 := quotaOutAtStart(t, f, tc.until)

			wantScheduled(t, f, holdUX, t0.Add(tc.until))
		})
	}
}

// A stream that comes due during the hold never starts a pass, and is still
// scheduled at the return time. One that was only due to sense, with its next
// reconcile past the return, keeps that reconcile time.
func TestAStreamHeldWithoutAPassIsScheduledAtTheReturn(t *testing.T) {
	f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10})
	f.use(t, map[string]string{"git": "aaa"})
	t0 := quotaOutAtStart(t, f, 2*time.Hour)
	later := t0.Add(24 * time.Hour)
	seedDue(t, f, "sensing", 5, t0.Add(30*time.Minute), later)

	f.clock = t0.Add(time.Hour)
	if ran := tickAndSettle(t, f); len(ran) != 0 {
		t.Fatalf("during the hold the tick started %v, want nothing", ran)
	}

	reset := t0.Add(2 * time.Hour)
	wantScheduled(t, f, holdDelivery, reset)
	wantScheduled(t, f, holdDiscovery, reset)
	st := f.state(t, "sensing")
	if st.NextDueAt == nil || !st.NextDueAt.Equal(reset) {
		t.Errorf("sensing: NextDueAt = %v, want the return %v", st.NextDueAt, reset)
	}
	if st.NextReconcileAt == nil || !st.NextReconcileAt.Equal(later) {
		t.Errorf("sensing: NextReconcileAt = %v, want it left at %v", st.NextReconcileAt, later)
	}
}

func TestAProbeRefusedAgainMovesEveryHeldStreamToTheLaterTime(t *testing.T) {
	f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10})
	f.use(t, map[string]string{"git": "aaa"})
	t0 := quotaOutAtStart(t, f, 2*time.Hour)
	f.clock = t0.Add(time.Hour)
	tickAndSettle(t, f)

	probeAt := t0.Add(2 * time.Hour)
	f.clock = probeAt
	quotaPass(f, 3*time.Hour)
	if ran := tickAndSettle(t, f); !slices.Equal(ran, []objective.ObjectiveID{holdDelivery}) {
		t.Fatalf("at the return the tick started %v, want the probe by %q", ran, holdDelivery)
	}
	f.clock = probeAt.Add(time.Minute)
	if ran := tickAndSettle(t, f); len(ran) != 0 {
		t.Fatalf("after the refused probe the tick started %v, want nothing", ran)
	}

	for _, id := range []objective.ObjectiveID{holdDelivery, holdUX, holdDiscovery} {
		wantScheduled(t, f, id, probeAt.Add(3*time.Hour))
	}
}

// With no time from the provider the streams wait for the next probe, and that
// guess is not recorded or published as the provider's reset.
func TestAHoldWithNoReturnTimeIsScheduledAtTheNextProbe(t *testing.T) {
	const backoff = 2 * time.Hour
	f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10, QuotaProbeBackoff: backoff})
	f.use(t, map[string]string{"git": "aaa"})
	events := watch(t, f)
	t0 := quotaOutAtStart(t, f, 0)

	f.clock = t0.Add(time.Hour)
	if ran := tickAndSettle(t, f); len(ran) != 0 {
		t.Fatalf("during the hold the tick started %v, want nothing", ran)
	}

	streams := []objective.ObjectiveID{holdDelivery, holdUX, holdDiscovery}
	for _, id := range streams {
		wantScheduled(t, f, id, t0.Add(backoff))
		history, err := f.svc.History(context.Background(), id, 10)
		if err != nil {
			t.Fatalf("history: %v", err)
		}
		for _, o := range history {
			if !o.DeferredUntil.IsZero() {
				t.Errorf("%s: outcome deferred until %v, want no time: the provider gave none", id, o.DeferredUntil)
			}
		}
	}
	for _, e := range events(event.TypeReconcileDeferred) {
		if at, ok := e.Payload["resets_at"]; ok {
			t.Errorf("%s: event resets_at = %v, want none: the provider gave no time", e.ObjectiveID, at)
		}
	}
}

// Moving only the clock: nothing starts before the reset, the highest-priority
// stream probes at it, and the others follow by priority.
func TestEveryHeldStreamStartsAgainAtTheReset(t *testing.T) {
	for _, tc := range resumeResets {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, Config{MaxConcurrent: 1, BreakerFailures: 10})
			f.use(t, map[string]string{"git": "aaa"})
			t0 := quotaOutAtStart(t, f, tc.until)
			reset := t0.Add(tc.until)

			for _, at := range []time.Time{t0.Add(time.Hour), t0.Add(tc.until / 2), reset.Add(-time.Second)} {
				f.clock = at
				if ran := tickAndSettle(t, f); len(ran) != 0 {
					t.Fatalf("at %v, before the reset, the tick started %v, want nothing", at, ran)
				}
			}
			for _, id := range []objective.ObjectiveID{holdDelivery, holdUX, holdDiscovery} {
				wantScheduled(t, f, id, reset)
			}

			f.clock = reset
			backPass(f)
			var got []objective.ObjectiveID
			for range 3 {
				got = append(got, tickAndSettle(t, f)...)
			}
			want := []objective.ObjectiveID{holdDelivery, holdUX, holdDiscovery}
			if !slices.Equal(got, want) {
				t.Errorf("from the reset the ticks started %v, want %v", got, want)
			}
		})
	}
}

// resetReader reports the old window until its reset and a fresh one after.
type resetReader struct {
	f           *fixture
	held, fresh providerquota.Window
}

func (r resetReader) Windows(context.Context) ([]providerquota.Window, error) {
	if r.f.clock.Before(*r.held.ResetsAt) {
		return []providerquota.Window{r.held}, nil
	}
	return []providerquota.Window{r.fresh}, nil
}

// reserveHolds are the two step 4 holds, with the streams each one holds.
var reserveHolds = []struct {
	reason string
	window func(now time.Time) providerquota.Window
	held   []objective.ObjectiveID
}{
	{reasonQuotaReserved, burningWeek, []objective.ObjectiveID{"ux", "backlog", "discovery"}},
	{
		reasonQuotaWindowFull,
		func(now time.Time) providerquota.Window {
			return spanning(now, "five_hour", 0.95, 4*time.Hour, time.Hour)
		},
		[]objective.ObjectiveID{"delivery", "review", "ux", "backlog", "discovery"},
	},
}

// reserveHeld runs one pass of each stream into the given window and returns
// the fixture and the window's reset.
func reserveHeld(t *testing.T, window func(time.Time) providerquota.Window) (*fixture, time.Time) {
	t.Helper()
	cfg := reserveConfig()
	cfg.MaxConcurrent = 1
	f := reserveFixture(t, cfg, nil)
	held := window(f.clock)
	length := held.ResetsAt.Sub(*held.StartsAt)
	fresh := spanning(*held.ResetsAt, held.Name, 0.01, 0, length)
	f.svc.WithQuotaReader(resetReader{f: f, held: held, fresh: fresh})
	passAll(t, f)
	return f, *held.ResetsAt
}

// A pin on step 4: its holds already resume at the window's reset.
func TestStreamsHeldByTheReserveStartAgainAtTheReset(t *testing.T) {
	for _, tc := range reserveHolds {
		t.Run(tc.reason, func(t *testing.T) {
			f, reset := reserveHeld(t, tc.window)
			for _, id := range tc.held {
				wantDeferred(t, f, id, tc.reason, reset)
			}

			f.clock = reset.Add(-time.Second)
			for range 3 {
				for _, id := range tickAndSettle(t, f) {
					if slices.Contains(tc.held, id) {
						t.Errorf("%s started before the reset", id)
					}
				}
			}

			f.clock = reset
			var got []objective.ObjectiveID
			for range len(reserveStreams) {
				for _, id := range tickAndSettle(t, f) {
					if slices.Contains(tc.held, id) {
						got = append(got, id)
					}
				}
			}
			if !slices.Equal(got, tc.held) {
				t.Errorf("from the reset the held streams started as %v, want %v", got, tc.held)
			}
		})
	}
}

// ListDueReconcileStates cuts by next_due_at at MaxConcurrent*4, so with more
// held streams than that the priority order cannot be left to the cut.
func TestMoreHeldStreamsThanTheDueLimitStillStartByPriority(t *testing.T) {
	f := newFixture(t, Config{MaxConcurrent: 1, BreakerFailures: 10})
	f.use(t, map[string]string{"git": "aaa"})
	t0 := f.clock
	// The first is refused and runs out the quota; the rest come due during the
	// hold, the highest priority last.
	var streams []objective.ObjectiveID
	for i := range 6 {
		id := objective.ObjectiveID(fmt.Sprintf("stream-%d", i))
		due := t0.Add(time.Duration(30+i) * time.Minute)
		if i == 0 {
			due = t0.Add(-time.Minute)
		}
		seedDue(t, f, id, 10*(i+1), due, due)
		streams = append(streams, id)
	}
	quotaPass(f, 2*time.Hour)
	if ran := tickAndSettle(t, f); !slices.Equal(ran, streams[:1]) {
		t.Fatalf("the first tick ran %v, want %v", ran, streams[:1])
	}

	f.clock = t0.Add(time.Hour)
	for range 3 {
		if ran := tickAndSettle(t, f); len(ran) != 0 {
			t.Fatalf("during the hold the tick started %v, want nothing", ran)
		}
	}

	f.clock = t0.Add(2 * time.Hour)
	backPass(f)
	var got []objective.ObjectiveID
	for range 2 * len(streams) {
		got = append(got, tickAndSettle(t, f)...)
	}
	want := slices.Clone(streams)
	slices.Reverse(want)
	if !slices.Equal(got, want) {
		t.Errorf("from the reset the ticks started %v, want %v", got, want)
	}
}

func TestOneQuotaReturnedEventForEachHeldStream(t *testing.T) {
	f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10})
	f.use(t, map[string]string{"git": "aaa"})
	events := watch(t, f)
	t0 := quotaOutAtStart(t, f, 2*time.Hour)
	// Not due until long after the quota is back, so never held.
	idle := t0.Add(10 * time.Hour)
	seedDue(t, f, "idle", 5, idle, idle)

	wantNone := func(when string) {
		t.Helper()
		if got := events(event.TypeQuotaReturned); len(got) != 0 {
			t.Errorf("%s: published %+v, want no quota_returned while the quota is out", when, got)
		}
	}
	wantNone("after the refused pass")
	f.clock = t0.Add(time.Hour)
	tickAndSettle(t, f)
	wantNone("during the hold")

	probeAt := t0.Add(2 * time.Hour)
	f.clock = probeAt
	quotaPass(f, time.Hour)
	tickAndSettle(t, f)
	wantNone("after a probe refused again")

	back := probeAt.Add(time.Hour)
	f.clock = back
	backPass(f)
	var got []event.Event
	for range 3 {
		tickAndSettle(t, f)
		got = append(got, events(event.TypeQuotaReturned)...)
	}
	wantReturned(t, f, got, waitingForQuota, back, holdDelivery, holdUX, holdDiscovery)
}

func TestStreamsHeldByTheReserveGetOneQuotaReturnedEvent(t *testing.T) {
	for _, tc := range reserveHolds {
		t.Run(tc.reason, func(t *testing.T) {
			f, reset := reserveHeld(t, tc.window)
			events := watch(t, f)

			f.clock = reset.Add(-time.Second)
			tickAndSettle(t, f)
			if got := events(event.TypeQuotaReturned); len(got) != 0 {
				t.Errorf("before the reset published %+v, want none", got)
			}

			f.clock = reset
			var got []event.Event
			for range len(reserveStreams) + 1 {
				tickAndSettle(t, f)
				got = append(got, events(event.TypeQuotaReturned)...)
			}
			wantReturned(t, f, got, tc.reason, reset, tc.held...)
		})
	}
}

// A paused stream is not the hold's to reschedule or to start, whether it was
// paused before the quota ran out or during the hold.
func TestAPausedStreamIsLeftAloneWhileHeld(t *testing.T) {
	for _, when := range []string{"before the hold", "during the hold"} {
		t.Run(when, func(t *testing.T) {
			f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10})
			f.use(t, map[string]string{"git": "aaa"})
			ctx := context.Background()
			holdStreams(t, f)
			t0 := f.clock
			pause := func() reconcile.State {
				t.Helper()
				if err := f.svc.Pause(ctx, holdDelivery, "owner", "not now"); err != nil {
					t.Fatalf("pause: %v", err)
				}
				return f.state(t, holdDelivery)
			}
			var paused reconcile.State
			if when == "before the hold" {
				paused = pause()
			}
			quotaPass(f, 2*time.Hour)
			tickAndSettle(t, f)
			if when == "during the hold" {
				paused = pause()
			}

			f.clock = t0.Add(time.Hour)
			tickAndSettle(t, f)
			f.clock = t0.Add(2 * time.Hour)
			backPass(f)
			for range 3 {
				if ran := tickAndSettle(t, f); slices.Contains(ran, holdDelivery) {
					t.Errorf("the paused stream was started at the reset")
				}
			}

			st := f.state(t, holdDelivery)
			if !st.Paused || st.PausedReason != "not now" {
				t.Errorf("paused %v, reason %q; want the pause kept", st.Paused, st.PausedReason)
			}
			for name, pair := range map[string][2]*time.Time{
				"NextDueAt":       {st.NextDueAt, paused.NextDueAt},
				"NextReconcileAt": {st.NextReconcileAt, paused.NextReconcileAt},
			} {
				got, want := pair[0], pair[1]
				if got == nil || want == nil || !got.Equal(*want) {
					t.Errorf("%s = %v, want it left at %v", name, got, want)
				}
			}
		})
	}
}

// pausingStore lands one pause of a stream right after the supervisor has read
// its row, either in the due query or on its own.
type pausingStore struct {
	storage.StorageAdapter
	onList bool
	id     objective.ObjectiveID
	pause  func()
	fired  bool
}

func (s *pausingStore) ListDueReconcileStates(ctx context.Context, holder string, now time.Time, limit int) ([]reconcile.State, error) {
	due, err := s.StorageAdapter.ListDueReconcileStates(ctx, holder, now, limit)
	listed := slices.ContainsFunc(due, func(st reconcile.State) bool { return st.ObjectiveID == s.id })
	if s.onList && listed && !s.fired {
		s.fired = true
		s.pause()
	}
	return due, err
}

func (s *pausingStore) GetReconcileState(ctx context.Context, id objective.ObjectiveID) (reconcile.State, error) {
	st, err := s.StorageAdapter.GetReconcileState(ctx, id)
	if !s.onList && id == s.id && !s.fired {
		s.fired = true
		s.pause()
	}
	return st, err
}

func TestAPauseLandingOnAHeldStreamIsNotUndone(t *testing.T) {
	for _, tc := range []struct {
		name   string
		onList bool
	}{
		{"after the due query", true},
		{"after the row is read", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10})
			f.use(t, map[string]string{"git": "aaa"})
			t0 := quotaOutAtStart(t, f, 2*time.Hour)
			store := &pausingStore{StorageAdapter: f.store, onList: tc.onList, id: holdDelivery}
			store.pause = func() {
				if err := f.svc.Pause(context.Background(), holdDelivery, "owner", "not now"); err != nil {
					t.Errorf("pause: %v", err)
				}
			}
			f.svc.store = store

			f.clock = t0.Add(time.Hour)
			tickAndSettle(t, f)

			wantScheduled(t, f, holdDiscovery, t0.Add(2*time.Hour))
			// A hold that never reads the row by itself has no such window.
			if !store.fired {
				return
			}
			if st := f.state(t, holdDelivery); !st.Paused || st.PausedReason != "not now" {
				t.Errorf("paused %v, reason %q; want the pause that landed kept", st.Paused, st.PausedReason)
			}
		})
	}
}

// longHold runs ux into a 72 hour hold with a fourth stream beside the three,
// and ticks once inside it, so delivery, backlog and discovery are postponed to
// the reset.
func longHold(t *testing.T) (*fixture, time.Time) {
	t.Helper()
	f := newFixture(t, Config{MaxConcurrent: 1, BreakerFailures: 10})
	f.use(t, map[string]string{"git": "aaa"})
	holdStreams(t, f)
	t0 := f.clock
	soon := t0.Add(30 * time.Minute)
	seedDue(t, f, "backlog", 15, soon, soon)
	quotaPass(f, 72*time.Hour)
	tickAndSettle(t, f)
	f.clock = t0.Add(time.Hour)
	if ran := tickAndSettle(t, f); len(ran) != 0 {
		t.Fatalf("during the hold the tick started %v, want nothing", ran)
	}
	return f, t0
}

// triggerBack ends the hold early with a manual pass of id that succeeds.
func triggerBack(t *testing.T, f *fixture, at time.Time, id objective.ObjectiveID) {
	t.Helper()
	f.clock = at
	backPass(f)
	if err := f.svc.Trigger(context.Background(), id); err != nil {
		t.Errorf("trigger: %v", err)
	}
	if !waitFor(5*time.Second, f.idle) {
		t.Error("the triggered pass did not end")
	}
}

// wantScheduledDue checks a stream's next due and next reconcile times.
func wantScheduledDue(t *testing.T, f *fixture, id objective.ObjectiveID, due, reconcileAt time.Time) {
	t.Helper()
	st := f.state(t, id)
	if st.NextDueAt == nil || !st.NextDueAt.Equal(due) {
		t.Errorf("%s: NextDueAt = %v, want %v", id, st.NextDueAt, due)
	}
	if st.NextReconcileAt == nil || !st.NextReconcileAt.Equal(reconcileAt) {
		t.Errorf("%s: NextReconcileAt = %v, want %v", id, st.NextReconcileAt, reconcileAt)
	}
}

func TestPostponedStreamsStartWhenTheQuotaReturnsEarly(t *testing.T) {
	f, t0 := longHold(t)
	events := watch(t, f)
	back := t0.Add(2 * time.Hour)
	triggerBack(t, f, back, holdDiscovery)
	got := events(event.TypeQuotaReturned)

	// The pass that ended the hold keeps the schedule it computed itself.
	st := f.state(t, holdDiscovery)
	if st.NextDueAt == nil || !st.NextDueAt.After(back) {
		t.Errorf("triggered stream: NextDueAt = %v, want its own, after %v", st.NextDueAt, back)
	}
	if st.NextReconcileAt == nil || !st.NextReconcileAt.After(back) {
		t.Errorf("triggered stream: NextReconcileAt = %v, want its own, after %v", st.NextReconcileAt, back)
	}

	var ran []objective.ObjectiveID
	for range 4 {
		ran = append(ran, tickAndSettle(t, f)...)
		got = append(got, events(event.TypeQuotaReturned)...)
	}
	want := []objective.ObjectiveID{holdDelivery, "backlog"}
	if !slices.Equal(ran, want) {
		t.Errorf("after the early return the ticks started %v, want %v", ran, want)
	}
	wantReturned(t, f, got, waitingForQuota, t0.Add(72*time.Hour),
		holdDelivery, holdUX, "backlog", holdDiscovery)
}

func TestAnEarlyReturnLeavesALaterReconcileTime(t *testing.T) {
	f, t0 := longHold(t)
	later := t0.Add(100 * time.Hour)
	seedDue(t, f, "sensing", 5, t0.Add(90*time.Minute), later)
	f.clock = t0.Add(100 * time.Minute)
	tickAndSettle(t, f)
	wantScheduledDue(t, f, "sensing", t0.Add(72*time.Hour), later)

	back := t0.Add(2 * time.Hour)
	triggerBack(t, f, back, holdUX)

	wantScheduledDue(t, f, "sensing", back, later)
}

// A hold moves a reconcile time that is still ahead; an early return gives it
// back, so the stream is due to sense and does not run a full pass early.
func TestAnEarlyReturnKeepsAStreamsOwnReconcileTime(t *testing.T) {
	ctx := context.Background()
	f, t0 := longHold(t)
	own := t0.Add(24 * time.Hour)
	seedDue(t, f, "sensing", 5, t0.Add(90*time.Minute), own)
	obj, err := f.store.GetObjective(ctx, "sensing")
	if err != nil {
		t.Fatalf("get objective: %v", err)
	}
	obj.Cadence = &objective.Cadence{Every: "24h", Sense: "10m"}
	if err := f.store.SaveObjective(ctx, obj); err != nil {
		t.Fatalf("save objective: %v", err)
	}
	f.clock = t0.Add(100 * time.Minute)
	tickAndSettle(t, f)
	wantScheduled(t, f, "sensing", t0.Add(72*time.Hour))

	back := t0.Add(2 * time.Hour)
	triggerBack(t, f, back, holdUX)

	wantScheduledDue(t, f, "sensing", back, own)
	if ran := tickAndSettle(t, f); slices.Contains(ran, objective.ObjectiveID("sensing")) {
		t.Errorf("the tick after the early return started %v, want no loop for sensing", ran)
	}
}

func TestAnEarlyReturnLeavesAPausedStreamAlone(t *testing.T) {
	f, t0 := longHold(t)
	if err := f.svc.Pause(context.Background(), holdDelivery, "owner", "not now"); err != nil {
		t.Fatalf("pause: %v", err)
	}

	triggerBack(t, f, t0.Add(2*time.Hour), holdUX)

	wantScheduled(t, f, holdDelivery, t0.Add(72*time.Hour))
	if st := f.state(t, holdDelivery); !st.Paused {
		t.Errorf("the pause was lost")
	}
}

// returningStore ends the hold between the due query and the write that
// postpones a stream.
type returningStore struct {
	storage.StorageAdapter
	once     sync.Once
	giveBack func()
}

func (s *returningStore) PostponeReconcileState(ctx context.Context, id objective.ObjectiveID, holder string, now, until time.Time, reconcileAt *time.Time) (bool, error) {
	if until.After(now) {
		s.once.Do(s.giveBack)
	}
	return s.StorageAdapter.PostponeReconcileState(ctx, id, holder, now, until, reconcileAt)
}

func TestAHoldEndingWhileAStreamIsPostponedDoesNotStrandIt(t *testing.T) {
	f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10})
	f.use(t, map[string]string{"git": "aaa"})
	t0 := quotaOutAtStart(t, f, 72*time.Hour)
	f.svc.store = &returningStore{StorageAdapter: f.store, giveBack: func() {
		triggerBack(t, f, f.clock, holdUX)
	}}

	f.clock = t0.Add(time.Hour)
	tickAndSettle(t, f)

	for _, id := range []objective.ObjectiveID{holdDelivery, holdDiscovery} {
		wantScheduled(t, f, id, f.clock)
	}
}

func TestAPausedOrOrphanedStreamIsNoLongerHeld(t *testing.T) {
	ctx := context.Background()
	f, _ := longHold(t)
	if err := f.svc.Pause(ctx, holdDelivery, "owner", "not now"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	obj, err := f.store.GetObjective(ctx, holdDiscovery)
	if err != nil {
		t.Fatalf("get objective: %v", err)
	}
	obj.Mode = ""
	if err := f.store.SaveObjective(ctx, obj); err != nil {
		t.Fatalf("save objective: %v", err)
	}
	if err := f.svc.Adopt(ctx); err != nil {
		t.Fatalf("adopt: %v", err)
	}

	f.svc.mu.Lock()
	defer f.svc.mu.Unlock()
	for _, id := range []objective.ObjectiveID{holdDelivery, holdDiscovery} {
		if _, held := f.svc.quotaHeld[id]; held {
			t.Errorf("%s is still recorded as held", id)
		}
	}
}

// The return time is in the stored row, so a restarted server waits for it.
func TestARestartWhileHeldStartsNothingBeforeTheReset(t *testing.T) {
	f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10})
	f.use(t, map[string]string{"git": "aaa"})
	t0 := quotaOutAtStart(t, f, 2*time.Hour)
	f.clock = t0.Add(time.Hour)
	tickAndSettle(t, f)

	old := f.svc
	f.svc = NewService(old.store, old.loops, old.envReg, old.domReg, old.cpSvc, old.hub, old.quota, old.cfg)
	f.svc.now = old.now

	for _, at := range []time.Duration{time.Hour + time.Minute, 2*time.Hour - time.Second} {
		f.clock = t0.Add(at)
		if ran := tickAndSettle(t, f); len(ran) != 0 {
			t.Errorf("at +%v after a restart the tick started %v, want nothing", at, ran)
		}
	}

	f.clock = t0.Add(2 * time.Hour)
	backPass(f)
	var got []objective.ObjectiveID
	for range 3 {
		got = append(got, tickAndSettle(t, f)...)
	}
	want := sorted([]objective.ObjectiveID{holdDelivery, holdUX, holdDiscovery})
	if !slices.Equal(sorted(got), want) {
		t.Errorf("at the reset the restarted server started %v, want %v", got, want)
	}
}
