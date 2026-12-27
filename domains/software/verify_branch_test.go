package software

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
)

// EB-007: a verification that runs before its delivery branch is on origin
// ("git reset --hard origin/<branch>" exits 128) says nothing about the work.
// It settles inconclusive: not_run, names the branch and runs no command.

var verifyCommandCapabilities = []capability.CapabilityID{"software.verify.run_tests", "software.verify.lint"}

const absentBranch = "karakuri/eb-007-not-pushed"

// verifyBranch runs one verification capability. An empty workdir or branch is
// left out of the params, as a plan that names none leaves it.
func verifyBranch(t *testing.T, id capability.CapabilityID, workdir, branch, cmd string) environment.ActionResult {
	t.Helper()
	params := map[string]any{"cmd": cmd}
	if workdir != "" {
		params["workdir"] = workdir
	}
	if branch != "" {
		params["branch"] = branch
	}
	res, err := newTestVerifyEnv().Act(context.Background(), environment.Action{CapabilityID: id, Params: params})
	if err != nil {
		t.Fatalf("Act: %v", err)
	}
	return res
}

// markerCommand is a command that leaves a file behind, so a test can tell
// whether it was run.
func markerCommand(t *testing.T) (cmd, marker string) {
	t.Helper()
	marker = filepath.Join(t.TempDir(), "ran")
	return "touch '" + marker + "'", marker
}

// resettingCommand is the shape of the recorded failures: the branch is named
// only in the command.
func resettingCommand(branch, then string) string {
	return "git fetch -q origin && git reset -q --hard origin/" + branch + " && " + then
}

func ran(t *testing.T, marker string) bool {
	t.Helper()
	_, err := os.Stat(marker)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

func pushBranch(t *testing.T, clone, branch string) {
	t.Helper()
	gitIn(t, clone, "push", "-q", "origin", "HEAD:refs/heads/"+branch)
}

func requireNotPushed(t *testing.T, res environment.ActionResult, id capability.CapabilityID, branch, marker string) {
	t.Helper()
	requireInconclusive(t, res, objective.ReasonNotRun)
	if res.StateDelta["verifier"] != string(id) {
		t.Errorf("verifier = %v, want %s", res.StateDelta["verifier"], id)
	}
	if !strings.Contains(res.Error, "branch not pushed") || !strings.Contains(res.Error, branch) {
		t.Errorf("error should say 'branch not pushed' and name %q, got %q", branch, res.Error)
	}
	if ran(t, marker) {
		t.Error("the command ran against a branch that is not on origin")
	}
}

// (1, 2) params.branch: absent from origin, then pushed.
func TestVerifyWaitsForTheBranchInParamsToBePushed(t *testing.T) {
	for _, id := range verifyCommandCapabilities {
		t.Run(string(id), func(t *testing.T) {
			f := newSalvageFixture(t)
			cmd, marker := markerCommand(t)

			requireNotPushed(t, verifyBranch(t, id, f.clone, absentBranch, cmd), id, absentBranch, marker)

			pushBranch(t, f.clone, absentBranch)
			res := verifyBranch(t, id, f.clone, absentBranch, cmd)
			if !res.Success || !ran(t, marker) {
				t.Errorf("a pushed branch must run the command: Success=%v error %q StateDelta %v", res.Success, res.Error, res.StateDelta)
			}
		})
	}
}

// (3) The branch named only in the command: absent from origin.
func TestVerifyWaitsForTheBranchNamedInTheCommand(t *testing.T) {
	for _, id := range verifyCommandCapabilities {
		t.Run(string(id), func(t *testing.T) {
			f := newSalvageFixture(t)
			touch, marker := markerCommand(t)

			res := verifyBranch(t, id, f.clone, "", resettingCommand(absentBranch, touch))

			requireNotPushed(t, res, id, absentBranch, marker)
		})
	}
}

// (3) The branch named only in the command: pushed, so the command runs.
func TestVerifyRunsACommandNamingAPushedBranch(t *testing.T) {
	for _, id := range verifyCommandCapabilities {
		t.Run(string(id), func(t *testing.T) {
			f := newSalvageFixture(t)
			pushBranch(t, f.clone, absentBranch)
			touch, marker := markerCommand(t)

			res := verifyBranch(t, id, f.clone, "", resettingCommand(absentBranch, touch))

			if !res.Success || !ran(t, marker) {
				t.Errorf("a pushed branch must run the command: Success=%v error %q StateDelta %v", res.Success, res.Error, res.StateDelta)
			}
		})
	}
}

// (4) The check must never hide a red suite.
func TestVerifyOfAPushedBranchStillFails(t *testing.T) {
	for _, id := range verifyCommandCapabilities {
		t.Run(string(id), func(t *testing.T) {
			f := newSalvageFixture(t)
			for name, res := range map[string]environment.ActionResult{
				"params":  verifyBranch(t, id, f.clone, salvageItemBranch, "exit 1"),
				"command": verifyBranch(t, id, f.clone, "", resettingCommand(salvageItemBranch, "exit 1")),
			} {
				if res.Success || res.StateDelta["status"] != "exit_nonzero" || res.StateDelta["exit_code"] != 1 {
					t.Errorf("%s: want a plain exit 1 failure, got Success=%v StateDelta %v", name, res.Success, res.StateDelta)
				}
				if res.StateDelta["state"] == string(objective.CriterionInconclusive) {
					t.Errorf("%s: a red suite is inconclusive: %v", name, res.StateDelta)
				}
			}
		})
	}
}

// (5) Only the whole branch name counts: git's own ls-remote pattern matches a
// ref by its tail, so old/karakuri/x would answer for karakuri/x.
func TestVerifyDoesNotTakeAPartOfAPushedBranchName(t *testing.T) {
	const branch = "karakuri/x"
	for name, pushed := range map[string]string{
		"prefix of a pushed one": "karakuri/x-long",
		"suffix of a pushed one": "old/karakuri/x",
	} {
		for _, id := range verifyCommandCapabilities {
			t.Run(name+"/"+string(id), func(t *testing.T) {
				f := newSalvageFixture(t)
				pushBranch(t, f.clone, pushed)
				cmd, marker := markerCommand(t)

				requireNotPushed(t, verifyBranch(t, id, f.clone, branch, cmd), id, branch, marker)
			})
		}
	}
}

// (6) An origin that cannot be read is not an absent branch. The command
// decides as before, and the result says the check was blind.
func TestVerifyRunsTheCommandWhenOriginCannotBeRead(t *testing.T) {
	workdirs := map[string]func(t *testing.T) string{
		"not a git repository": func(t *testing.T) string {
			if _, err := exec.LookPath("git"); err != nil {
				t.Skip("git not installed")
			}
			isolateGit(t)
			dir := t.TempDir()
			t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
			return dir
		},
		"origin path does not exist": func(t *testing.T) string {
			f := newSalvageFixture(t)
			gitIn(t, f.clone, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
			return f.clone
		},
	}
	for name, workdir := range workdirs {
		for _, id := range verifyCommandCapabilities {
			t.Run(name+"/"+string(id), func(t *testing.T) {
				dir := workdir(t)
				touch, marker := markerCommand(t)

				pass := verifyBranch(t, id, dir, absentBranch, touch)
				if !pass.Success || !ran(t, marker) {
					t.Errorf("the command must run and pass: Success=%v error %q StateDelta %v", pass.Success, pass.Error, pass.StateDelta)
				}
				fail := verifyBranch(t, id, dir, absentBranch, "exit 1")
				if fail.Success || fail.StateDelta["exit_code"] != 1 {
					t.Errorf("exit 1 must stay a failure: Success=%v StateDelta %v", fail.Success, fail.StateDelta)
				}
				for _, res := range []environment.ActionResult{pass, fail} {
					if msg, _ := res.StateDelta["branch_check_error"].(string); msg == "" {
						t.Errorf("no branch_check_error says the check was blind: %v", res.StateDelta)
					}
					if strings.Contains(res.Error, "not pushed") {
						t.Errorf("an unreadable origin reported as an unpushed branch: %q", res.Error)
					}
					if res.StateDelta["state"] == string(objective.CriterionInconclusive) {
						t.Errorf("the exit code no longer decides: %v", res.StateDelta)
					}
				}
			})
		}
	}
}

// Which operands of a command name a branch that is taken from origin.
func TestOriginOperandsNamesTheBranchesACommandTakesFromOrigin(t *testing.T) {
	for cmd, want := range map[string][]string{
		"git reset -q --hard origin/karakuri/x && go test ./...": {"karakuri/x"},
		"(git checkout -q 'origin/karakuri/x'); make lint":       {"karakuri/x"},
		"git checkout -B work origin/karakuri/x~1":               {"karakuri/x"},
		"git reset --hard origin/$BRANCH":                        nil,
		"git reset --hard origin/$(cat name)":                    nil,
		"git reset --hard origin/`cat name`":                     nil,
		"git reset origin/karakuri/x":                            nil,
		"git log origin/karakuri/x":                              nil,
		"go test ./...":                                          nil,
	} {
		if got := originOperands(cmd); !slices.Equal(got, want) {
			t.Errorf("originOperands(%q) = %q, want %q", cmd, got, want)
		}
	}
}

// With params.repo set, params.branch belongs to that repository: only a branch
// the command takes from the workdir's origin is checked.
func TestVerifyChecksOnlyTheCommandBranchWhenARepoIsNamed(t *testing.T) {
	for _, id := range verifyCommandCapabilities {
		t.Run(string(id), func(t *testing.T) {
			f := newSalvageFixture(t)
			act := func(cmd string) environment.ActionResult {
				res, err := newTestVerifyEnv().Act(context.Background(), environment.Action{CapabilityID: id, Params: map[string]any{
					"workdir": f.clone, "repo": "acme/widgets", "branch": absentBranch, "cmd": cmd,
				}})
				if err != nil {
					t.Fatalf("Act: %v", err)
				}
				return res
			}
			touch, marker := markerCommand(t)
			if res := act(touch); !res.Success || !ran(t, marker) {
				t.Errorf("another repository's branch is not checked: error %q StateDelta %v", res.Error, res.StateDelta)
			}
			touch, marker = markerCommand(t)
			requireNotPushed(t, act(resettingCommand(absentBranch, touch)), id, absentBranch, marker)
		})
	}
}

// (7) An action that names no branch runs as before.
func TestVerifyWithoutABranchIsUnchanged(t *testing.T) {
	for _, id := range verifyCommandCapabilities {
		t.Run(string(id), func(t *testing.T) {
			f := newSalvageFixture(t)
			for name, dir := range map[string]string{"in a clone": f.clone, "no workdir": ""} {
				touch, marker := markerCommand(t)
				res := verifyBranch(t, id, dir, "", touch)
				if !res.Success || !ran(t, marker) {
					t.Errorf("%s: the command must run: error %q StateDelta %v", name, res.Error, res.StateDelta)
				}
				if got, ok := res.StateDelta["branch_check_error"]; ok {
					t.Errorf("%s: no branch named, yet branch_check_error = %v", name, got)
				}
			}
		})
	}
}
