package versioncontrol

import (
	"context"
	"errors"
	"time"
)

// ErrUnsupported is what an adapter returns, wrapped with its own name, for a
// read its forge does not offer, never an empty result (AGENTS.md rule 10).
var ErrUnsupported = errors.New("read not supported by this version control adapter")

type PullRequest struct {
	Title        string
	Body         string
	HeadBranch   string
	BaseBranch   string
	WorktreePath string
}

type PRSummary struct {
	ID    string
	Title string
	URL   string

	// Number is the forge's pull request number; ID is the same number as text.
	Number int
	// Body is the description, where a delivery pull request keeps the
	// checklist of its group's steps.
	Body string
	// BaseBranch is the branch the pull request merges into: main, or the head
	// of an earlier group it is stacked on.
	BaseBranch string
	// Draft reports whether the pull request is still a draft, not yet ready
	// for review.
	Draft bool
	// NodeID is the forge's global ID, which GitHub's GraphQL API needs where
	// its REST API has no endpoint, as for marking a draft ready.
	NodeID string

	// CheckState is the combined CI verdict on the pull request's head:
	// "success", "failure", "pending", or "" when the adapter could not tell.
	//
	// It travels on the summary rather than behind a second call because
	// "what is currently broken" is the question a list of open pull requests
	// is usually being asked, and an adapter that has the answer should not
	// make the caller fan out N requests to reassemble it.
	CheckState string
	// FailingChecks names the checks that are red, so a proposal can say what
	// is broken rather than that something is.
	FailingChecks []string

	// Author is the login that opened the pull request.
	Author string
	// OwnAuthor reports whether Author is one of the logins the operator
	// configured as this deployment's own (`own_authors` on the instance).
	// The title and body of such a pull request were written by the
	// deployment or its operator, not by a stranger. False when no list is
	// configured, so every pull request counts as somebody else's writing.
	OwnAuthor bool

	// HeadBranch and HeadSHA name the branch the pull request is opened from
	// and the commit at its tip.
	HeadBranch string
	HeadSHA    string
	// FromFork reports that the head is not in the repository the pull request
	// merges into: it is in a fork, or in a repository that no longer exists.
	// HeadBranch then names a branch of that other repository, not of this one.
	FromFork bool
	// CreatedAt and UpdatedAt say whether the pull request was opened or
	// updated within a pass.
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CheckRun is one CI check as the forge reports it. HeadSHA is the commit it
// ran on, which may be older than the pull request's head.
type CheckRun struct {
	// ID is the forge's run ID. It grows with each run, so of two runs of one
	// check on one commit the higher ID is the later, the one that counts.
	ID      int64
	Name    string
	HeadSHA string
	// Status is "queued", "in_progress" or "completed".
	Status string
	// Conclusion is set once Status is "completed": "success", "failure",
	// "neutral", "skipped", "cancelled", "timed_out" or "action_required".
	Conclusion string
}

// LatestRuns keeps the latest run of each check by name. The forge lists every
// run on a commit, so a run that a newer one superseded, often cancelled when a
// pull request is edited, would otherwise speak for the check.
func LatestRuns(checks []CheckRun) []CheckRun {
	latest := make(map[string]int, len(checks))
	var order []string
	for i, c := range checks {
		j, seen := latest[c.Name]
		if !seen {
			order = append(order, c.Name)
		}
		if !seen || c.ID > checks[j].ID {
			latest[c.Name] = i
		}
	}
	out := make([]CheckRun, 0, len(order))
	for _, name := range order {
		out = append(out, checks[latest[name]])
	}
	return out
}

type Commit struct {
	SHA     string
	Message string
	Author  string
	Date    time.Time
}

// Branch is a branch on the forge and the commit at its tip.
type Branch struct {
	Name string
	SHA  string
}

type VersionControlAdapter interface {
	Name() string
	CreatePR(ctx context.Context, pr PullRequest) (prURL string, err error)
	ListPRs(ctx context.Context, repo string, since time.Time) ([]PRSummary, error)
	GetCommits(ctx context.Context, repo string, since time.Time) ([]Commit, error)
	// ListPRsFrom returns every pull request, in any state, whose head branch
	// starts with branchPrefix, never a cut list. CheckState and FailingChecks
	// are left empty. An adapter whose forge cannot returns an error wrapping
	// ErrUnsupported.
	ListPRsFrom(ctx context.Context, repo, branchPrefix string) ([]PRSummary, error)
	// ListChecks returns the check runs the forge holds for ref, a branch or a
	// commit SHA.
	ListChecks(ctx context.Context, repo, ref string) ([]CheckRun, error)
	// ChangedFiles returns the paths a pull request's diff touches.
	ChangedFiles(ctx context.Context, repo, prID string) ([]string, error)
	// ListBranches returns the branches whose name starts with prefix.
	ListBranches(ctx context.Context, repo, prefix string) ([]Branch, error)
	// MarkReady takes a draft pull request out of draft, ready for review. An
	// adapter whose forge cannot returns an error wrapping ErrUnsupported.
	MarkReady(ctx context.Context, repo, prID string) error
	// CompareCommits returns the commits on head that base does not have,
	// oldest first, each Message cut to its subject line.
	CompareCommits(ctx context.Context, repo, base, head string) ([]Commit, error)
	// ListMergedPRs returns up to limit of the repository's most recently
	// merged pull requests, newest first, with their head SHA and CheckState.
	// An adapter whose forge cannot returns an error wrapping ErrUnsupported.
	ListMergedPRs(ctx context.Context, repo string, limit int) ([]PRSummary, error)
	// ListClosedPRs returns up to limit of the repository's most recently
	// closed pull requests that were not merged, newest first. An adapter
	// whose forge cannot returns an error wrapping ErrUnsupported.
	ListClosedPRs(ctx context.Context, repo string, limit int) ([]PRSummary, error)
	// EditPRBody replaces a pull request's description with body. An adapter
	// whose forge cannot returns an error wrapping ErrUnsupported.
	EditPRBody(ctx context.Context, repo, prID, body string) error
	// MergeState says whether a pull request can be merged as it stands:
	// "clean", "conflicting", or "unknown" while the forge has not computed it
	// yet. An adapter whose forge cannot say returns an error wrapping
	// ErrUnsupported, never "" (AGENTS.md rule 10).
	MergeState(ctx context.Context, repo, prID string) (string, error)
	// BranchProtected reports whether the forge protects branch. An adapter
	// whose forge cannot say returns an error wrapping ErrUnsupported, never a
	// false, so a caller can tell "not protected" from "not known".
	BranchProtected(ctx context.Context, repo, branch string) (bool, error)
	// HasPullRequestForHead reports whether the forge has, or ever had, a pull
	// request in any state whose head is branch. An adapter whose backend
	// cannot say returns an error wrapping ErrUnsupported.
	HasPullRequestForHead(ctx context.Context, repo, branch string) (bool, error)
	// FileAt returns the text of the file at path as it is at ref, a branch,
	// a tag or a commit SHA. An adapter whose forge cannot returns an error
	// wrapping ErrUnsupported, never an empty string.
	FileAt(ctx context.Context, repo, ref, path string) (string, error)
	// PostReview posts one review of a pull request that only comments: it
	// never approves and never requests changes. An adapter whose forge
	// cannot returns an error wrapping ErrUnsupported. commitID is the commit
	// that was reviewed; when empty, the forge takes the current head.
	PostReview(ctx context.Context, repo, prID, commitID, body string, comments []ReviewComment) error
	// ReviewedCommits lists the commit id of every review on a pull request,
	// so a caller can tell whether its head was reviewed. An adapter whose
	// forge cannot returns an error wrapping ErrUnsupported, never an empty
	// list.
	ReviewedCommits(ctx context.Context, repo, prID string) ([]string, error)
	// ListReviews lists every review on a pull request, oldest first, each
	// with its state and the commit it was left at. An adapter whose forge
	// cannot returns an error wrapping ErrUnsupported, never an empty list.
	ListReviews(ctx context.Context, repo, prID string) ([]Review, error)
	// ListPullRequestComments reads every comment on a pull request, from the
	// conversation, the diff and the reviews, oldest first. An adapter whose
	// forge cannot returns an error wrapping ErrUnsupported, never an empty
	// list.
	ListPullRequestComments(ctx context.Context, repo string, number int) ([]PullRequestComment, error)
	Active() bool
}

// Review is one review of a pull request. State is lower case: "approved",
// "changes_requested", "commented", "dismissed" or "pending".
type Review struct {
	State    string
	CommitID string
}

// PullRequestComment is one thing somebody wrote on a pull request, as read
// back from the forge. ReviewComment is the posting side and is not reused.
type PullRequestComment struct {
	ID int64
	// Kind is issue_comment, review_comment or review.
	Kind string
	// Author is the login the forge reports, never a name parsed from Body.
	Author    string
	Body      string
	CreatedAt time.Time
	// Path and Line are set only for an inline review comment.
	Path string
	Line int
}

// ReviewComment is one comment on a line of a pull request's diff.
type ReviewComment struct {
	Path string
	Line int
	Body string
}
