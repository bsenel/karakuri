package reconcile

// Phase 40 step 14d, rule 3, "Taken up again by itself": an environment's
// snapshot state "handovers_resolved" (map[string]time.Time) names, by blocker
// kind, the evidence time of a filing whose backlog entry is Completed on main
// and in the running build. Before a pass chooses its brief, a set-aside
// blocker of such a kind whose own evidence is not newer than that time is
// taken up again: its mark, attempts and tries are dropped. Its own evidence is
// its newest failed attempt, to the second, or for a failure of main, which has
// none, the stream's handover of that kind.
//
// In these tests "inbox" reports the resolved kinds, to show that any
// environment may.

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

const resolvedKey = "handovers_resolved"

// resolve makes env report the kind resolved through at, beside whatever else
// its snapshot already says.
func (f *fixture) resolve(env string, kind reconcile.BlockerKind, at time.Time) {
	for _, e := range f.envs {
		if e.id != env {
			continue
		}
		state := maps.Clone(e.state)
		if state == nil {
			state = map[string]any{}
		}
		state[resolvedKey] = map[string]time.Time{string(kind): at}
		e.state = state
	}
}

// asideStream is a stream that has set its unmergeable ref aside, with the
// time of the newest attempt on it. Its clock runs between two seconds, so that
// "to the second" is what the tests read.
func asideStream(t *testing.T) (*fixture, objective.Objective, *requestLog, time.Time) {
	t.Helper()
	f, obj, log := workStream(t, workTemplate())
	f.clock = f.clock.Add(500 * time.Millisecond)
	f.hasWork(workEnv, true)
	spendAttempts(t, f, obj)
	wantSetAside(t, f, obj, itemBranch)
	return f, obj, log, newestAttempt(t, f, obj, reconcile.BlockerUnmergeable, itemBranch)
}

func newestAttempt(t *testing.T, f *fixture, obj objective.Objective, kind reconcile.BlockerKind, subject string) time.Time {
	t.Helper()
	b := blockerOn(t, f.state(t, obj.ID), kind, subject)
	if len(b.Tried) == 0 {
		t.Fatalf("the blocker on %q records no attempt: %+v", subject, b)
	}
	return b.Tried[len(b.Tried)-1].At
}

func takenUpRows(t *testing.T, f *fixture, obj objective.Objective) []storage.ToolEvent {
	t.Helper()
	rows, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{
		ObjectiveID: string(obj.ID), Kind: storage.ToolEventTakenUp,
	})
	if err != nil {
		t.Fatalf("list tool events: %v", err)
	}
	return rows
}

func wantTakenUpCause(t *testing.T, f *fixture, obj objective.Objective, cause string) {
	t.Helper()
	rows := takenUpRows(t, f, obj)
	if len(rows) != 1 || !strings.Contains(rows[0].PayloadJSON, `"cause":"`+cause+`"`) {
		t.Errorf("rows = %+v, want one with cause %q", rows, cause)
	}
}

func wantTakenUpRow(t *testing.T, f *fixture, obj objective.Objective, kind reconcile.BlockerKind, subject string) {
	t.Helper()
	rows := takenUpRows(t, f, obj)
	if len(rows) != 1 {
		t.Fatalf("%d %s rows, want 1: %+v", len(rows), storage.ToolEventTakenUp, rows)
	}
	var payload struct {
		Kind    string `json:"kind"`
		Subject string `json:"subject"`
	}
	if err := json.Unmarshal([]byte(rows[0].PayloadJSON), &payload); err != nil {
		t.Fatalf("payload %q: %v", rows[0].PayloadJSON, err)
	}
	if payload.Kind != string(kind) || payload.Subject != subject {
		t.Errorf("payload = %+v, want %s on %s", payload, kind, subject)
	}
}

// wantBriefedAfresh asserts that the last pass was briefed on subject, that its
// request did not list it as set aside, and that the pass's own failure is the
// only attempt the blocker now counts.
func wantBriefedAfresh(t *testing.T, f *fixture, obj objective.Objective, log *requestLog, subject string) {
	t.Helper()
	req := log.last(t)
	if req.Unblock == nil || req.Unblock.Subject != subject {
		t.Fatalf("brief = %+v, want one for %s", req.Unblock, subject)
	}
	for _, a := range req.SetAside {
		if a.Subject == subject {
			t.Errorf("the request still lists %s as set aside", subject)
		}
	}
	b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, subject)
	if b.SetAsideAt != nil || b.Attempts != 1 || len(b.Tried) != 1 {
		t.Errorf("blocker = %+v, want no mark and only this pass's attempt", b)
	}
}

func TestAResolvedSetAsideBlockerIsTakenUpAgain(t *testing.T) {
	for _, tc := range []struct {
		name     string
		resolved func(newest time.Time) time.Time
	}{
		{"resolved through the newest attempt", func(at time.Time) time.Time { return at }},
		{"resolved through the newest attempt's second", func(at time.Time) time.Time { return at.Truncate(time.Second) }},
		{"resolved later than it", func(at time.Time) time.Time { return at.Add(time.Hour) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, log, newest := asideStream(t)
			f.resolve(otherEnv, reconcile.BlockerUnmergeable, tc.resolved(newest))

			next(t, f, obj)

			wantBriefedAfresh(t, f, obj, log, itemBranch)
			wantRunning(t, f, obj)
			wantTakenUpRow(t, f, obj, reconcile.BlockerUnmergeable, itemBranch)
			wantTakenUpCause(t, f, obj, "resolved")
		})
	}
}

func TestASetAsideBlockerStaysAsideWhenNothingResolvesIt(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sense func(f *fixture, newest time.Time)
	}{
		{"resolved through a second before the newest attempt", func(f *fixture, newest time.Time) {
			f.resolve(otherEnv, reconcile.BlockerUnmergeable, newest.Truncate(time.Second).Add(-time.Second))
		}},
		{"another kind resolved", func(f *fixture, newest time.Time) {
			f.resolve(otherEnv, reconcile.BlockerVerifyFailed, newest.Add(time.Hour))
		}},
		{"nothing resolved", func(f *fixture, _ time.Time) {
			for _, e := range f.envs {
				if e.id == otherEnv {
					e.state = map[string]any{resolvedKey: map[string]time.Time{}}
				}
			}
		}},
		{"no resolved key", func(*fixture, time.Time) {}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, obj, log, newest := asideStream(t)
			tc.sense(f, newest)

			next(t, f, obj)
			next(t, f, obj)

			if u := log.last(t).Unblock; u != nil {
				t.Errorf("a set-aside blocker was briefed: %+v", u)
			}
			if got := log.last(t).SetAside; len(got) != 1 || got[0].Subject != itemBranch {
				t.Errorf("set aside on the request = %+v, want %s", got, itemBranch)
			}
			wantSetAside(t, f, obj, itemBranch)
			if b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, itemBranch); b.Attempts != twoAttempts || len(b.Tried) != twoAttempts {
				t.Errorf("blocker = %+v, want its %d attempts kept", b, twoAttempts)
			}
			if rows := takenUpRows(t, f, obj); len(rows) != 0 {
				t.Errorf("rows = %+v, want none", rows)
			}
		})
	}
}

// Only what is set aside is taken up: a blocker still being tried keeps its
// count.
func TestAResolvedKindLeavesABlockerStillBeingTriedAsItIs(t *testing.T) {
	f, obj, _ := workStream(t, workTemplate())
	f.hasWork(workEnv, true)
	f.again(t, obj.ID) // raises it
	f.again(t, obj.ID) // the first attempt
	f.resolve(otherEnv, reconcile.BlockerUnmergeable, f.clock.Add(time.Hour))

	next(t, f, obj)

	wantSetAside(t, f, obj, itemBranch)
	if rows := takenUpRows(t, f, obj); len(rows) != 0 {
		t.Errorf("rows = %+v, want none", rows)
	}
}

func TestOnlyTheSubjectTheFilingCoversIsTakenUp(t *testing.T) {
	f, obj, log, first := asideStream(t)
	f.neverMerges(itemBranch, nextBranch)
	next(t, f, obj) // raises the second ref
	next(t, f, obj)
	next(t, f, obj)
	wantSetAside(t, f, obj, nextBranch)

	f.resolve(otherEnv, reconcile.BlockerUnmergeable, first)
	next(t, f, obj)

	wantBriefedAfresh(t, f, obj, log, itemBranch)
	if got := log.last(t).SetAside; len(got) != 1 || got[0].Subject != nextBranch {
		t.Errorf("set aside on the request = %+v, want only the second ref", got)
	}
	wantSetAside(t, f, obj, nextBranch)
	wantTakenUpRow(t, f, obj, reconcile.BlockerUnmergeable, itemBranch)
}

// Its new attempts are newer evidence than the filing, so it is not taken up in
// a circle.
func TestATakenUpBlockerThatFailsAgainIsSetAsideForGood(t *testing.T) {
	f, obj, log, newest := asideStream(t)
	f.resolve(otherEnv, reconcile.BlockerUnmergeable, newest)

	next(t, f, obj)
	next(t, f, obj)

	wantSetAside(t, f, obj, itemBranch)
	hs := handoversOf(t, f, obj)
	if len(hs) != 1 || len(hs[0].Attempts) != 2*twoAttempts || !hs[0].At.After(newest) {
		t.Errorf("handovers = %+v, want one with %d attempts and evidence after %s", hs, 2*twoAttempts, newest)
	}

	for range 3 {
		next(t, f, obj)
		if u := log.last(t).Unblock; u != nil {
			t.Fatalf("the blocker was briefed again on the same filing: %+v", u)
		}
	}
	wantSetAside(t, f, obj, itemBranch)
	wantRunning(t, f, obj)
	wantTakenUpRow(t, f, obj, reconcile.BlockerUnmergeable, itemBranch)
}

// A check of main is handed over once, so taking the blocker up takes its
// checks off the handover: it is then handed over afresh, not flipped on every
// pass.
func TestATakenUpFailureOfMainIsHandedOverAfresh(t *testing.T) {
	f, obj, log := reportStream(t)
	f.use(t, map[string]string{"git": "aaa", workEnv: "t1", otherEnv: "i1"})
	f.clock = f.clock.Add(500 * time.Millisecond)
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)
	wantReportedAside(t, f, obj, brokenRef)
	first := wantReported(t, f, obj, brokenRef, mainJob)

	f.resolve(otherEnv, reconcile.BlockerUnmergeable, first.At.Truncate(time.Second))
	next(t, f, obj)

	h := wantReported(t, f, obj, brokenRef, mainJob)
	if !h.At.After(first.At) {
		t.Errorf("the handover's evidence time is still %s, want a new one", h.At)
	}
	if !slices.Equal(h.Checks, []string{mainJob}) || strings.Count(h.Diagnosis, mainJob) != 1 {
		t.Errorf("handover = %+v, want %s listed once", h, mainJob)
	}
	wantReportedAside(t, f, obj, brokenRef)
	wantTakenUpRow(t, f, obj, reconcile.BlockerUnmergeable, brokenRef)

	for range 3 {
		next(t, f, obj)
		if u := log.last(t).Unblock; u != nil {
			t.Fatalf("a report-only blocker was briefed: %+v", u)
		}
	}
	if got := wantReported(t, f, obj, brokenRef, mainJob); !got.At.Equal(h.At) {
		t.Errorf("the handover's evidence time moved from %s to %s on the same filing", h.At, got.At)
	}
	wantReportedAside(t, f, obj, brokenRef)
	wantRunning(t, f, obj)
	wantTakenUpRow(t, f, obj, reconcile.BlockerUnmergeable, brokenRef)
}

func TestAFailureOfMainHandedOverAfterTheFilingStaysAside(t *testing.T) {
	f, obj, _ := reportStream(t)
	f.use(t, map[string]string{"git": "aaa", workEnv: "t1", otherEnv: "i1"})
	f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
	f.again(t, obj.ID)
	first := wantReported(t, f, obj, brokenRef, mainJob)

	f.resolve(otherEnv, reconcile.BlockerUnmergeable, first.At.Add(-time.Second))
	next(t, f, obj)

	if got := wantReported(t, f, obj, brokenRef, mainJob); !got.At.Equal(first.At) {
		t.Errorf("the handover's evidence time moved from %s to %s", first.At, got.At)
	}
	wantReportedAside(t, f, obj, brokenRef)
	if rows := takenUpRows(t, f, obj); len(rows) != 0 {
		t.Errorf("rows = %+v, want none", rows)
	}
}

func TestTheFingerprintCarriesTheResolvedKindsOfEveryEnvironment(t *testing.T) {
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	env := func(id string, state map[string]any) environment.Environment {
		return &fakeEnv{id: id, sha: id + "-1", state: state}
	}
	without := fingerprint(context.Background(), []environment.Environment{env("a", nil), env("b", nil)})
	with := fingerprint(context.Background(), []environment.Environment{
		env("a", map[string]any{resolvedKey: map[string]time.Time{string(reconcile.BlockerVerifyFailed): at}}),
		env("b", map[string]any{resolvedKey: map[string]time.Time{string(reconcile.BlockerUnmergeable): at}}),
	})

	want := map[string]time.Time{string(reconcile.BlockerVerifyFailed): at, string(reconcile.BlockerUnmergeable): at}
	if !maps.EqualFunc(with.Resolved, want, time.Time.Equal) {
		t.Errorf("resolved = %v, want %v", with.Resolved, want)
	}
	if without.Resolved != nil {
		t.Errorf("resolved = %v with no key, want nil", without.Resolved)
	}
	if with.SHA != without.SHA || compare(without, with).Changed || compare(with, without).Changed {
		t.Errorf("the resolved kinds moved the hash: %q and %q", without.SHA, with.SHA)
	}
}

func TestTheResolvedKindsAreNotStored(t *testing.T) {
	f, obj := plainStream(t)
	f.resolve(refEnvironment, reconcile.BlockerVerifyFailed, f.clock)

	f.again(t, obj.ID)

	st := f.state(t, obj.ID)
	if st.Converged.SHA == "" {
		t.Fatalf("the stream kept no baseline: %+v", st)
	}
	if st.Converged.Resolved != nil {
		t.Errorf("stored resolved = %v, want none", st.Converged.Resolved)
	}
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	if strings.Contains(strings.ToLower(string(raw)), "resolved") {
		t.Errorf("the state holds the resolved kinds: %s", raw)
	}
}
