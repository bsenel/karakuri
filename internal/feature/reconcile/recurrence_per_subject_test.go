package reconcile

// EB-023: a recurring blocker is counted per (kind, subject), with still one
// handover per kind. A kind is handed over when the same subject clears for the
// second time inside the window. After that a clear adds evidence only if it is
// about the handover's subject, or is the second clear of its own subject
// inside the window, which adds both times. pushed_refs_violation keeps
// counting per kind.

import (
	"slices"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/reconcile"
)

const (
	recurrenceWindow = 48 * time.Hour

	refA = "karakuri/a"
	refB = "karakuri/b"

	diagnosisOfA = "DIAGNOSIS: ref A conflicts with main"
)

// hour is the n-th hour of the tests' fixed day.
func hour(n int) time.Time {
	return time.Date(2026, 3, 4, n, 0, 0, 0, time.UTC)
}

// clearOn has one pass at hour n read the blocker of kind on subject cleared.
func clearOn(st *reconcile.State, kind reconcile.BlockerKind, subject string, n int) {
	noteRecurrence(st, []reconcile.Clear{{Kind: kind, Subject: subject, At: hour(n)}}, recurrenceWindow, hour(n))
}

// unmergeable has one pass at hour n read ref mergeable again.
func unmergeable(st *reconcile.State, ref string, n int) {
	clearOn(st, reconcile.BlockerUnmergeable, ref, n)
}

// recurringOnA is a state whose unmergeable_pr handover was made by ref A
// cleared at hours 1 and 2.
func recurringOnA() *reconcile.State {
	st := &reconcile.State{}
	unmergeable(st, refA, 1)
	unmergeable(st, refA, 2)
	return st
}

// spentOnA is a state whose unmergeable_pr handover is ref A's spent attempts,
// listed at hour 2.
func spentOnA() *reconcile.State {
	st := &reconcile.State{}
	handOverSpent(st, reconcile.Blocker{
		Kind: reconcile.BlockerUnmergeable, Subject: refA,
		Tried: []reconcile.Attempt{{LoopID: "loop-1", At: hour(2), Diagnosis: diagnosisOfA}},
	}, hour(2))
	return st
}

// onlyHandover is the state's one handover.
func onlyHandover(t *testing.T, st *reconcile.State) reconcile.Handover {
	t.Helper()
	if len(st.Handovers) != 1 {
		t.Fatalf("handovers = %+v, want one", st.Handovers)
	}
	return st.Handovers[0]
}

// wantTimes compares the handover's cleared times, in any order.
func wantTimes(t *testing.T, got []time.Time, want ...time.Time) {
	t.Helper()
	sorted := slices.Clone(got)
	slices.SortFunc(sorted, time.Time.Compare)
	if !slices.EqualFunc(sorted, want, time.Time.Equal) {
		t.Errorf("cleared = %v, want %v", sorted, want)
	}
}

// (a)
func TestRecurrenceOfTwoSubjectsClearedOnceEachIsNotHandedOver(t *testing.T) {
	st := &reconcile.State{}
	unmergeable(st, refA, 1)
	unmergeable(st, refB, 2)
	if len(st.Handovers) != 0 {
		t.Errorf("handovers = %+v for two refs each cleared once, want none", st.Handovers)
	}
}

// (b)
func TestRecurrenceOfOneSubjectClearedTwiceIsHandedOver(t *testing.T) {
	h := onlyHandover(t, recurringOnA())
	if h.Kind != reconcile.BlockerUnmergeable || h.Subject != refA || h.Reason != reconcile.HandoverRecurring {
		t.Errorf("handover = %s on %q (%s), want unmergeable_pr on %q (recurring)", h.Kind, h.Subject, h.Reason, refA)
	}
	wantTimes(t, h.Cleared, hour(1), hour(2))
	if !h.At.Equal(hour(2)) {
		t.Errorf("at = %v, want %v", h.At, hour(2))
	}
}

// (c, d)
func TestRecurrenceEvidenceFromOneClearAfterAHandover(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state func() *reconcile.State
		ref   string
		want  []time.Time
	}{
		{"recurring: another ref adds nothing", recurringOnA, refB, []time.Time{hour(1), hour(2)}},
		{"attempts spent: another ref adds nothing", spentOnA, refB, nil},
		{"recurring: the handover's ref adds its time", recurringOnA, refA, []time.Time{hour(1), hour(2), hour(3)}},
		{"attempts spent: the handover's ref adds its time", spentOnA, refA, []time.Time{hour(3)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := tc.state()
			before := onlyHandover(t, st)
			unmergeable(st, tc.ref, 3)
			h := onlyHandover(t, st)
			wantTimes(t, h.Cleared, tc.want...)
			if h.Subject != refA || h.Reason != before.Reason {
				t.Errorf("handover = %q (%s), want %q (%s)", h.Subject, h.Reason, refA, before.Reason)
			}
			if tc.ref != refA && !h.At.Equal(before.At) {
				t.Errorf("at = %v after a single clear of another ref, want %v", h.At, before.At)
			}
		})
	}
}

// (e, f) A second ref cleared twice adds both its times. A recurring handover
// then names it; a spent one stays about the ref whose attempts were spent.
func TestRecurrenceOfASecondSubjectAfterAHandover(t *testing.T) {
	for _, tc := range []struct {
		name      string
		state     func() *reconcile.State
		subject   string
		reason    reconcile.HandoverReason
		diagnosis string
		want      []time.Time
	}{
		{"recurring", recurringOnA, refB, reconcile.HandoverRecurring, "", []time.Time{hour(1), hour(2), hour(3), hour(4)}},
		{"attempts spent", spentOnA, refA, reconcile.HandoverAttemptsSpent, diagnosisOfA, []time.Time{hour(3), hour(4)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := tc.state()
			unmergeable(st, refB, 3)
			unmergeable(st, refB, 4)
			h := onlyHandover(t, st)
			wantTimes(t, h.Cleared, tc.want...)
			if h.Subject != tc.subject || h.Reason != tc.reason || h.Diagnosis != tc.diagnosis {
				t.Errorf("handover = %q (%s) %q, want %q (%s) %q", h.Subject, h.Reason, h.Diagnosis, tc.subject, tc.reason, tc.diagnosis)
			}
		})
	}
}

// (g) The third clear of B adds its own time, not the two already added.
func TestRecurrenceEvidenceHoldsEachTimeOnce(t *testing.T) {
	st := spentOnA()
	unmergeable(st, refB, 3)
	unmergeable(st, refB, 4)
	unmergeable(st, refB, 5)
	times := map[time.Time]int{}
	for _, at := range onlyHandover(t, st).Cleared {
		times[at]++
	}
	for at, n := range times {
		if n > 1 {
			t.Errorf("%v is in cleared %d times, want at most once", at, n)
		}
	}
	// B's first two clears are its second inside the window, so both are
	// evidence. The third is neither about A nor yet a new second clear.
	wantTimes(t, onlyHandover(t, st).Cleared, hour(3), hour(4))
}

// (h) Making A's handover forgets A's remembered clears and keeps B's.
func TestRecurrenceRemembersAnotherSubjectAcrossAHandover(t *testing.T) {
	st := &reconcile.State{}
	unmergeable(st, refB, 1)
	unmergeable(st, refA, 2)
	unmergeable(st, refA, 3)
	wantTimes(t, onlyHandover(t, st).Cleared, hour(2), hour(3))
	unmergeable(st, refB, 4)
	h := onlyHandover(t, st)
	wantTimes(t, h.Cleared, hour(1), hour(2), hour(3), hour(4))
	if h.Subject != refB {
		t.Errorf("subject = %q, want %q: the last subject to recur", h.Subject, refB)
	}
}

// (i) A stream that pushes outside its declared refs twice repeats one fault,
// whichever refs it pushed to.
func TestRecurrenceOfPushedRefsViolationsStaysPerKind(t *testing.T) {
	st := &reconcile.State{}
	clearOn(st, reconcile.BlockerPushedRefsViolation, refA, 1)
	clearOn(st, reconcile.BlockerPushedRefsViolation, refB, 2)
	wantTimes(t, onlyHandover(t, st).Cleared, hour(1), hour(2))

	clearOn(st, reconcile.BlockerPushedRefsViolation, "karakuri/c", 3)
	wantTimes(t, onlyHandover(t, st).Cleared, hour(1), hour(2), hour(3))
}
