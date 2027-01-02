package reconcile

// EB-031: the quota is back at the probe's first answer, not when the probe's
// pass ends.
//
// The stored fact these tests use for "the provider answered a call of this
// pass" is a model call record of the probe's objective, made since the pass
// started, with Failed false: what the agent factory writes for a server call
// and the loop writes for a coding agent run. A record alone is no proof, since
// a refused call is recorded too, with Failed true.

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/digest"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/feature/report"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// probeLoops is the fake loop service with one run held open: the next run of
// stream returns at once, as the loop service does, and its loop row stays
// running until the test ends it. Every other run is the fake loop's.
type probeLoops struct {
	*fakeLoop
	stream objective.ObjectiveID

	mu     sync.Mutex
	loopID string
	held   bool
}

func (p *probeLoops) Run(ctx context.Context, req coreloop.Request) (coreloop.Result, error) {
	p.mu.Lock()
	hold := req.Objective.ID == p.stream && !p.held
	p.held = p.held || hold
	p.mu.Unlock()
	if !hold {
		return p.fakeLoop.Run(ctx, req)
	}
	id := newOutcomeID()
	if err := p.store.SaveLoopState(ctx, coreloop.State{LoopID: id, ObjectiveID: req.Objective.ID}); err != nil {
		return coreloop.Result{}, err
	}
	p.fakeLoop.mu.Lock()
	p.runs++
	p.ran = append(p.ran, req.Objective.ID)
	p.fakeLoop.mu.Unlock()
	p.mu.Lock()
	p.loopID = id
	p.mu.Unlock()
	return coreloop.Result{LoopID: id, ObjectiveID: req.Objective.ID}, nil
}

func (p *probeLoops) id() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.loopID
}

// probeRun is a quota that ran out and has returned, with the probe running.
type probeRun struct {
	f      *fixture
	probe  *probeLoops
	t0     time.Time
	now    atomic.Pointer[time.Time]
	events func(string) []event.Event
}

func (r *probeRun) at(at time.Time) { r.now.Store(&at) }

// call records one model call of the probe's loop, as the server does. A
// refused call is recorded too, marked as failed.
func (r *probeRun) call(t *testing.T, refused bool) {
	t.Helper()
	err := r.f.store.RecordModelCall(context.Background(), coreagent.ModelCallRecord{
		Call: coreagent.Call{Kind: coreagent.CallPlan, ObjectiveID: string(r.probe.stream),
			LoopID: r.probe.id(), Iteration: 1},
		Provider: "claude_code",
		Failed:   refused,
		At:       *r.now.Load(),
	})
	if err != nil {
		t.Fatalf("record model call: %v", err)
	}
}

// end completes the probe's loop: back, or refused for quota until retryAfter
// from now when retryAfter is not zero.
func (r *probeRun) end(t *testing.T, retryAfter time.Duration) {
	t.Helper()
	st := coreloop.State{LoopID: r.probe.id(), ObjectiveID: r.probe.stream, Completed: true,
		Status: objective.StatusCompleted}
	if retryAfter > 0 {
		st.Status, st.Outcome, st.RetryAfter = objective.StatusFailed, coreloop.RunWaitingForQuota, retryAfter
	}
	if err := r.f.store.SaveLoopState(context.Background(), st); err != nil {
		t.Fatalf("end the probe's loop: %v", err)
	}
	if !waitFor(5*time.Second, r.f.idle) {
		t.Fatal("the probe's pass did not end")
	}
}

// running reports whether a pass of id is running on this replica.
func (r *probeRun) running(id objective.ObjectiveID) bool {
	r.f.svc.mu.Lock()
	defer r.f.svc.mu.Unlock()
	return r.f.svc.running[id]
}

// tickFor ticks repeatedly, so it does not matter whether the answer is read by
// the tick or by the probe's own watch, until cond holds or d has passed.
func (r *probeRun) tickFor(d time.Duration, cond func() bool) bool {
	return waitFor(d, func() bool {
		r.f.svc.Tick(context.Background())
		time.Sleep(5 * time.Millisecond)
		return cond()
	})
}

// othersDone reports whether only the probe's pass is still running.
func (r *probeRun) othersDone() bool {
	r.f.svc.mu.Lock()
	defer r.f.svc.mu.Unlock()
	return len(r.f.svc.running) == 1 && r.f.svc.running[r.probe.stream]
}

// startProbe starts delivery's probe at the return time, two hours after ux was
// refused, and holds it open with no answer yet.
func startProbe(t *testing.T, cfg Config) *probeRun {
	t.Helper()
	cfg.BreakerFailures = 10
	cfg.MaxLoopWait = 48 * time.Hour
	f := newFixture(t, cfg)
	f.use(t, map[string]string{"git": "aaa"})
	return probeFrom(t, f, quotaOutAtStart(t, f, 2*time.Hour))
}

func probeFrom(t *testing.T, f *fixture, t0 time.Time) *probeRun {
	t.Helper()
	r := &probeRun{f: f, t0: t0, probe: &probeLoops{fakeLoop: f.loops, stream: holdDelivery}}
	r.at(t0.Add(2 * time.Hour))
	f.svc.now = func() time.Time { return *r.now.Load() }
	f.svc.loops = r.probe
	r.events = watch(t, f)
	backPass(f)

	before := f.loops.count()
	f.svc.Tick(context.Background())
	if !waitFor(5*time.Second, func() bool { return r.probe.id() != "" }) {
		t.Fatal("no probe started at the time the quota returns")
	}
	t.Cleanup(func() {
		// Leave no pass running when a test failed before ending the probe.
		_ = f.store.SaveLoopState(context.Background(), coreloop.State{
			LoopID: r.probe.id(), ObjectiveID: r.probe.stream, Completed: true})
		waitFor(5*time.Second, f.idle)
	})
	if ran := f.ranSince(before); !slices.Equal(ran, []objective.ObjectiveID{holdDelivery}) {
		t.Fatalf("at the return time the tick started %v, want the one probe by %q", ran, holdDelivery)
	}
	return r
}

// (1) The probe gets one answer and its loop goes on for an hour. The second
// stream starts right after the answer, while the probe still runs.
func TestTheHeldStreamsStartAtTheProbesFirstAnswer(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 3})
	before := r.f.loops.count()

	r.call(t, false)
	started := r.tickFor(2*time.Second, func() bool {
		return slices.Contains(r.f.ranSince(before), holdUX)
	})
	if !started {
		t.Errorf("after the probe's first answer the ticks started %v, want %q without waiting for the probe's pass to end",
			r.f.ranSince(before), holdUX)
	}
	if !r.running(holdDelivery) {
		t.Fatal("the probe's pass ended; it has to go on for this test to show anything")
	}

	r.at(r.t0.Add(3 * time.Hour))
	r.end(t, 0)
}

// (2) The released streams start in priority order, within MaxConcurrent,
// beside the probe that still holds its slot.
func TestStreamsReleasedAtTheFirstAnswerStartByPriorityWithinTheSlots(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 2})
	gate := make(chan struct{})
	r.f.loops.mu.Lock()
	r.f.loops.gate = gate
	r.f.loops.mu.Unlock()
	var open sync.Once
	release := func() { open.Do(func() { close(gate) }) }
	t.Cleanup(release)
	before := r.f.loops.count()

	// One slot is free: it goes to ux, and discovery waits for it.
	r.call(t, false)
	r.tickFor(2*time.Second, func() bool { return r.f.loops.count() > before })
	r.tickFor(100*time.Millisecond, func() bool { return false })
	if ran := r.f.ranSince(before); !slices.Equal(ran, []objective.ObjectiveID{holdUX}) {
		t.Fatalf("with one slot free after the probe's first answer, the ticks started %v, want only %q", ran, holdUX)
	}
	// Discovery waits for a slot now, not for the quota.
	if st := r.f.state(t, holdDiscovery); slices.ContainsFunc(st.Blockers, isQuotaBlocker) {
		t.Errorf("released stream still reads as waiting for quota: %+v", st.Blockers)
	}

	r.f.loops.mu.Lock()
	r.f.loops.gate = nil
	r.f.loops.mu.Unlock()
	release()
	r.tickFor(2*time.Second, func() bool { return slices.Contains(r.f.ranSince(before), holdDiscovery) })
	want := []objective.ObjectiveID{holdUX, holdDiscovery}
	if ran := r.f.ranSince(before); len(ran) < 2 || !slices.Equal(ran[:2], want) {
		t.Errorf("once the slot was free the ticks had started %v, want %v first: by priority, with the probe still running", ran, want)
	}
	if !r.running(holdDelivery) {
		t.Error("the probe's pass ended; want it still running")
	}
	r.end(t, 0)
}

// (2) The first answer lifts only the hold for the quota being out: a window
// share and the reserve still hold what they held before.
func TestTheFirstAnswerLeavesTheReserveAndTheWindowShare(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reason string
		window func(now time.Time) reserveReader
		// ux runs again when its priority is not below the reserve.
		runs []objective.ObjectiveID
		held []objective.ObjectiveID
	}{
		{
			name:   "reserve",
			reason: reasonQuotaReserved,
			window: func(now time.Time) reserveReader {
				return reserveReader{windows: []providerquota.Window{burningWeek(now)}}
			},
			runs: []objective.ObjectiveID{holdUX},
			held: []objective.ObjectiveID{holdDiscovery},
		},
		{
			name:   "window share",
			reason: reasonQuotaWindowFull,
			window: func(now time.Time) reserveReader {
				return reserveReader{windows: []providerquota.Window{
					spanning(now, "five_hour", 0.95, time.Hour, 4*time.Hour)}}
			},
			held: []objective.ObjectiveID{holdUX, holdDiscovery},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := reserveConfig()
			cfg.MaxConcurrent, cfg.BreakerFailures, cfg.MaxLoopWait = 3, 10, 48*time.Hour
			cfg.QuotaReservePriority = 15
			f := newFixture(t, cfg)
			f.use(t, map[string]string{"git": "aaa"})
			t0 := quotaOutAtStart(t, f, 2*time.Hour)
			// The probe is read while the quota is unknown, then the windows
			// are reported.
			r := probeFrom(t, f, t0)
			reader := tc.window(t0.Add(2 * time.Hour))
			f.svc.WithQuotaReader(reader)
			before := f.loops.count()

			r.call(t, false)
			r.tickFor(500*time.Millisecond, func() bool { return false })
			if !waitFor(5*time.Second, r.othersDone) {
				t.Fatal("the released passes did not end")
			}
			if ran := f.ranSince(before); !slices.Equal(ran, tc.runs) {
				t.Errorf("after the first answer the ticks started %v, want %v", ran, tc.runs)
			}
			for _, id := range tc.held {
				wantDeferred(t, f, id, tc.reason, *reader.windows[0].ResetsAt)
			}
			r.end(t, 0)
		})
	}
}

// (3) A probe that is refused starts nobody else and keeps the hold until the
// new time.
func TestARefusedProbeKeepsTheHold(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 3})
	before := r.f.loops.count()

	r.call(t, true)
	r.tickFor(200*time.Millisecond, func() bool { return false })
	if ran := r.f.ranSince(before); len(ran) != 0 {
		t.Errorf("after a refused call the ticks started %v, want nothing", ran)
	}
	r.end(t, 3*time.Hour)

	r.at(r.t0.Add(5*time.Hour - time.Minute))
	r.tickFor(100*time.Millisecond, func() bool { return false })
	if ran := r.f.ranSince(before); len(ran) != 0 {
		t.Errorf("before the new return time the ticks started %v, want nothing", ran)
	}
	if got := r.events(event.TypeQuotaReturned); len(got) != 0 {
		t.Errorf("published %+v, want no quota_returned after a refused probe", got)
	}
}

// (4) A probe with no answer yet starts nobody else, and stays the one probe.
func TestAProbeWithNoAnswerYetStartsNobodyElse(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 3})
	before := r.f.loops.count()

	r.at(r.t0.Add(3 * time.Hour))
	r.tickFor(200*time.Millisecond, func() bool { return false })
	if ran := r.f.ranSince(before); len(ran) != 0 {
		t.Errorf("while the probe had no answer the ticks started %v, want nothing", ran)
	}
	if got := r.events(event.TypeQuotaReturned); len(got) != 0 {
		t.Errorf("published %+v, want no quota_returned before an answer", got)
	}
	r.end(t, 0)
}

// (5) A probe that answers once and is refused later in the same pass puts the
// hold back, and what already started is left to run.
func TestAProbeRefusedAfterItsFirstAnswerPutsTheHoldBack(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 3})
	gate := make(chan struct{})
	r.f.loops.mu.Lock()
	r.f.loops.gate = gate
	r.f.loops.mu.Unlock()
	var open sync.Once
	release := func() { open.Do(func() { close(gate) }) }
	t.Cleanup(release)
	before := r.f.loops.count()

	r.call(t, false)
	if !r.tickFor(2*time.Second, func() bool { return r.f.loops.count() >= before+2 }) {
		t.Fatalf("after the probe's first answer the ticks started %v, want %q and %q", r.f.ranSince(before), holdUX, holdDiscovery)
	}

	// The probe is refused while both are still running.
	r.call(t, true)
	st := coreloop.State{LoopID: r.probe.id(), ObjectiveID: holdDelivery, Completed: true,
		Status: objective.StatusFailed, Outcome: coreloop.RunWaitingForQuota, RetryAfter: 3 * time.Hour}
	if err := r.f.store.SaveLoopState(context.Background(), st); err != nil {
		t.Fatalf("end the probe's loop: %v", err)
	}
	if !waitFor(5*time.Second, func() bool { return !r.running(holdDelivery) }) {
		t.Fatal("the probe's pass did not end")
	}
	for _, id := range []objective.ObjectiveID{holdUX, holdDiscovery} {
		if !r.running(id) {
			t.Errorf("%s was stopped by the probe's refusal, want it left running", id)
		}
	}

	// A stream that comes due inside the new hold does not start. Checked while
	// the released passes still run, so none of them has said anything since.
	seedDue(t, r.f, "late", 40, r.t0.Add(3*time.Hour), r.t0.Add(3*time.Hour))
	started := r.f.loops.count()
	r.at(r.t0.Add(4 * time.Hour))
	r.tickFor(200*time.Millisecond, func() bool { return false })
	if ran := r.f.ranSince(started); len(ran) != 0 {
		t.Errorf("after the refusal put the quota out again the ticks started %v, want nothing", ran)
	}

	// The released passes were running before this refusal, so their ending
	// well says nothing about the quota now.
	r.events(event.TypeQuotaReturned)
	release()
	if !waitFor(5*time.Second, r.f.idle) {
		t.Fatal("the released passes did not end")
	}
	r.tickFor(200*time.Millisecond, func() bool { return false })
	if ran := r.f.ranSince(started); len(ran) != 0 {
		t.Errorf("after the released passes ended the ticks started %v, want nothing", ran)
	}
	if got := r.events(event.TypeQuotaReturned); len(got) != 0 {
		t.Errorf("published %+v, want no quota_returned from a pass older than the refusal", got)
	}
}

// (6) quota_returned is published once for each held stream, at the first
// answer, and not again when the probe's pass ends.
func TestQuotaReturnedIsPublishedOnceAtTheFirstAnswer(t *testing.T) {
	r := startProbe(t, Config{MaxConcurrent: 3})

	r.call(t, false)
	var got []event.Event
	r.tickFor(2*time.Second, func() bool {
		got = append(got, r.events(event.TypeQuotaReturned)...)
		return len(got) >= 2
	})
	if !waitFor(5*time.Second, r.othersDone) {
		t.Fatal("the released passes did not end")
	}
	got = append(got, r.events(event.TypeQuotaReturned)...)
	// ux is the stream that was refused, discovery the one held without a pass.
	wantReturned(t, r.f, got, waitingForQuota, r.t0.Add(2*time.Hour), holdUX, holdDiscovery)

	r.call(t, false)
	r.end(t, 0)
	r.tickFor(100*time.Millisecond, func() bool { return false })
	if again := r.events(event.TypeQuotaReturned); len(again) != 0 {
		t.Errorf("when the probe's pass ended, published again: %+v", again)
	}
}

// (7) A stream that waits for the probe reads as waiting for quota, in the
// state reconcile-status returns and in the oversight view, and not as
// reconciling.
//
// The stale "reconciling" is reproduced the way a server shutdown leaves it:
// the pass stores the phase, its context ends mid-loop, the save that would
// move it on fails with the context, and the lease is released anyway.
func TestAStreamWaitingForTheProbeIsShownAsWaitingForQuota(t *testing.T) {
	f := newFixture(t, Config{MaxConcurrent: 3, BreakerFailures: 10, MaxLoopWait: 48 * time.Hour})
	f.use(t, map[string]string{"git": "aaa"})
	holdStreams(t, f)
	t0 := f.clock

	// ux's pass is cut by a shutdown.
	ctx, shutdown := context.WithCancel(context.Background())
	defer shutdown()
	gate := make(chan struct{})
	f.loops.gate = gate
	f.svc.Tick(ctx)
	if !waitFor(5*time.Second, func() bool { return f.loops.count() == 1 }) {
		t.Fatal("ux's pass did not start")
	}
	shutdown()
	if !waitFor(5*time.Second, f.idle) {
		t.Fatal("the cut pass did not end")
	}
	f.loops.gate = nil
	if st := f.state(t, holdUX); st.Phase != reconcile.PhaseReconciling || st.LeaseUntil != nil {
		t.Fatalf("after a cut pass: phase %q, lease %v; want the stale reconciling phase with no lease", st.Phase, st.LeaseUntil)
	}

	// Delivery comes due and is refused for quota, which holds ux.
	f.clock = t0.Add(30 * time.Minute)
	quotaPass(f, 2*time.Hour)
	st := f.state(t, holdDiscovery)
	off := t0.Add(24 * time.Hour)
	st.NextDueAt, st.NextReconcileAt = &off, &off
	if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("put discovery off: %v", err)
	}
	ux := f.state(t, holdUX)
	ux.NextDueAt, ux.NextReconcileAt = &off, &off
	if err := f.store.SaveReconcileState(context.Background(), ux); err != nil {
		t.Fatalf("put ux off: %v", err)
	}
	if ran := tickAndSettle(t, f); !slices.Equal(ran, []objective.ObjectiveID{holdDelivery}) {
		t.Fatalf("the tick started %v, want only %q", ran, holdDelivery)
	}
	due := t0.Add(31 * time.Minute)
	ux = f.state(t, holdUX)
	ux.NextDueAt, ux.NextReconcileAt = &due, &due
	if err := f.store.SaveReconcileState(context.Background(), ux); err != nil {
		t.Fatalf("make ux due: %v", err)
	}
	f.clock = t0.Add(time.Hour)
	if ran := tickAndSettle(t, f); len(ran) != 0 {
		t.Fatalf("while the quota is out the tick started %v, want nothing", ran)
	}
	// The probe is running at the return time, and ux waits for it.
	back := t0.Add(150 * time.Minute)
	r := &probeRun{f: f, probe: &probeLoops{fakeLoop: f.loops, stream: holdDelivery}}
	r.at(back)
	f.svc.now = func() time.Time { return *r.now.Load() }
	f.svc.loops = r.probe
	backPass(f)
	f.svc.Tick(context.Background())
	if !waitFor(5*time.Second, func() bool { return r.probe.id() != "" }) {
		t.Fatal("delivery did not probe at the return time")
	}
	t.Cleanup(func() {
		_ = f.store.SaveLoopState(context.Background(), coreloop.State{
			LoopID: r.probe.id(), ObjectiveID: holdDelivery, Completed: true})
		waitFor(5*time.Second, f.idle)
	})
	f.svc.Tick(context.Background())

	shown, err := f.svc.State(context.Background(), holdUX)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if shown.Phase == reconcile.PhaseReconciling {
		t.Errorf("a stream waiting for the probe has phase %q with lease %v, want it not shown as reconciling", shown.Phase, shown.LeaseUntil)
	}
	if !slices.ContainsFunc(shown.Blockers, func(b reconcile.Blocker) bool { return b.Kind == reconcile.BlockerDeferredQuota }) {
		t.Errorf("reconcile-status blockers of the waiting stream = %+v, want a %q one", shown.Blockers, reconcile.BlockerDeferredQuota)
	}

	rep := report.NewService(f.store, nil, nil, karakuriquota.Deps{}, report.Config{})
	d, err := rep.Assemble(context.Background(), shown.TwinID, t0.Add(-time.Hour), back.Add(time.Minute))
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	waiting := false
	for _, o := range d.Objectives {
		if o.ID != holdUX {
			continue
		}
		for _, b := range o.Blocks {
			waiting = waiting || b.Kind == digest.BlockQuota
		}
	}
	if !waiting {
		t.Errorf("the oversight view shows no %q block for the waiting stream: %+v", digest.BlockQuota, d.Objectives)
	}
}
