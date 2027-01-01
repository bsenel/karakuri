package reconcile

// The look at a stopped stream reads the real delivery-work environment: a ref
// off its list is repaired only when the forge said so (AGENTS.md rule 10).

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// onePRForge holds at most one pull request, on brokenRef.
type onePRForge struct {
	*versioncontrol.NoOp
	gone       bool
	mergeState string
	mergeErr   error
	checks     []versioncontrol.CheckRun
	checksErr  error
	// main is the check runs at main's head.
	main []versioncontrol.CheckRun
}

func (f onePRForge) ListBranches(context.Context, string, string) ([]versioncontrol.Branch, error) {
	return []versioncontrol.Branch{{Name: "main", SHA: "main-head"}}, nil
}

func (f onePRForge) ListPRs(context.Context, string, time.Time) ([]versioncontrol.PRSummary, error) {
	if f.gone {
		return nil, nil
	}
	return []versioncontrol.PRSummary{{ID: "7", Number: 7, HeadBranch: brokenRef, HeadSHA: "head", UpdatedAt: time.Now()}}, nil
}

func (f onePRForge) MergeState(context.Context, string, string) (string, error) {
	return f.mergeState, f.mergeErr
}

func (f onePRForge) ListChecks(_ context.Context, _, ref string) ([]versioncontrol.CheckRun, error) {
	if ref == "main-head" {
		return f.main, nil
	}
	return f.checks, f.checksErr
}

// failsMainJob is a forge whose pull request fails mainJob, which reads
// conclusion at main's head; "" is a run that has not finished.
func failsMainJob(conclusion string) onePRForge {
	status := "completed"
	if conclusion == "" {
		status = "in_progress"
	}
	failed := versioncontrol.CheckRun{ID: 1, Name: mainJob, HeadSHA: "head", Status: "completed", Conclusion: "failure"}
	onMain := versioncontrol.CheckRun{ID: 2, Name: mainJob, HeadSHA: "main-head", Status: status, Conclusion: conclusion}
	return onePRForge{mergeState: "clean", checks: []versioncontrol.CheckRun{failed}, main: []versioncontrol.CheckRun{onMain}}
}

// unsettledOnMain is each way main has not settled mainJob.
func unsettledOnMain() map[string]onePRForge {
	absent := failsMainJob("")
	absent.main[0].Name = otherJob
	return map[string]onePRForge{
		"still running":                failsMainJob(""),
		"absent while main still runs": absent,
		"cancelled":                    failsMainJob("cancelled"),
		"action required":              failsMainJob("action_required"),
	}
}

func TestAStoppedStreamStaysStoppedWhileMainHasNotSettledTheCheck(t *testing.T) {
	for name, forge := range unsettledOnMain() {
		t.Run(name, func(t *testing.T) {
			s := stoppedOnMain(t)
			s.observes(forge)

			wantStillStopped(t, s.f, s.obj)
		})
	}
}

// A blocker set aside for main's failure keeps its mark until main has settled
// the check. The passing run shows that the environment's verdict is read.
func TestASetAsideItemIsNotTakenUpWhileMainHasNotSettledTheCheck(t *testing.T) {
	cases := unsettledOnMain()
	cases["passed"] = failsMainJob("success")
	for name, forge := range cases {
		t.Run(name, func(t *testing.T) {
			f, obj, log := reportStream(t)
			f.sensedWork(true, []string{brokenRef}, onlyMains(brokenRef, mainJob))
			f.again(t, obj.ID)
			wantReportedAside(t, f, obj, brokenRef)
			stoppedStream{f: f, obj: obj}.observes(forge, "| EB-001 | other work | Planned |")

			next(t, f, obj)

			b := blockerOn(t, f.state(t, obj.ID), reconcile.BlockerUnmergeable, brokenRef)
			if name == "passed" {
				if b.SetAsideAt != nil || len(b.FailsOnMain) != 0 {
					t.Errorf("blocker = %+v, want it taken up as the ref's own failure", b)
				}
				return
			}
			if b.SetAsideAt == nil || !slices.Equal(b.FailsOnMain, []string{mainJob}) {
				t.Errorf("blocker = %+v, want it still set aside for %s", b, mainJob)
			}
			if u := log.last(t).Unblock; u != nil {
				t.Errorf("a pass was briefed while main is not known: %+v", u)
			}
		})
	}
}

func run(status, conclusion string) []versioncontrol.CheckRun {
	return []versioncontrol.CheckRun{{ID: 1, Name: "build", HeadSHA: "head", Status: status, Conclusion: conclusion}}
}

// observes makes the stream's work environment the delivery-work one over forge.
func (s stoppedStream) observes(forge onePRForge, planned ...string) {
	env := software.NewDeliveryWorkEnvironment(workEnv, forge,
		func(context.Context) (string, error) { return strings.Join(planned, "\n"), nil }, config.OwnAuthorsConfig{}, nil)
	e := s.f.env(workEnv)
	e.onSnapshot = func() {
		snap, err := env.Snapshot(context.Background())
		if err != nil {
			snap = environment.EnvironmentSnapshot{}
		}
		e.sha, e.state = snap.SHA, snap.State
	}
}

func TestAStoppedStreamStaysStoppedWhileTheForgeDoesNotSayTheRefIsRepaired(t *testing.T) {
	green := run("completed", "success")
	for name, forge := range map[string]onePRForge{
		"merge state being computed": {mergeState: "unknown", checks: green},
		"merge state unreadable":     {mergeErr: errors.New("502"), checks: green},
		"checks unreadable":          {mergeState: "clean", checksErr: errors.New("502")},
		"checks running again":       {mergeState: "clean", checks: run("in_progress", "")},
		"check cancelled":            {mergeState: "clean", checks: run("completed", "cancelled")},
		"no check yet":               {mergeState: "clean"},
	} {
		t.Run(name, func(t *testing.T) {
			s := stoppedOnRef(t)
			s.observes(forge)

			wantStillStopped(t, s.f, s.obj)
			if st := s.f.state(t, s.obj.ID); len(st.Clears) != 0 {
				t.Errorf("clears = %+v, want none", st.Clears)
			}
		})
	}
}

func TestAStoppedStreamStartsAgainOnceTheForgeSaysTheRefIsRepaired(t *testing.T) {
	for name, forge := range map[string]onePRForge{
		"pull request gone": {gone: true},
		"clean and green":   {mergeState: "clean", checks: run("completed", "success")},
		"clean and skipped": {mergeState: "clean", checks: run("completed", "skipped")},
	} {
		t.Run(name, func(t *testing.T) {
			s := stoppedOnRef(t)
			s.observes(forge)

			s.f.later(t)

			s.wantStartedAgain(t)
			wantTakenUpCause(t, s.f, s.obj, "ref_unlisted")
		})
	}
}

// A check taken off a handover comes off its diagnosis, which the backlog line
// reads.
func TestATakenUpFailureOfMainLeavesTheHandoversDiagnosis(t *testing.T) {
	at := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		checks []string
		want   string
	}{
		"one check left": {[]string{"lint", mainJob}, reconcile.FailsOnMainDiagnosis([]string{"lint"})},
		"none left":      {[]string{mainJob}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			st := reconcile.State{
				Blockers: []reconcile.Blocker{{Kind: reconcile.BlockerUnmergeable, Subject: brokenRef, FailsOnMain: []string{mainJob}}},
			}
			handOverMainChecks(&st, st.Blockers[0], tc.checks, at)
			fp := reconcile.Fingerprint{Resolved: map[string]time.Time{string(reconcile.BlockerUnmergeable): at}}

			if !refreshResolved(&st, &st.Blockers[0], fp) {
				t.Fatal("not taken up")
			}

			if h := st.Handovers[0]; slices.Contains(h.Checks, mainJob) || h.Diagnosis != tc.want {
				t.Errorf("checks %v, diagnosis %q, want %q", h.Checks, h.Diagnosis, tc.want)
			}
		})
	}
}

// A recurring handover keeps its subject, but its time is still when main's
// check was added to it, so a filing has to reach that.
func TestARecurringHandoverDatesTheFailureOfMainAddedToIt(t *testing.T) {
	at := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	st := reconcile.State{
		Blockers:  []reconcile.Blocker{{Kind: reconcile.BlockerUnmergeable, Subject: brokenRef, FailsOnMain: []string{mainJob}}},
		Handovers: []reconcile.Handover{{Kind: reconcile.BlockerUnmergeable, Subject: secondRef, Reason: reconcile.HandoverRecurring, At: at}},
	}
	handOverMainChecks(&st, st.Blockers[0], []string{mainJob}, at.Add(time.Hour))
	through := func(at time.Time) reconcile.Fingerprint {
		return reconcile.Fingerprint{Resolved: map[string]time.Time{string(reconcile.BlockerUnmergeable): at}}
	}

	if refreshResolved(&st, &st.Blockers[0], through(at)) {
		t.Fatal("taken up by a filing from before the check was handed over")
	}
	if !refreshResolved(&st, &st.Blockers[0], through(at.Add(time.Hour))) {
		t.Fatal("not taken up by a filing that covers the check")
	}
}
