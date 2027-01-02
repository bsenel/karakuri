package software

import (
	"errors"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools/cliagent"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// EB-029: judge_diff and post_review say, in a field of the result, that they
// refused because the head moved, and say it for nothing else.

const movedLater = "package lib\n\n// Pushed late.\nfunc Two() int { return 2 }\n"

func wantHeadMoved(t *testing.T, res environment.ActionResult, want bool) {
	t.Helper()
	if res.Success {
		t.Error("Success = true, want a refusal")
	}
	if res.HeadMoved != want {
		t.Errorf("HeadMoved = %v, want %v (error %q)", res.HeadMoved, want, res.Error)
	}
}

func TestJudgeDiffSaysTheHeadMovedBeforeItsRuns(t *testing.T) {
	p := newJudgePack(t)
	listed := p.tip
	p.push(t, movedLater)

	res, err := p.run(map[string]any{"head_sha": listed})
	p.refused(t, res, err, 0, listed, p.tip)
	wantHeadMoved(t, res, true)
}

func TestJudgeDiffSaysTheHeadMovedUnderTheAgent(t *testing.T) {
	p := newJudgePack(t)
	p.judge.during = func() { p.push(t, movedLater) }

	res, err := p.run(nil)
	p.refused(t, res, err, 1, p.tip)
	wantHeadMoved(t, res, true)
}

func TestJudgeDiffSaysNoMovedHeadForAnotherRefusal(t *testing.T) {
	t.Run("no pull request", func(t *testing.T) {
		p := newJudgePack(t)
		p.forge.prs = nil
		res, err := p.run(nil)
		p.refused(t, res, err, 0, "no open pull request")
		wantHeadMoved(t, res, false)
	})
	t.Run("the pull request is closed under the agent", func(t *testing.T) {
		p := newJudgePack(t)
		p.judge.during = func() { p.forge.prs = nil }
		res, err := p.run(nil)
		p.refused(t, res, err, 1, "no open pull request")
		wantHeadMoved(t, res, false)
	})
	t.Run("the agent fails", func(t *testing.T) {
		p := newJudgePack(t)
		p.judge.fail = func(cliagent.DelegateInput) error { return errors.New("the judge gave out") }
		res, err := p.run(nil)
		p.refused(t, res, err, 1, "the judge gave out")
		wantHeadMoved(t, res, false)
	})
}

// staleHead is a full commit SHA that no test pull request heads.
const staleHead = "0123456789abcdef0123456789abcdef01234567"

func TestPostReviewSaysTheHeadMoved(t *testing.T) {
	forge := &fakeForge{prs: []versioncontrol.PRSummary{draftPR("body")}}
	res := actPostReview(t, forge, map[string]any{"branch": streamBranch, "body": reviewBody, "head_sha": staleHead})
	wantHeadMoved(t, res, true)
}

// Only a full commit SHA names a head that can have moved: a shortened or
// mistyped one is a plan's mistake (EB-029).
func TestPostReviewSaysNoMovedHeadForAMalformedSHA(t *testing.T) {
	for _, sha := range []string{"0ld5ha", staleHead[:7], staleHead[:39], staleHead + "0", "g" + staleHead[1:]} {
		forge := &fakeForge{prs: []versioncontrol.PRSummary{draftPR("body")}}
		res := actPostReview(t, forge, map[string]any{"branch": streamBranch, "body": reviewBody, "head_sha": sha})
		wantHeadMoved(t, res, false)
	}
}

func TestPostReviewSaysNoMovedHeadForAnotherRefusal(t *testing.T) {
	for _, tc := range []struct {
		name  string
		forge *fakeForge
	}{
		{"no pull request", &fakeForge{}},
		{"the forge refuses the review", &fakeForge{
			prs:           []versioncontrol.PRSummary{draftPR("body")},
			postReviewErr: errors.New("fake_forge: 422"),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := actPostReview(t, tc.forge, map[string]any{"branch": streamBranch, "body": reviewBody, "head_sha": reviewedHead})
			wantHeadMoved(t, res, false)
		})
	}
}
