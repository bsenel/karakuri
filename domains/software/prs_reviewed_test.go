package software

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// EB-016: the review stream's "reviewed" criterion is settled by a
// deterministic verifier that applies the rules of prs_without_review: only
// stream branches, drafts skipped, reviewed at the head and not merely reviewed.

const capPRsReviewed capability.CapabilityID = CapPRsReviewed

// reviewedForge is a fakeForge whose reviews are a table of pull request id to
// the commits reviewed, and which records the repo each read was asked for.
type reviewedForge struct {
	fakeForge
	reviewed    map[string][]string
	reviewedErr error

	listRepos, reviewRepos []string
}

func (f *reviewedForge) ListPRs(ctx context.Context, repo string, since time.Time) ([]versioncontrol.PRSummary, error) {
	f.listRepos = append(f.listRepos, repo)
	return f.fakeForge.ListPRs(ctx, repo, since)
}

func (f *reviewedForge) ReviewedCommits(_ context.Context, repo, prID string) ([]string, error) {
	f.reviewRepos = append(f.reviewRepos, repo)
	if f.reviewedErr != nil {
		return nil, f.reviewedErr
	}
	return f.reviewed[prID], nil
}

func readyStreamPR(id, head string) versioncontrol.PRSummary {
	pr := streamPR(passStart, passStart)
	pr.ID, pr.HeadSHA = id, head
	pr.URL = "https://example.invalid/pull/" + id
	return pr
}

func TestPRsReviewedVerifier(t *testing.T) {
	draft := readyStreamPR("202", "d1")
	draft.Draft = true
	offStream := readyStreamPR("203", "e1")
	offStream.HeadBranch = "feature/not-a-stream"

	for _, tc := range []struct {
		name       string
		forge      *reviewedForge
		wantState  objective.CriterionState
		wantReason string
		wantNamed  []string
	}{
		{"no open pull request", &reviewedForge{}, objective.CriterionMet, "", nil},
		{"reviewed at its head", &reviewedForge{
			fakeForge: fakeForge{prs: []versioncontrol.PRSummary{readyStreamPR("201", "c2")}},
			reviewed:  map[string][]string{"201": {"c2"}},
		}, objective.CriterionMet, "", nil},
		{"reviewed only at an older commit", &reviewedForge{
			fakeForge: fakeForge{prs: []versioncontrol.PRSummary{readyStreamPR("201", "c2")}},
			reviewed:  map[string][]string{"201": {"c1"}},
		}, objective.CriterionNotMet, "", []string{"201", "c2"}},
		{"a draft and a non-stream branch need no review", &reviewedForge{
			fakeForge: fakeForge{prs: []versioncontrol.PRSummary{draft, offStream}},
		}, objective.CriterionMet, "", nil},
		{"the reviews cannot be read", &reviewedForge{
			fakeForge:   fakeForge{prs: []versioncontrol.PRSummary{readyStreamPR("201", "c2")}},
			reviewedErr: errors.New("boom"),
		}, objective.CriterionInconclusive, "verifier_error", nil},
		{"the pull requests are unsupported", &reviewedForge{
			fakeForge: fakeForge{prsErr: versioncontrol.ErrUnsupported},
		}, objective.CriterionInconclusive, "unsupported", nil},
		{"the pull requests cannot be listed", &reviewedForge{
			fakeForge: fakeForge{prsErr: errors.New("boom")},
		}, objective.CriterionInconclusive, "verifier_error", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// No params.branch: the verifier reads every open pull request.
			res := actVerifier(t, tc.forge, capPRsReviewed, nil)
			assertVerdict(t, res, capPRsReviewed, tc.wantState, tc.wantReason)
			if strings.Contains(res.Error, "needs the stream's branch") {
				t.Errorf("error = %q: prs_reviewed takes no params.branch", res.Error)
			}
			for _, want := range tc.wantNamed {
				if !strings.Contains(res.Error, want) {
					t.Errorf("error %q does not name %q", res.Error, want)
				}
			}
			if tc.wantState == objective.CriterionNotMet {
				listed, ok := res.StateDelta["prs_without_review"]
				if !ok {
					t.Fatalf("state delta has no prs_without_review: %v", res.StateDelta)
				}
				for _, want := range tc.wantNamed {
					if !strings.Contains(fmt.Sprint(listed), want) {
						t.Errorf("prs_without_review %v does not name %q", listed, want)
					}
				}
			}
		})
	}
}

func TestPRsReviewedVerifierWithNoForgeIsInconclusive(t *testing.T) {
	res := actVerifier(t, nil, capPRsReviewed, nil)
	assertVerdict(t, res, capPRsReviewed, objective.CriterionInconclusive, "verifier_error")
}

func TestPRsReviewedVerifierPassesParamsRepoToTheForge(t *testing.T) {
	f := &reviewedForge{
		fakeForge: fakeForge{prs: []versioncontrol.PRSummary{readyStreamPR("201", "c2")}},
		reviewed:  map[string][]string{"201": {"c2"}},
	}
	res := actVerifier(t, f, capPRsReviewed, map[string]any{"repo": "other/repo"})
	assertVerdict(t, res, capPRsReviewed, objective.CriterionMet, "")
	if len(f.listRepos) == 0 || f.listRepos[0] != "other/repo" {
		t.Errorf("ListPRs asked for repos %v, want other/repo", f.listRepos)
	}
	if len(f.reviewRepos) == 0 || f.reviewRepos[0] != "other/repo" {
		t.Errorf("ReviewedCommits asked for repos %v, want other/repo", f.reviewRepos)
	}
}

func TestPRsReviewedIsRegisteredAndServedByTheGitEnvironment(t *testing.T) {
	c := registeredCapability(t, capPRsReviewed)
	if !c.Verifiable {
		t.Error("software.verify.prs_reviewed is not Verifiable, so no criterion may name it")
	}
	for _, f := range (&Pack{}).EnvironmentFactories() {
		if f.EnvID != EnvGit {
			continue
		}
		for _, id := range f.Serves {
			if id == capPRsReviewed {
				return
			}
		}
	}
	t.Error("the git environment factory does not serve software.verify.prs_reviewed")
}
