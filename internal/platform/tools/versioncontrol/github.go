package versioncontrol

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// GitHub is a VersionControlAdapter backed by the GitHub REST API.
// It depends only on net/http; no SDK.
type GitHub struct {
	token  string
	repo   string // "owner/name" — used when caller does not pass an explicit repo
	client *http.Client

	// ownAuthors holds the logins, lower-cased, whose pull requests are the
	// deployment's own writing. GitHub logins are case-insensitive.
	ownAuthors map[string]bool
}

// NewGitHub builds the adapter. ownAuthors names the logins this deployment
// opens pull requests as — its bot account, its operator, dependabot — and may
// be empty, in which case no pull request is marked as the deployment's own.
func NewGitHub(token, defaultRepo string, ownAuthors ...string) *GitHub {
	own := make(map[string]bool, len(ownAuthors))
	for _, a := range ownAuthors {
		if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
			own[a] = true
		}
	}
	return &GitHub{
		token:      token,
		repo:       defaultRepo,
		client:     &http.Client{Timeout: 30 * time.Second},
		ownAuthors: own,
	}
}

func (g *GitHub) Name() string { return "github" }

func (g *GitHub) Active() bool { return g.token != "" }

func (g *GitHub) CreatePR(ctx context.Context, pr PullRequest) (string, error) {
	repo := g.repo
	if repo == "" {
		return "", fmt.Errorf("github: no repo configured")
	}
	body := map[string]string{
		"title": pr.Title,
		"body":  pr.Body,
		"head":  pr.HeadBranch,
		"base":  pr.BaseBranch,
	}
	var resp struct {
		HTMLURL string `json:"html_url"`
		Message string `json:"message"`
	}
	if err := g.do(ctx, "POST", fmt.Sprintf("/repos/%s/pulls", repo), body, &resp); err != nil {
		return "", err
	}
	if resp.HTMLURL == "" {
		return "", fmt.Errorf("github: PR create failed: %s", resp.Message)
	}
	return resp.HTMLURL, nil
}

func (g *GitHub) ListPRs(ctx context.Context, repo string, since time.Time) ([]PRSummary, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	// Every page: a pull request past the first one must not read as gone.
	raw, err := g.allPulls(ctx, repo, "open")
	if err != nil {
		return nil, err
	}
	out := make([]PRSummary, 0, len(raw))
	for _, r := range raw {
		if !since.IsZero() && r.UpdatedAt.Before(since) {
			continue
		}
		out = append(out, g.summary(ctx, repo, r))
	}
	return out, nil
}

// ListPRsFrom reads the whole history, every page, and no check run: one
// request per pull request ever opened would be too many.
func (g *GitHub) ListPRsFrom(ctx context.Context, repo, branchPrefix string) ([]PRSummary, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	raw, err := g.allPulls(ctx, repo, "all")
	if err != nil {
		return nil, fmt.Errorf("github: pull requests from %s: %w", branchPrefix, err)
	}
	var out []PRSummary
	for _, r := range raw {
		if strings.HasPrefix(r.Head.Ref, branchPrefix) {
			out = append(out, g.listed(r))
		}
	}
	return out, nil
}

// pullsMaxPages bounds a read of the pull requests, a hundred a page.
const pullsMaxPages = 100

// allPulls reads every page of the pull requests in state, newest first. They
// are sorted by creation, so a comment moves none between pages.
func (g *GitHub) allPulls(ctx context.Context, repo, state string) ([]ghPull, error) {
	var out []ghPull
	for page := 1; page <= pullsMaxPages; page++ {
		var raw []ghPull
		path := fmt.Sprintf("/repos/%s/pulls?state=%s&sort=created&direction=desc&per_page=100&page=%d", repo, state, page)
		if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
			return nil, err
		}
		out = append(out, raw...)
		if len(raw) < 100 {
			return out, nil
		}
	}
	return nil, fmt.Errorf("github: more than %d pages of %s pull requests", pullsMaxPages, state)
}

// ghPull is a pull request as GitHub's pulls endpoint lists it.
type ghPull struct {
	Number    int        `json:"number"`
	NodeID    string     `json:"node_id"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Draft     bool       `json:"draft"`
	HTMLURL   string     `json:"html_url"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	MergedAt  *time.Time `json:"merged_at"`
	Head      ghRef      `json:"head"`
	Base      ghRef      `json:"base"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

// ghRef is one end of a pull request. Repo is null when its repository is gone,
// as a deleted fork is.
type ghRef struct {
	Ref  string `json:"ref"`
	SHA  string `json:"sha"`
	Repo *struct {
		FullName string `json:"full_name"`
	} `json:"repo"`
}

// fromFork reports whether the head is in another repository than the base, by
// the two names in the API's own answer. A repository it does not name counts
// as another one.
func (r ghPull) fromFork() bool {
	return r.Head.Repo == nil || r.Base.Repo == nil || !strings.EqualFold(r.Head.Repo.FullName, r.Base.Repo.FullName)
}

// summary maps one listed pull request to a PRSummary, with the combined
// check state of its head.
func (g *GitHub) summary(ctx context.Context, repo string, r ghPull) PRSummary {
	s := g.listed(r)
	s.CheckState, s.FailingChecks = g.checkState(ctx, repo, r.Head.SHA)
	return s
}

// listed is what the list itself says of a pull request: no check state.
func (g *GitHub) listed(r ghPull) PRSummary {
	return PRSummary{
		ID: fmt.Sprintf("%d", r.Number), Title: r.Title, URL: r.HTMLURL,
		Number: r.Number, NodeID: r.NodeID, Body: r.Body, Draft: r.Draft,
		BaseBranch: r.Base.Ref,
		Author:     r.User.Login,
		OwnAuthor:  g.ownAuthors[strings.ToLower(r.User.Login)],
		HeadBranch: r.Head.Ref, HeadSHA: r.Head.SHA, FromFork: r.fromFork(),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// checkState reads the combined CI verdict for one commit.
//
// Deferred from Phase 22 and picked up in Phase 25, so that "what is currently
// broken" is evidence the pack can read rather than something an operator has
// to relay. Failures here are silent by design: a missing verdict is reported
// as an empty state, and degrading a list of open pull requests into an error
// because the checks endpoint was slow would lose the part that always works.
func (g *GitHub) checkState(ctx context.Context, repo, sha string) (string, []string) {
	if sha == "" {
		return "", nil
	}
	var raw struct {
		CheckRuns []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	if err := g.do(ctx, "GET", fmt.Sprintf("/repos/%s/commits/%s/check-runs?per_page=100", repo, sha), nil, &raw); err != nil {
		return "", nil
	}
	if len(raw.CheckRuns) == 0 {
		return "", nil
	}

	runs := make([]CheckRun, 0, len(raw.CheckRuns))
	for _, c := range raw.CheckRuns {
		runs = append(runs, CheckRun{ID: c.ID, Name: c.Name, Status: c.Status, Conclusion: c.Conclusion})
	}

	var failing []string
	pending := false
	for _, c := range LatestRuns(runs) {
		if c.Status != "completed" {
			pending = true
			continue
		}
		switch c.Conclusion {
		case "success", "neutral", "skipped":
			// Not a failure. "skipped" in particular is how a conditional job
			// reports not running, and counting it red would make every PR red.
		default:
			failing = append(failing, c.Name)
		}
	}
	switch {
	case len(failing) > 0:
		// Red wins over pending: a run still going cannot un-fail what already
		// failed, and waiting to say so delays the only actionable verdict.
		return "failure", failing
	case pending:
		return "pending", nil
	default:
		return "success", nil
	}
}

func (g *GitHub) GetCommits(ctx context.Context, repo string, since time.Time) ([]Commit, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	path := fmt.Sprintf("/repos/%s/commits?per_page=50", repo)
	if !since.IsZero() {
		path += "&since=" + since.UTC().Format(time.RFC3339)
	}
	var raw []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message string `json:"message"`
			Author  struct {
				Name string    `json:"name"`
				Date time.Time `json:"date"`
			} `json:"author"`
		} `json:"commit"`
	}
	if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Commit, 0, len(raw))
	for _, r := range raw {
		out = append(out, Commit{
			SHA:     r.SHA,
			Message: strings.SplitN(r.Commit.Message, "\n", 2)[0],
			Author:  r.Commit.Author.Name,
			Date:    r.Commit.Author.Date,
		})
	}
	return out, nil
}

// ListChecks reads the check runs on ref. Only check runs: a repository that
// reports CI through the older commit statuses has none, which a verifier
// reads as no data rather than as green.
func (g *GitHub) ListChecks(ctx context.Context, repo, ref string) ([]CheckRun, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	var raw struct {
		TotalCount int `json:"total_count"`
		CheckRuns  []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			HeadSHA    string `json:"head_sha"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	path := fmt.Sprintf("/repos/%s/commits/%s/check-runs?per_page=100", repo, url.PathEscape(ref))
	if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
		return nil, err
	}
	// A partial list could leave out the one failing check, so more than one
	// page is an error rather than a verdict over the first.
	if raw.TotalCount > len(raw.CheckRuns) {
		return nil, fmt.Errorf("github: checks: %d check runs on %s, more than one page", raw.TotalCount, ref)
	}
	out := make([]CheckRun, 0, len(raw.CheckRuns))
	for _, c := range raw.CheckRuns {
		out = append(out, CheckRun{ID: c.ID, Name: c.Name, HeadSHA: c.HeadSHA, Status: c.Status, Conclusion: c.Conclusion})
	}
	return out, nil
}

// changedFilesMaxPages is GitHub's own limit: the files endpoint lists at most
// 3000 files, a hundred a page.
const changedFilesMaxPages = 30

// ChangedFiles reads the paths a pull request's diff touches, every page.
func (g *GitHub) ChangedFiles(ctx context.Context, repo, prID string) ([]string, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	var out []string
	for page := 1; page <= changedFilesMaxPages; page++ {
		var raw []struct {
			Filename string `json:"filename"`
			// Set on a rename: the path the file left, which the diff touches
			// as much as the one it arrived at.
			PreviousFilename string `json:"previous_filename"`
		}
		path := fmt.Sprintf("/repos/%s/pulls/%s/files?per_page=100&page=%d", repo, url.PathEscape(prID), page)
		if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
			return nil, err
		}
		for _, f := range raw {
			out = append(out, f.Filename)
			if f.PreviousFilename != "" {
				out = append(out, f.PreviousFilename)
			}
		}
		if len(raw) < 100 {
			return out, nil
		}
	}
	return nil, fmt.Errorf("github: changed files: pull request %s touches more files than GitHub lists", prID)
}

// ListBranches reads the branches under prefix from the matching-refs
// endpoint, which answers with every match in one response.
func (g *GitHub) ListBranches(ctx context.Context, repo, prefix string) ([]Branch, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	var raw []struct {
		Ref    string `json:"ref"`
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	path := fmt.Sprintf("/repos/%s/git/matching-refs/heads/%s", repo, prefix)
	if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Branch, 0, len(raw))
	for _, r := range raw {
		out = append(out, Branch{Name: strings.TrimPrefix(r.Ref, "refs/heads/"), SHA: r.Object.SHA})
	}
	return out, nil
}

// markReadyMutation takes a draft out of draft. GitHub's REST API has no
// endpoint for it, so this one call goes through GraphQL.
const markReadyMutation = `mutation($id: ID!) {
  markPullRequestReadyForReview(input: {pullRequestId: $id}) {
    pullRequest { isDraft }
  }
}`

// MarkReady reads the pull request's node ID, then posts the GraphQL mutation
// that marks it ready for review.
func (g *GitHub) MarkReady(ctx context.Context, repo, prID string) error {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return fmt.Errorf("github: no repo configured")
	}
	var pr struct {
		NodeID string `json:"node_id"`
	}
	if err := g.do(ctx, "GET", fmt.Sprintf("/repos/%s/pulls/%s", repo, url.PathEscape(prID)), nil, &pr); err != nil {
		// Not %w: this read failed before the write, so its deadline must not
		// reach a caller as a cut write's (Phase 55 step 2).
		return fmt.Errorf("github: mark ready: %v", err)
	}
	if pr.NodeID == "" {
		return fmt.Errorf("github: mark ready: pull request %s has no node ID", prID)
	}
	body := map[string]any{
		"query":     markReadyMutation,
		"variables": map[string]string{"id": pr.NodeID},
	}
	var resp struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := g.do(ctx, "POST", "/graphql", body, &resp); err != nil {
		return fmt.Errorf("github: mark ready: %w", err)
	}
	// GraphQL answers most failures with a 200 and an errors array; reading
	// that as success would leave the pull request a draft unnoticed.
	if len(resp.Errors) > 0 {
		msgs := make([]string, 0, len(resp.Errors))
		for _, e := range resp.Errors {
			msgs = append(msgs, e.Message)
		}
		return fmt.Errorf("github: mark ready: pull request %s: %s", prID, strings.Join(msgs, "; "))
	}
	return nil
}

// PostReview posts one review that only comments: the event is always
// COMMENT, so it never approves and never requests changes. A commitID that is
// not empty is sent as commit_id, so the review stays on the commit it was made
// for; an empty one is left out and GitHub takes the current head. A non-2xx
// answer is an error, because a review the forge refused was not posted.
func (g *GitHub) PostReview(ctx context.Context, repo, prID, commitID, body string, comments []ReviewComment) error {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return fmt.Errorf("github: no repo configured")
	}
	type lineComment struct {
		Path string `json:"path"`
		Line int    `json:"line"`
		Body string `json:"body"`
	}
	review := struct {
		Event    string        `json:"event"`
		Body     string        `json:"body"`
		CommitID string        `json:"commit_id,omitempty"`
		Comments []lineComment `json:"comments,omitempty"`
	}{Event: "COMMENT", Body: body, CommitID: commitID}
	for _, c := range comments {
		review.Comments = append(review.Comments, lineComment(c))
	}
	path := fmt.Sprintf("/repos/%s/pulls/%s/reviews", repo, url.PathEscape(prID))
	if err := g.do(ctx, "POST", path, review, nil); err != nil {
		return fmt.Errorf("github: post review: %w", err)
	}
	return nil
}

// ReviewedCommits lists the commit id each review on a pull request was left
// at, so a caller can tell whether the current head was ever reviewed. It reads
// what ListReviews reads, so it shares its limit and its errors.
func (g *GitHub) ReviewedCommits(ctx context.Context, repo, prID string) ([]string, error) {
	reviews, err := g.ListReviews(ctx, repo, prID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(reviews))
	for _, r := range reviews {
		out = append(out, r.CommitID)
	}
	return out, nil
}

// reviewsMaxPages bounds the reading of one pull request's reviews, a hundred a
// page.
const reviewsMaxPages = 30

// ListReviews lists every review on a pull request, oldest first as GitHub
// lists them, with its state and the commit it was left at, every page. A list
// that does not end within reviewsMaxPages is an error, never a cut one: the
// newest reviews are the last. A non-2xx answer is an error too, since
// unreadable reviews are not "no reviews".
func (g *GitHub) ListReviews(ctx context.Context, repo, prID string) ([]Review, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	out := []Review{}
	for page := 1; page <= reviewsMaxPages; page++ {
		var raw []struct {
			State    string `json:"state"`
			CommitID string `json:"commit_id"`
		}
		path := fmt.Sprintf("/repos/%s/pulls/%s/reviews?per_page=100&page=%d", repo, url.PathEscape(prID), page)
		if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
			return nil, fmt.Errorf("github: list reviews: %w", err)
		}
		for _, r := range raw {
			out = append(out, Review{State: strings.ToLower(r.State), CommitID: r.CommitID})
		}
		if len(raw) < 100 {
			return out, nil
		}
	}
	return nil, fmt.Errorf("github: list reviews: pull request %s has more reviews than %d pages hold", prID, reviewsMaxPages)
}

// CompareCommits reads the commits on head since base over one compare call,
// oldest first as GitHub lists them. Without a page parameter GitHub lists at
// most 250 commits; a branch further ahead than that is cut there.
func (g *GitHub) CompareCommits(ctx context.Context, repo, base, head string) ([]Commit, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	var raw struct {
		Commits []struct {
			SHA    string `json:"sha"`
			Commit struct {
				Message string `json:"message"`
				Author  struct {
					Name string    `json:"name"`
					Date time.Time `json:"date"`
				} `json:"author"`
			} `json:"commit"`
		} `json:"commits"`
	}
	path := fmt.Sprintf("/repos/%s/compare/%s...%s", repo, refPath(base), refPath(head))
	if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
		return nil, fmt.Errorf("github: compare commits: %w", err)
	}
	out := make([]Commit, 0, len(raw.Commits))
	for _, r := range raw.Commits {
		out = append(out, Commit{
			SHA:     r.SHA,
			Message: strings.SplitN(r.Commit.Message, "\n", 2)[0],
			Author:  r.Commit.Author.Name,
			Date:    r.Commit.Author.Date,
		})
	}
	return out, nil
}

// refPath escapes a branch name for a URL path, keeping the slashes of
// 'karakuri/phase-44-step-03' as GitHub expects them.
func refPath(ref string) string {
	parts := strings.Split(ref, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// ListMergedPRs reads up to limit of the most recently merged pull requests,
// newest first. GitHub lists closed and merged together, so it reads one page
// of the most recently updated closed ones and keeps those with a merge time.
func (g *GitHub) ListMergedPRs(ctx context.Context, repo string, limit int) ([]PRSummary, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	var raw []ghPull
	path := fmt.Sprintf("/repos/%s/pulls?state=closed&sort=updated&direction=desc&per_page=50", repo)
	if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
		return nil, fmt.Errorf("github: merged pull requests: %w", err)
	}
	var merged []ghPull
	for _, r := range raw {
		if r.MergedAt != nil {
			merged = append(merged, r)
		}
	}
	// Updated is not merged: a comment moves an old pull request up the list.
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].MergedAt.After(*merged[j].MergedAt) })
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	out := make([]PRSummary, 0, len(merged))
	for _, r := range merged {
		out = append(out, g.summary(ctx, repo, r))
	}
	return out, nil
}

// ListClosedPRs reads up to limit of the most recently closed pull requests
// that were not merged, newest first. It reads the same page as ListMergedPRs
// and keeps the ones without a merge time.
func (g *GitHub) ListClosedPRs(ctx context.Context, repo string, limit int) ([]PRSummary, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return nil, fmt.Errorf("github: no repo configured")
	}
	var raw []ghPull
	path := fmt.Sprintf("/repos/%s/pulls?state=closed&sort=updated&direction=desc&per_page=50", repo)
	if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
		return nil, fmt.Errorf("github: closed pull requests: %w", err)
	}
	var closed []ghPull
	for _, r := range raw {
		if r.MergedAt == nil {
			closed = append(closed, r)
		}
	}
	sort.SliceStable(closed, func(i, j int) bool { return closed[i].UpdatedAt.After(closed[j].UpdatedAt) })
	if limit > 0 && len(closed) > limit {
		closed = closed[:limit]
	}
	out := make([]PRSummary, 0, len(closed))
	for _, r := range closed {
		out = append(out, g.summary(ctx, repo, r))
	}
	return out, nil
}

// EditPRBody replaces a pull request's description.
func (g *GitHub) EditPRBody(ctx context.Context, repo, prID, body string) error {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return fmt.Errorf("github: no repo configured")
	}
	path := fmt.Sprintf("/repos/%s/pulls/%s", repo, url.PathEscape(prID))
	if err := g.do(ctx, "PATCH", path, map[string]string{"body": body}, nil); err != nil {
		return fmt.Errorf("github: edit pull request body: %w", err)
	}
	return nil
}

// MergeState reads a pull request's mergeable and mergeable_state. GitHub
// computes mergeable in the background, so a null is "unknown" rather than
// clean; a "dirty" state is a conflict even before mergeable is filled in.
func (g *GitHub) MergeState(ctx context.Context, repo, prID string) (string, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return "", fmt.Errorf("github: no repo configured")
	}
	var pr struct {
		Mergeable      *bool  `json:"mergeable"`
		MergeableState string `json:"mergeable_state"`
	}
	path := fmt.Sprintf("/repos/%s/pulls/%s", repo, url.PathEscape(prID))
	if err := g.do(ctx, "GET", path, nil, &pr); err != nil {
		return "", fmt.Errorf("github: merge state: %w", err)
	}
	switch {
	case pr.MergeableState == "dirty", pr.Mergeable != nil && !*pr.Mergeable:
		return "conflicting", nil
	case pr.Mergeable != nil && *pr.Mergeable:
		return "clean", nil
	default:
		return "unknown", nil
	}
}

// BranchProtected reads the branch's own `protected` field with one GET of the
// branch. A failed read is an error and false, never a guess either way.
func (g *GitHub) BranchProtected(ctx context.Context, repo, branch string) (bool, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return false, fmt.Errorf("github: no repo configured")
	}
	var raw struct {
		Protected bool `json:"protected"`
	}
	path := fmt.Sprintf("/repos/%s/branches/%s", repo, refPath(branch))
	if err := g.do(ctx, "GET", path, nil, &raw); err != nil {
		return false, fmt.Errorf("github: branch protection: %w", err)
	}
	return raw.Protected, nil
}

// HasPullRequestForHead reports whether repo has, or ever had, a pull request
// in any state whose head is branch. GitHub's head filter takes owner:branch;
// a bare branch name is ignored and would list every pull request.
func (g *GitHub) HasPullRequestForHead(ctx context.Context, repo, branch string) (bool, error) {
	if repo == "" {
		repo = g.repo
	}
	owner, _, ok := strings.Cut(repo, "/")
	if !ok || owner == "" {
		return false, fmt.Errorf("github: pull requests for head: repo %q is not owner/name", repo)
	}
	q := url.Values{}
	q.Set("state", "all")
	q.Set("head", owner+":"+branch)
	q.Set("per_page", "1")
	var raw []ghPull
	if err := g.do(ctx, "GET", fmt.Sprintf("/repos/%s/pulls?%s", repo, q.Encode()), nil, &raw); err != nil {
		return false, fmt.Errorf("github: pull requests for head: %w", err)
	}
	return len(raw) > 0, nil
}

// FileAt reads one file's text at ref through the contents API. The API wraps
// the base64 payload at 60 columns, so the decoder drops the newlines first.
func (g *GitHub) FileAt(ctx context.Context, repo, ref, path string) (string, error) {
	if repo == "" {
		repo = g.repo
	}
	if repo == "" {
		return "", fmt.Errorf("github: no repo configured")
	}
	var raw struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	q := url.Values{}
	q.Set("ref", ref)
	if err := g.do(ctx, "GET", fmt.Sprintf("/repos/%s/contents/%s?%s", repo, refPath(path), q.Encode()), nil, &raw); err != nil {
		return "", fmt.Errorf("github: file at ref: %w", err)
	}
	if raw.Type != "file" || raw.Encoding != "base64" {
		return "", fmt.Errorf("github: file at ref: %s is not a base64 file (type %q, encoding %q)", path, raw.Type, raw.Encoding)
	}
	text, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(raw.Content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("github: file at ref: decode %s: %w", path, err)
	}
	return string(text), nil
}

func (g *GitHub) do(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.github.com"+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, readErr := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("github: %s %s -> %d: %s", method, path, resp.StatusCode, string(respBody))
	}
	// The status alone answers a call that wants nothing from the body.
	if out == nil {
		return nil
	}
	if readErr != nil {
		// %w: a deadline that cut a sent write's reply must reach the caller.
		return fmt.Errorf("github: %s %s -> %d: read reply: %w", method, path, resp.StatusCode, readErr)
	}
	// An empty body is an error here, not a zero value read as an answer.
	return json.Unmarshal(respBody, out)
}
