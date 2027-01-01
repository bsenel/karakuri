package software

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// Phase 40 step 14d rule 4: a failed check whose newest run at main's head
// failed too is a defect of main, not of the pull request's branch. A pull
// request whose every failing check is one is marked "main_defect" on its
// unmergeable_prs entry and is not repaired on its branch; the delivery stream
// hands it over and every other stream reports it to the owner.
//
// Only main's head is read. The forge adapter asks GitHub for a commit's check
// runs without filter=all, so earlier runs of a check at one commit are not
// returned, and "both failed and passed at one commit" cannot be seen.

const (
	mainSHA       = "mainsha"
	defectBranch  = "karakuri/phase-40-step-14d-defect"
	defectBranch2 = "karakuri/phase-39-step-4-defect"
	// Names that appear nowhere else in a planner line.
	mainCheck = "zz-integration"
	ownCheck  = "zz-unit"
)

// mainForge is step 6a's forge with main's head on it: the branch "main" and
// the checks at mainSHA, which it also answers for the ref "main". It counts
// what is read of main.
type mainForge struct {
	unmergeableForge
	mainHeadErr   error
	mainChecksErr error

	mainHeadReads  int
	mainCheckReads int
}

func (f *mainForge) ListBranches(ctx context.Context, repo, prefix string) ([]versioncontrol.Branch, error) {
	if strings.HasPrefix("main", prefix) && prefix != "" {
		f.mainHeadReads++
		if f.mainHeadErr != nil {
			return nil, f.mainHeadErr
		}
	}
	return f.unmergeableForge.ListBranches(ctx, repo, prefix)
}

func (f *mainForge) ListChecks(ctx context.Context, repo, ref string) ([]versioncontrol.CheckRun, error) {
	if ref == "main" || ref == mainSHA {
		f.mainCheckReads++
		if f.mainChecksErr != nil {
			return nil, f.mainChecksErr
		}
		return f.checks[mainSHA], nil
	}
	return f.unmergeableForge.ListChecks(ctx, repo, ref)
}

func mainRun(id int64, name, sha, conclusion string) versioncontrol.CheckRun {
	c := versioncontrol.CheckRun{ID: id, Name: name, HeadSHA: sha, Status: "completed", Conclusion: conclusion}
	if conclusion == "" {
		c.Status = "in_progress"
	}
	return c
}

// newMainForge has main at mainSHA with these checks, behind a branch that
// only starts like it.
func newMainForge(mainChecks ...versioncontrol.CheckRun) *mainForge {
	f := &mainForge{}
	f.branches = []versioncontrol.Branch{{Name: "main-old", SHA: "oldsha"}, {Name: "main", SHA: mainSHA}}
	f.mergeStates = map[string]string{}
	f.checks = map[string][]versioncontrol.CheckRun{mainSHA: mainChecks}
	return f
}

// addPR adds an open pull request whose head has these checks, each given as
// name and conclusion.
func (f *mainForge) addPR(number int, branch string, conclusions map[string]string) {
	sha := fmt.Sprintf("sha%d", number)
	f.prs = append(f.prs, openPR(number, branch, sha, time.Hour))
	id := int64(number * 10)
	for name, conclusion := range conclusions {
		id++
		f.checks[sha] = append(f.checks[sha], mainRun(id, name, sha, conclusion))
	}
}

func observeMain(f *mainForge) map[string]any {
	state := map[string]any{}
	observeUnmergeablePRs(context.Background(), f, "owner/repo", state)
	return state
}

// entryFor is the unmergeable_prs entry of pull request number, as JSON reads
// it, so that the test fixes the keys and not the Go type.
func entryFor(t *testing.T, state map[string]any, number int) map[string]any {
	t.Helper()
	b, err := json.Marshal(state["unmergeable_prs"])
	if err != nil {
		t.Fatalf("marshal unmergeable_prs: %v", err)
	}
	var list []map[string]any
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatalf("unmergeable_prs is not a list: %v (%s)", err, b)
	}
	for _, e := range list {
		if e["pr"] == fmt.Sprint(number) {
			return e
		}
	}
	t.Fatalf("pull request %d is not listed: %s", number, b)
	return nil
}

func lineFor(t *testing.T, state map[string]any, branch string) string {
	t.Helper()
	l, ok := lineNaming(unmergeableLines(t, state), branch)
	if !ok {
		t.Fatalf("no planner line names %s; lines: %q", branch, unmergeableLines(t, state))
	}
	return l
}

// assertAsToday holds the entry and the line of a delivery pull request with
// the failed check(s) names to exactly what they were before rule 4.
func assertAsToday(t *testing.T, state map[string]any, number int, branch, names string) {
	t.Helper()
	reason := "check failed: " + names
	wantEntry := map[string]any{
		"pr": fmt.Sprint(number), "number": float64(number), "branch": branch,
		"stream": roadmapDeliveryTemplateID, "reason": reason,
	}
	if got := entryFor(t, state, number); !reflect.DeepEqual(got, wantEntry) {
		t.Errorf("entry = %v, want it unchanged: %v", got, wantEntry)
	}
	wantLine := fmt.Sprintf("Pull request #%d on branch %s of stream %s %s: %s.",
		number, branch, roadmapDeliveryTemplateID, reason, reasonInstruction(roadmapDeliveryTemplateID, reason))
	if got := lineFor(t, state, branch); got != wantLine {
		t.Errorf("planner line = %q, want it unchanged: %q", got, wantLine)
	}
}

func assertHandedOver(t *testing.T, state map[string]any, number int, branch string, checks ...string) {
	t.Helper()
	assertMainDefect(t, state, number, branch, "handed over", checks...)
}

// assertMainDefect holds pull request number to main's defect, with a line that
// says then of it.
func assertMainDefect(t *testing.T, state map[string]any, number int, branch, then string, checks ...string) {
	t.Helper()
	e := entryFor(t, state, number)
	if e["main_defect"] != true {
		t.Errorf("entry of pull request %d does not say main_defect: %v", number, e)
	}
	reason, _ := e["reason"].(string)
	line := lineFor(t, state, branch)
	for _, name := range checks {
		if !strings.Contains(reason, name) {
			t.Errorf("reason %q does not name the failed check %q", reason, name)
		}
		if !strings.Contains(line, name) {
			t.Errorf("line %q does not name the failed check %q", line, name)
		}
	}
	for _, want := range []string{"do not repair it on that branch", "main's defect", then} {
		if !strings.Contains(line, want) {
			t.Errorf("line does not say %q: %q", want, line)
		}
	}
	for _, not := range []string{"fix the cause on that branch", "merge main"} {
		if strings.Contains(line, not) {
			t.Errorf("line still says %q of main's defect: %q", not, line)
		}
	}
}

func TestMainDefectWhenEveryFailingCheckFailsOnMainToo(t *testing.T) {
	const uxDefect = "karakuri/ux-2027-01-01"
	forge := newMainForge(mainRun(1, mainCheck, mainSHA, "failure"), mainRun(2, ownCheck, mainSHA, "timed_out"))
	forge.addPR(501, defectBranch, map[string]string{mainCheck: "failure", ownCheck: "failure", "lint": "success"})
	// A stream that only reports failed checks is marked the same, and has
	// no handover to be promised.
	forge.addPR(502, uxDefect, map[string]string{mainCheck: "failure"})

	state := observeMain(forge)

	assertHandedOver(t, state, 501, defectBranch, mainCheck, ownCheck)
	assertMainDefect(t, state, 502, uxDefect, "report it to the owner as a blocker", mainCheck)
	if line := lineFor(t, state, uxDefect); strings.Contains(line, "handed over") {
		t.Errorf("line promises a handover nothing makes: %q", line)
	}
}

// The newest run at main's head speaks for the check, as at a pull request's.
func TestMainDefectReadsTheNewestRunAtMainsHead(t *testing.T) {
	forge := newMainForge(mainRun(2, mainCheck, mainSHA, "failure"), mainRun(1, mainCheck, mainSHA, "success"))
	forge.addPR(503, defectBranch, map[string]string{mainCheck: "failure"})
	assertHandedOver(t, observeMain(forge), 503, defectBranch, mainCheck)

	forge = newMainForge(mainRun(1, mainCheck, mainSHA, "failure"), mainRun(2, mainCheck, mainSHA, "success"))
	forge.addPR(504, defectBranch, map[string]string{mainCheck: "failure"})
	assertAsToday(t, observeMain(forge), 504, defectBranch, mainCheck)
}

func TestMainDefectNotWithoutAFailureAtMainsHead(t *testing.T) {
	cases := map[string][]versioncontrol.CheckRun{
		"passed on main":            {mainRun(1, mainCheck, mainSHA, "success")},
		"still running on main":     {mainRun(1, mainCheck, mainSHA, "")},
		"cancelled on main":         {mainRun(1, mainCheck, mainSHA, "cancelled")},
		"absent on main":            {mainRun(1, "another", mainSHA, "failure")},
		"no check on main":          nil,
		"failed on an older commit": {mainRun(1, mainCheck, "oldsha", "failure")},
	}
	for name, mainChecks := range cases {
		t.Run(name, func(t *testing.T) {
			forge := newMainForge(mainChecks...)
			forge.addPR(505, defectBranch, map[string]string{mainCheck: "failure"})
			assertAsToday(t, observeMain(forge), 505, defectBranch, mainCheck)
		})
	}
}

// One failing check of the branch's own keeps the pull request the branch's to
// repair; the line still says which check is main's.
func TestMainDefectOfOneCheckLeavesTheBranchToRepair(t *testing.T) {
	forge := newMainForge(mainRun(1, mainCheck, mainSHA, "failure"), mainRun(2, ownCheck, mainSHA, "success"))
	forge.addPR(506, defectBranch, map[string]string{mainCheck: "failure", ownCheck: "failure"})

	state := observeMain(forge)

	e := entryFor(t, state, 506)
	if e["main_defect"] == true {
		t.Errorf("entry says main_defect with a failure of the branch's own: %v", e)
	}
	reason, _ := e["reason"].(string)
	line := lineFor(t, state, defectBranch)
	if !strings.Contains(line, "fix the cause on that branch") {
		t.Errorf("line does not send the repair to the branch: %q", line)
	}
	// What the line says beyond the reason, which names both checks.
	rest := strings.Replace(line, reason, "", 1)
	if !strings.Contains(rest, mainCheck) || !strings.Contains(rest, "main's") {
		t.Errorf("line does not say that %s is main's: %q", mainCheck, line)
	}
	if strings.Contains(rest, ownCheck) {
		t.Errorf("line names the branch's own check %s as main's: %q", ownCheck, line)
	}
}

// A main that cannot be read is not a main that passes (AGENTS.md rule 10).
func TestMainDefectNotKnownWhenMainCannotBeRead(t *testing.T) {
	unreachable := errors.New("github: 502")
	cases := map[string]func(*mainForge){
		"head":    func(f *mainForge) { f.mainHeadErr, f.mainChecksErr = unreachable, unreachable },
		"no main": func(f *mainForge) { f.branches, f.mainChecksErr = nil, unreachable },
		"checks":  func(f *mainForge) { f.mainChecksErr = unreachable },
	}
	for name, breakMain := range cases {
		t.Run(name, func(t *testing.T) {
			const conflicting = "karakuri/discovery-2027-01-01"
			forge := newMainForge(mainRun(1, mainCheck, mainSHA, "failure"))
			forge.addPR(507, defectBranch, map[string]string{mainCheck: "failure"})
			forge.addPR(508, defectBranch2, map[string]string{ownCheck: "failure"})
			forge.addPR(509, conflicting, nil)
			forge.mergeStates["509"] = "conflicting"
			breakMain(forge)

			state := observeMain(forge)

			for number, branch := range map[int]string{507: defectBranch, 508: defectBranch2} {
				e := entryFor(t, state, number)
				if e["main_defect"] == true {
					t.Errorf("pull request %d is main_defect on a main that was not read: %v", number, e)
				}
				line := lineFor(t, state, branch)
				reason, _ := e["reason"].(string)
				for _, want := range []string{reasonInstruction(roadmapDeliveryTemplateID, reason), "whether main fails too is not known"} {
					if !strings.Contains(line, want) {
						t.Errorf("line does not say %q: %q", want, line)
					}
				}
			}
			if e := entryFor(t, state, 509); e["reason"] != reasonConflict {
				t.Errorf("the conflicting pull request is hidden or changed: %v", e)
			}
		})
	}
}

func TestMainDefectReadsMainOncePerObservation(t *testing.T) {
	forge := newMainForge(mainRun(1, mainCheck, mainSHA, "failure"))
	forge.addPR(510, defectBranch, map[string]string{mainCheck: "failure"})
	forge.addPR(511, defectBranch2, map[string]string{mainCheck: "failure"})

	observeMain(forge)

	if forge.mainCheckReads != 1 || forge.mainHeadReads > 1 {
		t.Errorf("read main's checks %d times and its head %d times for two failing pull requests, want once", forge.mainCheckReads, forge.mainHeadReads)
	}
	// The next observation reads it again: main moves.
	observeMain(forge)
	if forge.mainCheckReads != 2 {
		t.Errorf("read main's checks %d times in two observations, want 2", forge.mainCheckReads)
	}
}

func TestMainDefectReadsNothingOfMainWhenNoCheckFailed(t *testing.T) {
	forge := newMainForge(mainRun(1, mainCheck, mainSHA, "failure"))
	forge.addPR(512, defectBranch, map[string]string{mainCheck: "success"})
	forge.addPR(513, defectBranch2, map[string]string{mainCheck: ""})
	// Neither a conflict nor missing checks is a failed check.
	forge.addPR(514, "karakuri/ux-2027-01-02", nil)
	forge.addPR(515, "karakuri/discovery-2027-01-02", map[string]string{mainCheck: "failure"})
	forge.mergeStates["515"] = "conflicting"

	observeMain(forge)

	if forge.mainCheckReads != 0 || forge.mainHeadReads != 0 {
		t.Errorf("read main's checks %d times and its head %d times with no failed check to explain", forge.mainCheckReads, forge.mainHeadReads)
	}
}

func TestMainDefectIsNeverAConflict(t *testing.T) {
	forge := newMainForge(mainRun(1, mainCheck, mainSHA, "failure"))
	forge.addPR(516, defectBranch, map[string]string{mainCheck: "failure"})
	forge.mergeStates["516"] = "conflicting"
	// A second, unconflicted one makes sure main is a failing main.
	forge.addPR(517, defectBranch2, map[string]string{mainCheck: "failure"})

	state := observeMain(forge)

	e := entryFor(t, state, 516)
	if e["main_defect"] == true || e["reason"] != reasonConflict {
		t.Errorf("a conflicting pull request is read as main's defect: %v", e)
	}
	if line := lineFor(t, state, defectBranch); !strings.Contains(line, "repair it before any other work") {
		t.Errorf("line does not ask for the conflict to be repaired: %q", line)
	}
	assertHandedOver(t, state, 517, defectBranch2, mainCheck)
}
