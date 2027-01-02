package software

// Phase 40 step 11: a review that builds and runs the branch.
//
// The reviewer is its own agent, so it is never the context that wrote the
// change. What it may do is written into the agent's bounds and the template's
// limits (ADR 015), not into a second gate: build, test, lint, run a command
// in its worktree, hand the diff to one read-only agent through judge_diff
// (EB-018), and post one review. Every capability that pushes or changes the
// repository is held to an empty limit, which no value satisfies.

import (
	"strings"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/objective"
)

const (
	pullRequestReviewTemplateID = "software.objective.pull_request_review"
	pullRequestReviewAgentID    = "software.agent.pr_reviewer"
	// reviewsPerPass is how many reviews one pass may post before what still
	// waits is the next pass's work and not a failure (EB-029).
	reviewsPerPass = 3
)

// reviewShellCommands are the only commands the reviewer's shell may run:
// build, test, lint and the checks, each exactly. None pushes, commits,
// switches branch or reaches the network, and no pattern carries a wildcard,
// which would also admit `go test ./... ; git push`.
var reviewShellCommands = []string{
	"go build ./...", "go test ./...", "go vet ./...", "gofmt -l .",
	"make build", "make test", "make lint",
	"scripts/check_langchaingo_imports.sh",
	// A binary the pull request changes, each exactly: a wildcard here would
	// also admit `go run ./cmd/krk x; git push`.
	"go run ./cmd/krk bogus", "go run ./cmd/krk --help",
}

// reviewRefusedCapabilities push or change the repository. A limit with no
// pattern admits no value, and an action that leaves the parameter out
// violates it as well.
var reviewRefusedCapabilities = []capability.CapabilityID{
	"software.act.write_code",
	"software.act.write_test",
	"software.act.delegate_to_cli",
	"software.act.create_pr",
	CapMarkReady,
}

func pullRequestReviewAgent() agent.Definition {
	return agent.Definition{
		ID:     pullRequestReviewAgentID,
		Name:   "Pull Request Reviewer",
		Domain: "software",
		Capabilities: []capability.CapabilityID{
			"software.verify.run_tests", "software.verify.lint", "software.act.shell_exec", CapPostReview,
			CapJudgeDiff,
		},
		ReasoningStrategy: agent.ReasoningReflexion,
		Authority: agent.AuthorityBounds{
			MaxAutonomousActions: 10,
			// The owner's decision of 2026-12-25 (EB-018): the reviewer may hand a
			// diff to one read-only agent through judge_diff, and nothing else;
			// the coding capabilities stay refused below.
			CanDelegate:         true,
			CanModifyObjective:  false,
			ConfidenceThreshold: 0.8,
			ActionLimits:        reviewActionLimits(),
		},
		Memory: agent.MemoryConfig{SemanticEnabled: true},
	}
}

func reviewActionLimits() []agent.ActionLimit {
	limits := []agent.ActionLimit{
		{Capability: "software.act.shell_exec", Parameter: "cmd", Patterns: append([]string{}, reviewShellCommands...)},
	}
	for _, id := range reviewRefusedCapabilities {
		limits = append(limits,
			agent.ActionLimit{Capability: id, Parameter: "branch"},
			// A tool list is where a coding action holds a merge tool; an
			// empty limit admits no value, so no list and no tool in one.
			agent.ActionLimit{Capability: id, Parameter: "allowed_tools"})
	}
	return limits
}

func pullRequestReviewTemplate() objective.Template {
	noMerge := objective.Constraint{ID: "no-merge", Description: "A human merges; this objective never merges a pull request or pushes to main", Hard: true, Expression: "no_merge"}
	// Names the observation that wakes the pass, because a planner that is not
	// told where the unreviewed pull requests are has nothing to review.
	unreviewed := objective.Constraint{ID: "prs-without-review", Description: "Review the pull requests listed in the git observation's prs_without_review (their head has no review): plan one software.act.judge_diff for each listed pull request, " +
		"with params.branch and params.head_sha copied from the listing; " +
		"plan one software.act.post_review instead, with the same two params and params.body left out, only when judge_diff cannot be used: " +
		"there is no active coding agent that enforces the tool list, or the pull request changes that agent's settings; " +
		"one of the two for each pull request, never both. Either action makes the runs itself: it builds the branch and runs the tests of the packages it touches; " +
		"when prs_without_review_error is set the list could not be read, so say that and review nothing rather than treat it as empty", Hard: true, Expression: "prs_without_review"}
	return objective.Template{
		ID:     pullRequestReviewTemplateID,
		Title:  "Review a pull request by building and running it",
		Domain: "software",
		// It posts a comment and changes nothing.
		Risk:            objective.RiskRoutine,
		SuggestedAgents: []agent.Definition{{ID: pullRequestReviewAgentID}},
		Description: "Review each open pull request listed as unreviewed with one comment review: " +
			"plan one software.act.judge_diff for it, with params.branch and params.head_sha copied from the listing. " +
			"The action checks out the branch in a worktree, builds it, runs the tests of the packages it touches, " +
			"has one read-only coding agent judge the diff, and posts that verdict with the results. " +
			"Plan software.act.post_review instead, with the same two params and params.body left out, " +
			"only when judge_diff cannot be used: there is no active coding agent that enforces the tool list, " +
			"or the pull request changes that agent's settings. It writes the review from the results alone. " +
			"One of the two for each pull request, never both. " +
			"The review states what it ran and what it did not, with the result of each. " +
			"It lists what it cannot verify: a dependency that is not installed, a web page it cannot render, " +
			"and anything where a decision or a proposal is wanted rather than a fact. " +
			"On a forge where author and reviewer are one account the review is a comment review; approval stays the owner's merge. " +
			"The reviewer may push nothing: no commit, no branch, no pull request, no ready mark, and no merge.",
		SuccessCriteria: []objective.Criterion{
			progress("states-ran", "The review says what it ran and what it did not, and lists what it cannot verify", 1.0),
		},
		Constraints:  []objective.Constraint{noMerge, unreviewed, reviewLimitsConstraint()},
		ActionLimits: reviewActionLimits(),
		PassAllowance: &objective.PassAllowance{
			Verifier:     CapPRsReviewed,
			Capabilities: []capability.CapabilityID{CapJudgeDiff, CapPostReview},
			Limit:        reviewsPerPass,
		},
	}
}

// reviewLimitsConstraint tells the planner what reviewActionLimits admits. The
// planner reads the objective's constraints, not its limits, and one action
// outside them refuses the whole plan (EB-021).
func reviewLimitsConstraint() objective.Constraint {
	refused := make([]string, len(reviewRefusedCapabilities))
	for i, id := range reviewRefusedCapabilities {
		refused[i] = string(id)
	}
	return objective.Constraint{
		ID: "action-limits",
		Description: "software.act.shell_exec runs only these commands, each exactly as written, with nothing added: `" +
			strings.Join(reviewShellCommands, "`, `") + "`. These capabilities are refused and are not planned at all: " +
			strings.Join(refused, ", ") + ". One action outside these limits refuses the whole plan. " +
			"A query to the forge is not a shell_exec command.",
		Hard: true,
	}
}
