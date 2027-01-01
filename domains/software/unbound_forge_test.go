package software

import (
	"context"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// EB-011: "nothing is configured" and "an instance is configured but has no
// token" are fixed by different things, so a result says which one it is.

// unboundMessage is what a result says when nothing is configured.
const unboundMessage = "no version control instance is bound"

// forgeReaders are the capabilities that refuse to act without a forge. The
// verifiers also settle their criterion inconclusive.
var forgeReaders = []struct {
	id       capability.CapabilityID
	verifier bool
}{
	{CapPRsReviewed, true},
	{capStreamPR, true},
	{capCIGreen, true},
	{capPathsDeclared, true},
	{"software.observe.fetch_commits", false},
	{"software.observe.fetch_prs", false},
	{capMarkReady, false},
	{CapPostReview, false},
	{CapJudgeDiff, false},
}

// actUnbound runs one capability against an adapter that cannot act and checks
// what holds in both cases: a failure, and for a verifier an inconclusive one.
func actUnbound(t *testing.T, vc versioncontrol.VersionControlAdapter, id capability.CapabilityID, verifier bool) environment.ActionResult {
	t.Helper()
	var env environment.Environment = &gitEnv{id: EnvGit, vc: vc}
	a := environment.Action{CapabilityID: id}
	// judge_diff belongs to the coding agent's environment, and reaches the
	// forge only once it has its params and an agent to hand the diff to.
	if id == CapJudgeDiff {
		env = &cliEnv{cli: &recordingCLI{name: "claude_code"}, vc: vc}
		a.Params = map[string]any{"branch": "feature", "head_sha": "abc123", "workdir": t.TempDir()}
	}
	res, err := env.Act(context.Background(), a)
	if err != nil {
		t.Fatalf("act %s: %v", id, err)
	}
	if res.Success {
		t.Errorf("reported success with no forge to ask")
	}
	if verifier {
		assertVerdict(t, res, id, objective.CriterionInconclusive, string(objective.ReasonVerifierError))
	}
	return res
}

func TestUnconfiguredForgeSaysNoInstanceIsBound(t *testing.T) {
	adapters := []struct {
		name string
		vc   versioncontrol.VersionControlAdapter
	}{
		{"nil adapter", nil},
		{"noop adapter", versioncontrol.NewNoOp()},
	}
	for _, a := range adapters {
		for _, c := range forgeReaders {
			t.Run(a.name+"/"+string(c.id), func(t *testing.T) {
				res := actUnbound(t, a.vc, c.id, c.verifier)
				if want := string(c.id) + ": " + unboundMessage; res.Error != want {
					t.Errorf("error = %q, want %q", res.Error, want)
				}
			})
		}
	}
}

func TestTokenlessForgeSaysItIsConfiguredWithoutAToken(t *testing.T) {
	for _, c := range forgeReaders {
		t.Run(string(c.id), func(t *testing.T) {
			res := actUnbound(t, versioncontrol.NewGitHub("", "acme/api"), c.id, c.verifier)
			if prefix := string(c.id) + ": "; !strings.HasPrefix(res.Error, prefix) {
				t.Errorf("error %q does not start with %q", res.Error, prefix)
			}
			msg := strings.ToLower(res.Error)
			if !strings.Contains(msg, "configured") || !strings.Contains(msg, "no token") {
				t.Errorf("error %q does not say the instance is configured and has no token", res.Error)
			}
		})
	}
}
