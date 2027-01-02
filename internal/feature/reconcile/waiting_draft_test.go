package reconcile

// EB-027: a delivery stream's draft that waits for a person is a blocker
// "waiting_draft". The work environment lists the branches in "waiting_drafts",
// what each waits for in "waiting_draft_reasons", and those it could not read
// in "waiting_drafts_unknown". The blocker is only reported: handed over at the
// first sight with no attempt, never briefed, never set aside, and it never
// stops or pauses the stream.

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

const (
	waitingRef   = "karakuri/phase-99-draft"
	waitingRef2  = "karakuri/phase-99-draft-2"
	waitsFor     = "unticked: run the command by hand"
	waitsFor2    = "mark_ready was refused"
	waitsForNext = "unticked: confirm the migration"
)

// alsoWaiting adds the waiting drafts, by branch with what each waits for, and
// the unknown ones to what the work environment says. Call it after sensedWork,
// which replaces the state.
func (f *fixture) alsoWaiting(drafts map[string]string, unknown ...string) {
	for _, e := range f.envs {
		if e.id != workEnv {
			continue
		}
		e.state["waiting_drafts"] = slices.Sorted(maps.Keys(drafts))
		e.state["waiting_draft_reasons"] = maps.Clone(drafts)
		e.state["waiting_drafts_unknown"] = slices.Clone(unknown)
	}
}

// senseWaiting is a work environment with no work and only these drafts.
func (f *fixture) senseWaiting(drafts map[string]string, unknown ...string) {
	f.sensedWork(false, nil, map[string][]string{})
	f.alsoWaiting(drafts, unknown...)
}

func oneWaiting() map[string]string { return map[string]string{waitingRef: waitsFor} }

func wantWaiting(t *testing.T, f *fixture, obj objective.Objective, want ...string) {
	t.Helper()
	var got []string
	for _, b := range f.state(t, obj.ID).Blockers {
		if b.Kind == reconcile.BlockerWaitingDraft {
			got = append(got, b.Subject)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("waiting_draft blockers = %v, want %v", got, want)
	}
}

// waitingHandover is the one handover of the kind, with no attempt.
func waitingHandover(t *testing.T, f *fixture, obj objective.Objective) reconcile.Handover {
	t.Helper()
	var found []reconcile.Handover
	for _, h := range handoversOf(t, f, obj) {
		if h.Kind == reconcile.BlockerWaitingDraft {
			found = append(found, h)
		}
	}
	if len(found) != 1 {
		t.Fatalf("waiting_draft handovers = %+v, want one", found)
	}
	h := found[0]
	if len(h.Attempts) != 0 || h.Reason == reconcile.HandoverAttemptsSpent || h.Reason == reconcile.HandoverRecurring {
		t.Fatalf("handover = %+v, want no attempt, neither spent nor recurring", h)
	}
	return h
}

func wantSays(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("%q does not say %q", text, part)
		}
	}
}

func TestAWaitingDraftIsABlockerHandedOverAtFirstSight(t *testing.T) {
	f, obj, log := reportStream(t)
	f.senseWaiting(oneWaiting())

	f.again(t, obj.ID)

	wantWaiting(t, f, obj, waitingRef)
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerWaitingDraft, waitingRef)
	if b.WaitsFor != waitsFor || b.Diagnosis() != waitsFor {
		t.Errorf("blocker waits for %q, diagnosis %q, want %q", b.WaitsFor, b.Diagnosis(), waitsFor)
	}
	h := waitingHandover(t, f, obj)
	if h.Subject != waitingRef || h.At.IsZero() {
		t.Errorf("handover = %+v, want it about %s with a time", h, waitingRef)
	}
	wantSays(t, h.Diagnosis, waitsFor)
	if u := log.last(t).Unblock; u != nil {
		t.Errorf("briefed: %+v", u)
	}

	// The blocker and its text survive a save and a read.
	saveState(t, f, f.state(t, obj.ID))
	got := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerWaitingDraft, waitingRef)
	if got.WaitsFor != waitsFor || got.Diagnosis() != waitsFor {
		t.Errorf("blocker read back = %+v, want it to wait for %q", got, waitsFor)
	}
	if again := waitingHandover(t, f, obj); !reflect.DeepEqual(again, h) {
		t.Errorf("handover read back = %+v, want %+v", again, h)
	}
}

func TestEachWaitingBranchIsHandedOverOnce(t *testing.T) {
	f, obj, _ := reportStream(t)
	f.senseWaiting(oneWaiting())
	f.again(t, obj.ID)
	first := waitingHandover(t, f, obj)

	next(t, f, obj)
	next(t, f, obj)
	if h := waitingHandover(t, f, obj); !reflect.DeepEqual(h, first) {
		t.Errorf("handover after later passes = %+v, want it left as %+v", h, first)
	}

	f.senseWaiting(map[string]string{waitingRef: waitsFor, waitingRef2: waitsFor2})
	next(t, f, obj)
	wantWaiting(t, f, obj, waitingRef, waitingRef2)
	second := waitingHandover(t, f, obj)
	if !second.At.After(first.At) {
		t.Errorf("handover time = %s, want it moved from %s", second.At, first.At)
	}
	wantSays(t, second.Diagnosis, waitingRef, waitsFor, waitingRef2, waitsFor2)

	next(t, f, obj)
	if h := waitingHandover(t, f, obj); !reflect.DeepEqual(h, second) {
		t.Errorf("handover after a later pass = %+v, want it left as %+v", h, second)
	}
}

func TestAWaitingDraftMakesTheFilingStreamDueAtOnceAndOnlyOnce(t *testing.T) {
	f, obj, files := reportWake(t)
	f.senseWaiting(oneWaiting())
	f.again(t, obj.ID)
	wantWoken(t, f, files.ID)

	f.again(t, obj.ID)
	wantWoken(t, f)

	f.senseWaiting(map[string]string{waitingRef: waitsFor, waitingRef2: waitsFor2})
	f.again(t, obj.ID)
	wantWoken(t, f, files.ID)
}

func TestAWaitingDraftNeverStopsPausesOrSetsAside(t *testing.T) {
	f, obj, log := reportStream(t)
	// Nothing else is Planned.
	f.senseWaiting(oneWaiting())

	for range 2 * (twoAttempts + noProgressPasses) {
		runs := f.loops.count()
		next(t, f, obj)
		if f.loops.count() != runs+1 {
			t.Fatal("no loop ran")
		}
		req := log.last(t)
		if req.Unblock != nil || req.SetAside != nil {
			t.Fatalf("briefed %+v, set aside %+v, want neither", req.Unblock, req.SetAside)
		}
	}

	wantRunning(t, f, obj)
	st := f.state(t, obj.ID)
	b := blockerOn(t, st, reconcile.BlockerWaitingDraft, waitingRef)
	if b.Attempts != 0 || len(b.Tried) != 0 || b.SetAsideAt != nil || b.StoppedAt != nil {
		t.Errorf("blocker = %+v, want no attempt, not set aside, no stop", b)
	}
	if st.Paused || st.ConsecutiveFailures != 0 {
		t.Errorf("paused = %v, consecutive failures = %d, want neither", st.Paused, st.ConsecutiveFailures)
	}
}

// The clear is the expected end: it is no evidence that the blocker came back,
// and the branch is handed over again when it waits again.
func TestAWaitingDraftNoLongerListedClearsAndIsNoRecurrence(t *testing.T) {
	f, obj, _ := reportStream(t)
	var last reconcile.Handover
	for i, reason := range []string{waitsFor, waitsFor2, waitsForNext} {
		f.senseWaiting(map[string]string{waitingRef: reason})
		next(t, f, obj)
		wantWaiting(t, f, obj, waitingRef)
		h := waitingHandover(t, f, obj)
		if i > 0 && !h.At.After(last.At) {
			t.Errorf("wait %d: handover time = %s, want it after %s", i+1, h.At, last.At)
		}
		wantSays(t, h.Diagnosis, reason)
		last = h

		f.senseWaiting(nil)
		next(t, f, obj)
		wantWaiting(t, f, obj)
		if h := waitingHandover(t, f, obj); !reflect.DeepEqual(h, last) || len(h.Cleared) != 0 {
			t.Errorf("handover after the clear = %+v, want it left as %+v", h, last)
		}
		if st := f.state(t, obj.ID); len(st.Clears) != 0 {
			t.Errorf("clears = %+v, want none", st.Clears)
		}
	}
}

func TestAnEscalatedPassClearsAWaitingDraftNoLongerListed(t *testing.T) {
	f, obj, _ := reportStream(t)
	f.senseWaiting(oneWaiting())
	f.again(t, obj.ID)
	wantWaiting(t, f, obj, waitingRef)

	f.loops.paused = true
	f.senseWaiting(nil)
	next(t, f, obj)

	wantWaiting(t, f, obj)
}

// Blind is not quiet (AGENTS.md rule 10).
func TestWhatIsNotKnownNeitherRaisesNorClearsAWaitingDraft(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sense func(f *fixture)
	}{
		{"the branch cannot be read", func(f *fixture) { f.senseWaiting(nil, waitingRef, waitingRef2) }},
		{"the work environment is blind", func(f *fixture) {
			f.senseWaiting(nil)
			for _, e := range f.envs {
				if e.id == workEnv {
					e.sha = ""
				}
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, _ := reportStream(t)
			f.senseWaiting(oneWaiting())
			f.again(t, obj.ID)
			wantWaiting(t, f, obj, waitingRef)
			before := waitingHandover(t, f, obj)

			tc.sense(f)
			next(t, f, obj)

			wantWaiting(t, f, obj, waitingRef)
			if h := waitingHandover(t, f, obj); !reflect.DeepEqual(h, before) {
				t.Errorf("handover = %+v, want it left as %+v", h, before)
			}
		})
	}
}

func TestAPassThatSensedNothingClearsNoWaitingDraft(t *testing.T) {
	f, obj, _ := reportStream(t)
	st := reconcile.State{ObjectiveID: obj.ID, Blockers: []reconcile.Blocker{
		{Kind: reconcile.BlockerWaitingDraft, Subject: waitingRef, Count: 1, WaitsFor: waitsFor},
	}}
	for _, outcome := range []reconcile.Outcome{
		{ObjectiveID: obj.ID, LoopID: "loop-1", Escalated: true},
		{ObjectiveID: obj.ID, LoopID: "loop-2"},
	} {
		f.svc.noteBlockers(&st, outcome, coreloop.State{}, nil)
		blockerOn(t, st, reconcile.BlockerWaitingDraft, waitingRef)
	}
}

// An objective answers only for the branches it claims.
func TestAWaitingDraftOfAnotherObjectivesBranchRaisesNothing(t *testing.T) {
	f, wide, narrow := claimingStreams(t)
	f.use(t, map[string]string{"git": "aaa", workEnv: "t1"})
	f.senseWaiting(map[string]string{claimedBranch: waitsFor, unclaimedBranch: waitsFor2})

	f.pass(t, wide.ID, reconcile.TriggerManual)
	wantWaiting(t, f, wide, unclaimedBranch)
	f.pass(t, narrow.ID, reconcile.TriggerManual)
	wantWaiting(t, f, narrow, claimedBranch)
}

// The unmergeable_pr blocker beside it is briefed, attempted and set aside as
// ever, though the waiting draft is the older and more often counted one.
func TestAnUnmergeableRefBesideAWaitingDraftIsRepairedAsEver(t *testing.T) {
	f, obj, log := reportStream(t)
	f.senseWaiting(oneWaiting())
	f.again(t, obj.ID)
	next(t, f, obj)

	f.sensedWork(true, []string{brokenRef}, map[string][]string{})
	f.alsoWaiting(oneWaiting())
	next(t, f, obj) // raises it: not an attempt
	for i := 1; i <= twoAttempts; i++ {
		next(t, f, obj)
		u := log.last(t).Unblock
		if u == nil || u.Kind != string(reconcile.BlockerUnmergeable) || u.Subject != brokenRef {
			t.Fatalf("attempt %d was briefed %+v, want unmergeable_pr on %s", i, u, brokenRef)
		}
		if b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, brokenRef); b.Attempts != i {
			t.Fatalf("attempts = %d after %d passes", b.Attempts, i)
		}
	}

	st := f.state(t, obj.ID)
	if b := blockerOn(t, st, reconcile.BlockerUnmergeable, brokenRef); b.SetAsideAt == nil {
		t.Errorf("unmergeable blocker = %+v, want it set aside", b)
	}
	if b := blockerOn(t, st, reconcile.BlockerWaitingDraft, waitingRef); b.Attempts != 0 || b.SetAsideAt != nil {
		t.Errorf("waiting blocker = %+v, want no attempt, not set aside", b)
	}
	waitingHandover(t, f, obj)
	wantRunning(t, f, obj)
}

// A snapshot without the keys changes nothing.
func TestASnapshotThatNamesNoWaitingDraftsRaisesNone(t *testing.T) {
	f, obj, log := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, map[string][]string{})
	f.again(t, obj.ID)
	next(t, f, obj)

	wantWaiting(t, f, obj)
	if u := log.last(t).Unblock; u == nil || u.Subject != brokenRef {
		t.Errorf("briefed %+v, want the unmergeable ref", u)
	}
	for _, h := range handoversOf(t, f, obj) {
		t.Errorf("handover = %+v, want none", h)
	}
}
