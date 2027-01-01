package software

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// Phase 40 step 14d rule 4: the delivery_work snapshot also names the delivery
// stream's branches whose only problem is a defect of main, in
// "unmergeable_report_only" (sorted []string), with their failing checks in
// "unmergeable_report_only_checks" (map[string][]string by branch). Reconcile
// hands those over and spends no attempt on them.

func reportOnlySnapshot(t *testing.T, forge versioncontrol.VersionControlAdapter) (string, map[string]any) {
	t.Helper()
	main := &mainFile{text: roadmapNothingPlanned}
	env := NewDeliveryWorkEnvironment("software.env.delivery_work", forge, main.read, config.OwnAuthorsConfig{}, nil)
	snap, err := env.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if snap.SHA == "" {
		t.Fatal("empty SHA although main's roadmap and the pull requests were readable")
	}
	return snap.SHA, snap.State
}

// reportOnlyForge has, on a main where mainCheck fails: two delivery branches
// that fail only it, one that fails a check of its own as well, one that
// conflicts, and a UX branch that fails only main's.
func reportOnlyForge(mainConclusion string) *mainForge {
	f := newMainForge(mainRun(1, mainCheck, mainSHA, mainConclusion), mainRun(2, "zz-build", mainSHA, mainConclusion))
	f.addPR(1, defectBranch, map[string]string{mainCheck: "failure", "zz-build": "failure"})
	f.addPR(2, defectBranch2, map[string]string{mainCheck: "failure"})
	f.addPR(3, deliveryBranch1, map[string]string{mainCheck: "failure", ownCheck: "failure"})
	f.addPR(4, deliveryBranch2, map[string]string{mainCheck: "failure"})
	f.mergeStates["4"] = "conflicting"
	f.addPR(5, uxBranch, map[string]string{mainCheck: "failure"})
	return f
}

func TestDeliveryWorkReportOnlyListsTheBranchesThatFailOnlyWithMain(t *testing.T) {
	sha, state := reportOnlySnapshot(t, reportOnlyForge("failure"))

	want := []string{defectBranch2, defectBranch}
	if got, _ := state["unmergeable_report_only"].([]string); !reflect.DeepEqual(got, want) {
		t.Errorf("state[unmergeable_report_only] = %#v, want %v", state["unmergeable_report_only"], want)
	}
	checks, _ := state["unmergeable_report_only_checks"].(map[string][]string)
	got := map[string][]string{}
	for branch, names := range checks {
		got[branch] = slices.Sorted(slices.Values(names))
	}
	wantChecks := map[string][]string{defectBranch: {"zz-build", mainCheck}, defectBranch2: {mainCheck}}
	if !reflect.DeepEqual(got, wantChecks) {
		t.Errorf("state[unmergeable_report_only_checks] = %#v, want %v", state["unmergeable_report_only_checks"], wantChecks)
	}

	// They are still unmergeable, and they move nothing else.
	all := []string{deliveryBranch2, defectBranch2, deliveryBranch1, defectBranch}
	slices.Sort(all)
	if got, _ := state["unmergeable_prs"].([]string); !reflect.DeepEqual(got, all) {
		t.Errorf("state[unmergeable_prs] = %v, want every unmergeable delivery branch: %v", got, all)
	}
	ownSHA, own := reportOnlySnapshot(t, reportOnlyForge("success"))
	if state["has_work"] != own["has_work"] || !reflect.DeepEqual(state["reasons"], own["reasons"]) || sha != ownSHA {
		t.Errorf("has_work, reasons or version moved with main's defect: %v %v %s vs %v %v %s",
			state["has_work"], state["reasons"], sha, own["has_work"], own["reasons"], ownSHA)
	}
	if got, _ := own["unmergeable_report_only"].([]string); len(got) != 0 {
		t.Errorf("state[unmergeable_report_only] = %v on a passing main, want none", got)
	}
}

// A branch for which it is not known whether main fails too is named apart, so
// that a mark it already has is kept (AGENTS.md rule 10): main cannot be read,
// or main has not settled a failed check.
func TestDeliveryWorkNamesTheBranchesForWhichMainIsNotKnown(t *testing.T) {
	unreadable := reportOnlyForge("failure")
	unreadable.mainChecksErr = versioncontrol.ErrUnsupported
	// zz-build is running on main; mainCheck fails and ownCheck passed there.
	oneRunning := newMainForge(mainRun(1, mainCheck, mainSHA, "failure"), mainRun(2, "zz-build", mainSHA, ""),
		mainRun(3, ownCheck, mainSHA, "success"))
	oneRunning.addPR(1, defectBranch, map[string]string{mainCheck: "failure", "zz-build": "failure"})
	oneRunning.addPR(2, defectBranch2, map[string]string{mainCheck: "failure"})
	// A check of the branch's own, as it passed on main, settles it.
	oneRunning.addPR(3, deliveryBranch1, map[string]string{"zz-build": "failure", ownCheck: "failure"})

	// Every delivery branch with a failed check; the conflicting one is not.
	all := []string{defectBranch2, deliveryBranch1, defectBranch}
	slices.Sort(all)
	for name, tc := range map[string]struct {
		forge *mainForge
		want  []string
	}{
		"main cannot be read":   {unreadable, all},
		"main's job is running": {oneRunning, []string{defectBranch}},
		"main fails":            {reportOnlyForge("failure"), nil},
		"main passes":           {reportOnlyForge("success"), nil},
	} {
		t.Run(name, func(t *testing.T) {
			_, state := reportOnlySnapshot(t, tc.forge)
			if got, _ := state["unmergeable_report_only_unknown"].([]string); !slices.Equal(got, tc.want) {
				t.Errorf("state[unmergeable_report_only_unknown] = %v, want %v", got, tc.want)
			}
		})
	}
}

// A failed check is known only by a settled result at main's head: a run that
// passed or failed, or no run once every run there has finished, which leaves
// the check the branch's own.
func TestDeliveryWorkMainIsNotKnownUntilTheCheckIsSettledThere(t *testing.T) {
	other := func(conclusion string) versioncontrol.CheckRun {
		return mainRun(2, "another", mainSHA, conclusion)
	}
	check := func(conclusion string) versioncontrol.CheckRun {
		return mainRun(1, mainCheck, mainSHA, conclusion)
	}
	for name, tc := range map[string]struct {
		main             []versioncontrol.CheckRun
		unknown, onMains bool
	}{
		"absent, another run unfinished": {main: []versioncontrol.CheckRun{other("")}, unknown: true},
		"absent, no run listed":          {unknown: true},
		"cancelled":                      {main: []versioncontrol.CheckRun{check("cancelled")}, unknown: true},
		"awaiting approval":              {main: []versioncontrol.CheckRun{check("action_required")}, unknown: true},
		// Skipped is what a job reads when the job it needs failed.
		"skipped":                    {main: []versioncontrol.CheckRun{check("skipped")}, unknown: true},
		"still running":              {main: []versioncontrol.CheckRun{check("")}, unknown: true},
		"absent, every run finished": {main: []versioncontrol.CheckRun{other("failure")}},
		"passed":                     {main: []versioncontrol.CheckRun{check("success"), other("")}},
		"neutral":                    {main: []versioncontrol.CheckRun{check("neutral")}},
		"failed":                     {main: []versioncontrol.CheckRun{check("failure"), other("")}, onMains: true},
	} {
		t.Run(name, func(t *testing.T) {
			forge := newMainForge(tc.main...)
			forge.addPR(1, defectBranch, map[string]string{mainCheck: "failure"})

			_, state := reportOnlySnapshot(t, forge)

			var want, wantOnMains []string
			if tc.unknown {
				want = []string{defectBranch}
			}
			if tc.onMains {
				wantOnMains = []string{defectBranch}
			}
			if got, _ := state["unmergeable_report_only_unknown"].([]string); !slices.Equal(got, want) {
				t.Errorf("state[unmergeable_report_only_unknown] = %v, want %v", got, want)
			}
			if got, _ := state["unmergeable_report_only"].([]string); !slices.Equal(got, wantOnMains) {
				t.Errorf("state[unmergeable_report_only] = %v, want %v", got, wantOnMains)
			}
		})
	}
}

// One failed check settled as the branch's own keeps the pull request the
// branch's to repair, whatever main has yet to say of the other.
func TestDeliveryWorkMainIsKnownWithOneCheckOfTheBranchsOwn(t *testing.T) {
	forge := newMainForge(mainRun(1, ownCheck, mainSHA, "success"), mainRun(2, mainCheck, mainSHA, "cancelled"))
	forge.addPR(1, defectBranch, map[string]string{mainCheck: "failure", ownCheck: "failure"})

	_, state := reportOnlySnapshot(t, forge)

	if got, _ := state["unmergeable_report_only_unknown"].([]string); len(got) != 0 {
		t.Errorf("state[unmergeable_report_only_unknown] = %v, want none", got)
	}
}

// With main unreadable nothing is report-only: the failures stay the branches'.
func TestDeliveryWorkReportOnlyIsEmptyWhenMainCannotBeRead(t *testing.T) {
	forge := reportOnlyForge("failure")
	forge.mainChecksErr = versioncontrol.ErrUnsupported

	_, state := reportOnlySnapshot(t, forge)

	if got, _ := state["unmergeable_report_only"].([]string); len(got) != 0 {
		t.Errorf("state[unmergeable_report_only] = %v on a main that was not read, want none", got)
	}
	if got, _ := state["unmergeable_prs"].([]string); len(got) != 4 {
		t.Errorf("state[unmergeable_prs] = %v, want all four delivery branches still listed", got)
	}
}
