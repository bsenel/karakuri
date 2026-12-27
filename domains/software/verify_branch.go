package software

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
)

// verifyBranchReadTimeout bounds the read of origin's refs: a remote that
// hangs must not take the whole action's time before the command starts.
const verifyBranchReadTimeout = 30 * time.Second

// commandSeparator splits a shell command into its simple commands, near
// enough to find the operands of one git call.
var commandSeparator = regexp.MustCompile(`[;&|()<>\n]+`)

// unpushedBranch is the EB-007 check: a verification of a branch that is not on
// origin says nothing about the work, so held is true and res is what to report
// instead of running the command. An origin that cannot be read is not an
// absent branch (AGENTS.md rule 10): held is false and checkErr says why the
// check was blind. An action that names no branch, or no directory to read
// origin from, is not checked.
func (e *verifyEnv) unpushedBranch(ctx context.Context, id capability.CapabilityID, params map[string]any) (res environment.ActionResult, held bool, checkErr error) {
	branches := originOperands(asString(params, "cmd"))
	// With params.repo set, params.branch belongs to that repository, which
	// need not be the workdir's origin.
	if branch := asString(params, "branch"); branch != "" && asString(params, "repo") == "" {
		branches = append(branches, branch)
	}
	if len(branches) == 0 {
		return res, false, nil
	}
	dir, err := e.shell.resolveWorkdir(asString(params, "workdir"))
	// An error is the shell's to report. An empty dir is the server's own
	// working directory, whose origin nobody named.
	if err != nil || dir == "" {
		return res, false, nil
	}
	readCtx, cancel := context.WithTimeout(ctx, verifyBranchReadTimeout)
	defer cancel()
	refs, err := remoteRefs(readCtx, dir)
	if err != nil {
		return res, false, err
	}
	for _, branch := range branches {
		if _, pushed := refs[headsPrefix+branch]; pushed {
			continue
		}
		return verdict(string(id), objective.CriterionInconclusive, objective.ReasonNotRun,
			fmt.Sprintf("inconclusive: branch not pushed: %s; push it to origin before verifying", branch),
			environment.TrustOperator, map[string]any{"branch": branch}), true, nil
	}
	return res, false, nil
}

// originOperands lists the branches cmd takes from origin: each origin/<branch>
// operand of a "git reset --hard" or "git checkout". An operand holding a shell
// variable or substitution names nothing that can be looked up.
func originOperands(cmd string) []string {
	var branches []string
	for _, simple := range commandSeparator.Split(strings.ReplaceAll(cmd, "$(", "$"), -1) {
		words := strings.Fields(simple)
		for i := 0; i+1 < len(words); i++ {
			if words[i] != "git" {
				continue
			}
			sub, args := words[i+1], words[i+2:]
			if sub != "checkout" && (sub != "reset" || !slices.Contains(args, "--hard")) {
				continue
			}
			for _, arg := range args {
				name, ok := strings.CutPrefix(strings.Trim(arg, `"'`), "origin/")
				if !ok || strings.ContainsAny(name, "$`") {
					continue
				}
				// Cut a revision suffix (~1, ^, :path, @{1}); git allows none
				// of these characters in a branch name.
				if end := strings.IndexAny(name, "~^:{"); end >= 0 {
					name = strings.TrimSuffix(name[:end], "@")
				}
				if name != "" {
					branches = append(branches, name)
				}
			}
		}
	}
	return branches
}
