package reconcile

// What the look at a stopped stream must also do (review of #403).

import (
	"context"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/domain"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// look runs one look at the stopped stream, two hours later.
func (s stoppedStream) look(t *testing.T, ctx context.Context) {
	t.Helper()
	s.f.clock = s.f.clock.Add(2 * time.Hour)
	obj, err := s.f.store.GetObjective(context.Background(), s.obj.ID)
	if err != nil {
		t.Fatalf("get objective: %v", err)
	}
	if err := s.f.svc.lookAt(ctx, obj); err != nil {
		t.Fatalf("look: %v", err)
	}
}

// shutdownAfterLift cancels as soon as the lifted pause is written.
type shutdownAfterLift struct {
	storage.StorageAdapter
	cancel context.CancelFunc
}

func (s shutdownAfterLift) UpdateStoppedReconcileState(ctx context.Context, read []reconcile.Blocker, next reconcile.State, holder string, now time.Time) (bool, error) {
	written, err := s.StorageAdapter.UpdateStoppedReconcileState(ctx, read, next, holder, now)
	s.cancel()
	return written, err
}

func TestAShutdownAfterTheLiftStillPutsTheStreamBack(t *testing.T) {
	s := stoppedOnCriterion(t)
	s.resolve()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.f.svc.store = shutdownAfterLift{s.f.store, cancel}

	s.look(t, ctx)

	s.wantStartedAgain(t)
}

// stoppedBesideAFiler is a stream stopped on its ref, beside a daily stream of
// the same twin that takes handovers.
func stoppedBesideAFiler(t *testing.T) (stoppedStream, objective.Objective) {
	t.Helper()
	return besideAFiler(t, stoppedOnRef(t))
}

// besideAFiler declares a daily stream that takes handovers beside s.
func besideAFiler(t *testing.T, s stoppedStream) (stoppedStream, objective.Objective) {
	t.Helper()
	reg := domain.NewRegistry()
	pack := &limitsPack{templates: []objective.Template{
		workTemplate(),
		{ID: filingTemplate, Domain: "test", TakesHandovers: true},
	}}
	if err := reg.Register(context.Background(), pack, domain.Config{}); err != nil {
		t.Fatalf("register pack: %v", err)
	}
	s.f.svc.domReg = reg
	return s, declareStream(t, s.f, "filer", "twin-1", filingTemplate, "24h")
}

// rest makes the filer due a day from now.
func rest(t *testing.T, f *fixture, filer objective.Objective) {
	t.Helper()
	at := f.clock.Add(24 * time.Hour)
	err := f.store.SaveReconcileState(context.Background(), reconcile.State{
		ObjectiveID: filer.ID, TwinID: filer.TwinID, Phase: reconcile.PhaseIdle,
		NextDueAt: &at, NextReconcileAt: &at,
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
}

func woken(t *testing.T, f *fixture, filer objective.Objective) bool {
	t.Helper()
	at := f.state(t, filer.ID).NextReconcileAt
	return at != nil && !at.After(f.clock)
}

// The ref leaving the list is a clear, as a pass reading it would record.
func TestAClearReadByALookIsEvidenceAndWakesTheFiler(t *testing.T) {
	s, filer := stoppedBesideAFiler(t)
	rest(t, s.f, filer)
	s.refGone()

	s.look(t, context.Background())

	s.wantStartedAgain(t)
	hs := handoversOf(t, s.f, s.obj)
	if len(hs) != 1 || len(hs[0].Cleared) != 1 || !hs[0].Cleared[0].Equal(s.f.clock) {
		t.Fatalf("handovers = %+v, want one with the clear at %s", hs, s.f.clock)
	}
	if !woken(t, s.f, filer) {
		t.Error("the stream that takes handovers was not woken")
	}
}

// One clear by a look and one by a pass inside the window are a recurrence.
func TestALookAndAPassClearingOneRefHandItOverAsRecurring(t *testing.T) {
	s, filer := stoppedBesideAFiler(t)
	// The kind's handover is about another ref, so this one counts from none.
	st := s.f.state(t, s.obj.ID)
	st.Handovers[0].Subject = secondRef
	if err := s.f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save: %v", err)
	}
	rest(t, s.f, filer)
	s.refGone()
	s.look(t, context.Background())
	if woken(t, s.f, filer) {
		t.Error("one clear handed nothing over, yet the filer was woken")
	}

	s.f.loops.status, s.f.loops.diagnosis = objective.StatusConverged, ""
	s.f.sensedWork(false, []string{brokenRef}, nil)
	next(t, s.f, s.obj)
	s.refGone()
	next(t, s.f, s.obj)

	hs := handoversOf(t, s.f, s.obj)
	if len(hs) != 1 || len(hs[0].Cleared) != 2 {
		t.Fatalf("handovers = %+v, want one with both clears", hs)
	}
}

// Main going green is what clears a failure of main: no evidence that the
// blocker came back, and nothing for the filer.
func TestAClearThatMainsRepairBringsIsNoEvidence(t *testing.T) {
	s, filer := besideAFiler(t, stoppedOnMain(t))
	rest(t, s.f, filer)
	s.refGone()

	s.look(t, context.Background())

	s.wantStartedAgain(t)
	if st := s.f.state(t, s.obj.ID); len(st.Clears) != 0 {
		t.Errorf("clears = %+v, want none", st.Clears)
	}
	if hs := handoversOf(t, s.f, s.obj); len(hs) != 1 || len(hs[0].Cleared) != 0 {
		t.Errorf("handovers = %+v, want the one with no clear", hs)
	}
	if woken(t, s.f, filer) {
		t.Error("the stream that takes handovers was woken")
	}
}

// A loop stop is a person's stop: the stream no longer starts by itself.
func TestALoopStopOnAStoppedStreamKeepsItPaused(t *testing.T) {
	s := stoppedOnCriterion(t)
	ctx := context.Background()
	if err := s.f.store.SaveLoopState(ctx, coreloop.State{
		LoopID: "loop-of-the-stopped", ObjectiveID: s.obj.ID, Status: objective.StatusActive,
	}); err != nil {
		t.Fatalf("save loop state: %v", err)
	}

	res, err := s.f.svc.StopLoop(ctx, "loop-of-the-stopped", "alice", "stop")
	if err != nil {
		t.Fatalf("stop loop: %v", err)
	}

	if !res.ObjectivePaused {
		t.Errorf("result = %+v, want the objective paused", res)
	}
	st := s.f.state(t, s.obj.ID)
	if st.PausedBy != "alice" || stoppedAtIndex(st.Blockers) >= 0 {
		t.Errorf("paused by %q, blockers %+v, want alice's pause and no mark", st.PausedBy, st.Blockers)
	}
	s.resolve()
	wantStillStopped(t, s.f, s.obj)
}
