package software

// EB-018: the pull request reviewer hands the judging of a diff to one
// read-only coding agent. This is the scaffolding its tests compile against;
// the action is not implemented yet and always fails.

import (
	"context"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// CapJudgeDiff has one read-only coding agent judge the diff of the open pull
// request on params.branch at params.head_sha, and posts its verdict.
const CapJudgeDiff capability.CapabilityID = "software.act.judge_diff"

// judgeDiffFile is the file, at the root of the review worktree, the diff
// against the merge base is written to for the agent to read.
const judgeDiffFile = ".karakuri-review.diff"

func (e *cliEnv) judgeDiff(context.Context, environment.Action) environment.ActionResult {
	return environment.ActionResult{Success: false, Error: string(CapJudgeDiff) + ": not implemented yet"}
}
