package reconcile

// What starts a stopped stream beside an environment that never sees, and
// beside other set-aside blockers (review of #403 at 4fbc71b1).

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

const researchEnvID = "software.env.research"

// besideBlind adds to the stream an environment that never returns a SHA.
func (s stoppedStream) besideBlind() {
	e := s.f.env(otherEnv)
	e.present, e.sha = true, ""
}

// besideResearch makes that environment the real research one, whose snapshot
// has no SHA by design. Every software stream observes it.
func (s stoppedStream) besideResearch(t *testing.T) {
	t.Helper()
	factories := software.New().EnvironmentFactories()
	i := slices.IndexFunc(factories, func(f environment.Factory) bool { return f.EnvID == researchEnvID })
	if i < 0 {
		t.Fatalf("the software pack has no %s", researchEnvID)
	}
	env, err := factories[i].Build(environment.BuildContext{})
	if err != nil {
		t.Fatalf("build %s: %v", researchEnvID, err)
	}
	s.besideBlind()
	e := s.f.env(otherEnv)
	e.onSnapshot = func() {
		snap, err := env.Snapshot(context.Background())
		if err != nil {
			t.Errorf("snapshot %s: %v", researchEnvID, err)
		}
		e.sha, e.state = snap.SHA, snap.State
	}
}

func TestAStoppedStreamStartsAgainBesideAnEnvironmentThatNeverSees(t *testing.T) {
	for name, stop := range map[string]func(*testing.T) stoppedStream{
		"attempts spent":  stoppedOnRef,
		"failing on main": stoppedOnMain,
	} {
		t.Run(name, func(t *testing.T) {
			s := stop(t)
			s.besideBlind()
			s.refGone()

			s.f.later(t)

			s.wantStartedAgain(t)
			wantTakenUpCause(t, s.f, s.obj, "ref_unlisted")
		})
	}
}

func TestAStoppedSoftwareStreamStartsAgainBesideTheResearchEnvironment(t *testing.T) {
	s := stoppedOnRef(t)
	s.observes(onePRForge{gone: true})
	s.besideResearch(t)

	s.f.later(t)

	s.wantStartedAgain(t)
	wantTakenUpCause(t, s.f, s.obj, "ref_unlisted")
}

// The environment that lists the refs is the one that has to see.
func TestAStoppedStreamStaysStoppedWhileItsWorkEnvironmentDoesNotSee(t *testing.T) {
	for name, lose := range map[string]func(*fakeEnv){
		"blind":   func(e *fakeEnv) { e.sha = "" },
		"missing": func(e *fakeEnv) { e.present = false },
	} {
		t.Run(name, func(t *testing.T) {
			s := stoppedOnRef(t)
			s.refGone()
			s.besideResearch(t)
			lose(s.f.env(workEnv))

			wantStillStopped(t, s.f, s.obj)
		})
	}
}

// With no blind environment beside it, an absent work environment leaves no
// trace in the fingerprint's blind list, and still nobody read the refs.
func TestAWorkEnvironmentThatIsNotBuiltStartsNoStoppedStream(t *testing.T) {
	s := stoppedOnRef(t)
	s.refGone()
	s.f.env(workEnv).present = false

	wantStillStopped(t, s.f, s.obj)
}

func TestAPersonsPauseIsNotLiftedBesideTheResearchEnvironment(t *testing.T) {
	s := stoppedOnRef(t)
	s.besideResearch(t)
	if err := s.f.svc.Pause(context.Background(), s.obj.ID, "alice", "looking"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	s.refGone()

	wantStillStopped(t, s.f, s.obj)
}

// twoAside is a stream stopped on one ref with another set aside, whose newest
// attempt is a day older than the stopped one's.
type twoAside struct {
	stoppedStream
	log   *requestLog
	other reconcile.Blocker
}

func stoppedWithAnotherSetAside(t *testing.T) twoAside {
	t.Helper()
	f, obj, log := workStream(t, workTemplate())
	f.neverMerges(itemBranch, nextBranch)
	f.hasWork(workEnv, true)
	for range 2*twoAttempts + 1 {
		f.again(t, obj.ID)
	}
	wantSetAside(t, f, obj, itemBranch)
	wantSetAside(t, f, obj, nextBranch)
	f.hasWork(workEnv, false)
	f.again(t, obj.ID)
	wantPaused(t, f, obj)

	st := f.state(t, obj.ID)
	i := stoppedAtIndex(st.Blockers)
	if i < 0 {
		t.Fatalf("no blocker is marked as stopped on: %+v", st.Blockers)
	}
	stopped := st.Blockers[i]
	otherRef := nextBranch
	if stopped.Subject == nextBranch {
		otherRef = itemBranch
	}
	j := slices.IndexFunc(st.Blockers, func(b reconcile.Blocker) bool {
		return b.Kind == reconcile.BlockerUnmergeable && b.Subject == otherRef
	})
	evidence := stopped.Tried[len(stopped.Tried)-1].At
	for k := range st.Blockers[j].Tried {
		st.Blockers[j].Tried[k].At = evidence.Add(-24 * time.Hour)
	}
	if err := f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save: %v", err)
	}
	s := stoppedStream{f, obj, reconcile.BlockerUnmergeable, stopped.Subject, evidence}
	return twoAside{s, log, blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, otherRef)}
}

// onlyOther is a filing that covers the other blocker and not the stopped one.
func (s twoAside) onlyOther() {
	s.f.resolve(otherEnvOf(s.f), s.other.Kind, s.evidence.Add(-time.Hour))
}

// wantOtherTakenUp asserts that the other blocker started the stream again and
// that the one it was stopped on is set aside as before, without the mark.
func (s twoAside) wantOtherTakenUp(t *testing.T, handovers []reconcile.Handover) {
	t.Helper()
	taken := s.stoppedStream
	taken.kind, taken.subject = s.other.Kind, s.other.Subject
	taken.wantStartedAgain(t)
	wantTakenUpCause(t, s.f, s.obj, "resolved")

	b := blockerOn(t, s.f.state(t, s.obj.ID), s.kind, s.subject)
	if b.SetAsideAt == nil || b.StoppedAt != nil || b.Attempts != twoAttempts || len(b.Tried) != twoAttempts {
		t.Errorf("blocker = %+v, want it set aside with %d attempts and no stopped mark", b, twoAttempts)
	}
	if got := handoversOf(t, s.f, s.obj); !reflect.DeepEqual(got, handovers) {
		t.Errorf("handovers = %+v, want them left as %+v", got, handovers)
	}
}

func TestAResolvedSetAsideRefStartsAStreamStoppedOnAnother(t *testing.T) {
	s := stoppedWithAnotherSetAside(t)
	handovers := handoversOf(t, s.f, s.obj)
	s.onlyOther()
	runs := s.f.loops.count()

	s.f.later(t)

	if got := s.f.loops.count(); got != runs {
		t.Errorf("the look started %d loops", got-runs)
	}
	s.wantOtherTakenUp(t, handovers)

	s.f.later(t)
	if got := s.f.loops.count(); got != runs+1 {
		t.Fatalf("%d loops ran after the start, want 1", got-runs)
	}
	if u := s.log.last(t).Unblock; u == nil || u.Subject != s.other.Subject {
		t.Errorf("brief = %+v, want one for %s", u, s.other.Subject)
	}
	wantRunning(t, s.f, s.obj)
}

func TestAResolvedViolationStartsAStreamStoppedOnARef(t *testing.T) {
	s := stoppedOnRef(t)
	at := s.evidence.Add(-24 * time.Hour)
	st := s.f.state(t, s.obj.ID)
	violation := reconcile.Blocker{
		Kind: reconcile.BlockerPushedRefsViolation, Subject: "main", Count: 1,
		FirstSeen: at, LastSeen: at, SetAsideAt: &at,
		Attempts: twoAttempts, Tried: []reconcile.Attempt{{At: at}, {At: at}},
	}
	st.Blockers = append(st.Blockers, violation)
	if err := s.f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save: %v", err)
	}
	handovers := handoversOf(t, s.f, s.obj)
	two := twoAside{stoppedStream: s, other: violation}
	two.onlyOther()

	s.f.later(t)

	two.wantOtherTakenUp(t, handovers)
}

func TestAStreamWithTwoSetAsideRefsStaysStoppedWhileNeitherIsResolved(t *testing.T) {
	for name, sense := range map[string]func(twoAside){
		"nothing resolved": func(twoAside) {},
		"resolved before either attempt": func(s twoAside) {
			s.f.resolve(otherEnvOf(s.f), s.kind, s.evidence.Add(-48*time.Hour))
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := stoppedWithAnotherSetAside(t)
			sense(s)

			wantStillStopped(t, s.f, s.obj)

			if b := blockerOn(t, s.f.state(t, s.obj.ID), s.kind, s.subject); b.StoppedAt == nil {
				t.Errorf("blocker = %+v, want its mark kept", b)
			}
			wantSetAside(t, s.f, s.obj, s.other.Subject)
		})
	}
}

func TestAPersonsPauseIsNotLiftedByAResolvedSetAsideRef(t *testing.T) {
	s := stoppedWithAnotherSetAside(t)
	if err := s.f.svc.Pause(context.Background(), s.obj.ID, "alice", "looking"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	s.onlyOther()

	wantStillStopped(t, s.f, s.obj)
}

// A criterion is shared by every item, so one the stream was stopped on is not
// set aside when another blocker starts it again.
func TestACriterionAStreamWasStoppedOnIsNotSetAside(t *testing.T) {
	s := stoppedOnCriterion(t)
	at := s.evidence.Add(-24 * time.Hour)
	st := s.f.state(t, s.obj.ID)
	violation := reconcile.Blocker{
		Kind: reconcile.BlockerPushedRefsViolation, Subject: "main", Count: 1,
		FirstSeen: at, LastSeen: at, SetAsideAt: &at,
		Attempts: twoAttempts, Tried: []reconcile.Attempt{{At: at}, {At: at}},
	}
	st.Blockers = append(st.Blockers, violation)
	if err := s.f.store.SaveReconcileState(context.Background(), st); err != nil {
		t.Fatalf("save: %v", err)
	}
	s.f.resolve(otherEnvOf(s.f), violation.Kind, s.evidence.Add(-time.Hour))

	s.f.later(t)

	after := s.f.state(t, s.obj.ID)
	if after.Paused {
		t.Fatalf("stream is still paused: %+v", after.Blockers)
	}
	b := blockerOn(t, after, s.kind, s.subject)
	if b.SetAsideAt != nil || b.StoppedAt != nil || len(b.Tried) == 0 {
		t.Errorf("blocker = %+v, want its attempts kept, no mark and not set aside", b)
	}
}
