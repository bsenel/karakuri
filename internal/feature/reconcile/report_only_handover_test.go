package reconcile

// What the backlog is told about a check of main (Phase 40 step 14d): the clear
// that follows main's repair is no recurrence, and one handover per kind never
// reports one ref's clears or attempts against another. A spent handover
// outranks a recurring one, which outranks one of main's checks.

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
)

// clearOnce lists ref as unmergeable for one pass and drops it on the next,
// and returns when it read cleared.
func clearOnce(t *testing.T, f *fixture, obj objective.Objective, ref string) time.Time {
	t.Helper()
	f.sensedWork(true, []string{ref}, map[string][]string{})
	next(t, f, obj)
	f.sensedWork(true, nil, map[string][]string{})
	next(t, f, obj)
	return f.clock
}

func theHandover(t *testing.T, f *fixture, obj objective.Objective) reconcile.Handover {
	t.Helper()
	hs := handoversOf(t, f, obj)
	if len(hs) != 1 {
		t.Fatalf("handovers = %+v, want one for the kind", hs)
	}
	return hs[0]
}

func TestTheClearThatFollowsMainsRepairIsNoRecurrence(t *testing.T) {
	for _, tc := range []struct {
		name string
		// stillRed is a pass between main's repair and the ref turning green,
		// as when the ref's checks have not run again yet.
		stillRed bool
	}{
		{"the ref turns green with main", false},
		{"the ref turns green later", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, files := reportWake(t)
			first := firstReport(t, f, obj, files)
			due := f.state(t, files.ID).NextDueAt

			if tc.stillRed {
				f.sensedWork(true, []string{brokenRef}, map[string][]string{})
				next(t, f, obj)
			}
			f.sensedWork(true, nil, map[string][]string{})
			next(t, f, obj)

			wantBlockers(t, f.state(t, obj.ID))
			if h := theHandover(t, f, obj); !reflect.DeepEqual(h, first) {
				t.Errorf("handover = %+v, want it left as %+v", h, first)
			}
			if got := f.state(t, files.ID).NextDueAt; !sameTime(due, got) {
				t.Errorf("the filing stream's next_due_at moved from %v to %v", due, got)
			}
			wantWoken(t, f)

			// A cause of the ref's own: one clear is not yet a recurrence,
			// the repair of main's not counted, and the second one is.
			once := clearOnce(t, f, obj, brokenRef)
			if h := theHandover(t, f, obj); !reflect.DeepEqual(h, first) {
				t.Errorf("handover after one clear of its own = %+v, want it left as %+v", h, first)
			}
			twice := clearOnce(t, f, obj, brokenRef)
			h := theHandover(t, f, obj)
			if h.Reason != reconcile.HandoverRecurring || h.Subject != brokenRef {
				t.Errorf("handover = %+v, want it recurring about %s", h, brokenRef)
			}
			if want := []time.Time{once, twice}; !slices.EqualFunc(h.Cleared, want, time.Time.Equal) {
				t.Errorf("cleared = %v, want %v", h.Cleared, want)
			}
		})
	}
}

// Main's checks added to a recurring handover leave it about the ref that came
// back.
func TestAReportOnlyRefLeavesARecurringHandoverAboutItsSubject(t *testing.T) {
	f, obj, _ := reportStream(t)
	clearOnce(t, f, obj, brokenRef)
	clearOnce(t, f, obj, brokenRef)
	before := theHandover(t, f, obj)
	if before.Reason != reconcile.HandoverRecurring {
		t.Fatalf("handover = %+v, want a recurring one", before)
	}

	f.sensedWork(true, []string{secondRef}, onlyMains(secondRef, mainJob))
	next(t, f, obj)

	h := theHandover(t, f, obj)
	if h.Subject != brokenRef || h.Reason != reconcile.HandoverRecurring || !reflect.DeepEqual(h.Cleared, before.Cleared) {
		t.Errorf("handover = %+v, want subject, reason and clears of %+v", h, before)
	}
	if !slices.Equal(h.Checks, []string{mainJob}) || h.Diagnosis != reconcile.FailsOnMainDiagnosis([]string{mainJob}) {
		t.Errorf("checks %v, diagnosis %q: want %s added", h.Checks, h.Diagnosis, mainJob)
	}
	if !h.At.After(before.At) {
		t.Errorf("the evidence time is still %s, want it moved", h.At)
	}
}

// A ref that comes back makes a handover of main's checks recurring, names it,
// and keeps the checks.
func TestARecurrenceOnAReportOnlyHandoverNamesTheRefThatCameBack(t *testing.T) {
	f, obj, files := reportWake(t)
	first := firstReport(t, f, obj, files)

	once := clearOnce(t, f, obj, secondRef)
	if h := theHandover(t, f, obj); !reflect.DeepEqual(h, first) {
		t.Errorf("handover after one clear = %+v, want it left as %+v", h, first)
	}
	twice := clearOnce(t, f, obj, secondRef)

	h := theHandover(t, f, obj)
	if h.Subject != secondRef || h.Reason != reconcile.HandoverRecurring {
		t.Errorf("handover = %+v, want it recurring about %s", h, secondRef)
	}
	if want := []time.Time{once, twice}; !slices.EqualFunc(h.Cleared, want, time.Time.Equal) {
		t.Errorf("cleared = %v, want %v", h.Cleared, want)
	}
	if !slices.Equal(h.Checks, first.Checks) || !strings.Contains(h.Diagnosis, mainJob) {
		t.Errorf("checks %v, diagnosis %q: want %s kept", h.Checks, h.Diagnosis, mainJob)
	}
}

// After main's repair the ref's own failure spends its attempts: its clear is
// then evidence, as for any spent blocker.
func TestAClearAfterTheRefsOwnSpentAttemptsIsEvidence(t *testing.T) {
	f, obj, _ := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)

	f.sensedWork(true, []string{brokenRef}, map[string][]string{})
	for range objective.DefaultBlockerAttempts + 1 {
		next(t, f, obj)
	}
	if h := theHandover(t, f, obj); h.Reason != reconcile.HandoverAttemptsSpent {
		t.Fatalf("handover = %+v, want a spent one", h)
	}
	f.sensedWork(true, nil, map[string][]string{})
	next(t, f, obj)

	if h := theHandover(t, f, obj); len(h.Cleared) != 1 {
		t.Errorf("cleared = %v, want the one clear", h.Cleared)
	}
}

// Unknown is not repaired (AGENTS.md rule 10): while the work environment
// cannot say whether main fails too, the mark is kept and nothing is briefed.
func TestTheMarkIsKeptWhileMainIsNotKnown(t *testing.T) {
	f, obj, log := reportStream(t)
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)
	wantReportedAside(t, f, obj, brokenRef)

	f.sensedWork(true, []string{brokenRef}, map[string][]string{})
	for _, e := range f.envs {
		if e.id == workEnv {
			e.state["unmergeable_report_only_unknown"] = []string{brokenRef}
		}
	}
	next(t, f, obj)
	next(t, f, obj)

	wantReportedAside(t, f, obj, brokenRef)
	if u := log.last(t).Unblock; u != nil {
		t.Errorf("a pass was briefed while main is not known: %+v", u)
	}
}

// The spent case is as it was: its subject, reason and attempts stay, and
// main's checks are added to them.
func TestAReportOnlyRefLeavesASpentHandoverAboutItsSubject(t *testing.T) {
	st := reconcile.State{Handovers: []reconcile.Handover{{
		Kind: reconcile.BlockerUnmergeable, Subject: brokenRef, Reason: reconcile.HandoverAttemptsSpent,
		Diagnosis: neverClearsDiagnosis, Attempts: []reconcile.Attempt{{Diagnosis: neverClearsDiagnosis}},
	}}}

	handOverMainChecks(&st, reconcile.Blocker{Kind: reconcile.BlockerUnmergeable, Subject: secondRef}, []string{mainJob}, time.Now())

	h := st.Handovers[0]
	want := neverClearsDiagnosis + "; " + reconcile.FailsOnMainDiagnosis([]string{mainJob})
	if h.Subject != brokenRef || h.Reason != reconcile.HandoverAttemptsSpent || h.Diagnosis != want {
		t.Errorf("handover = %+v, want %s still spent, diagnosis %q", h, brokenRef, want)
	}
}
