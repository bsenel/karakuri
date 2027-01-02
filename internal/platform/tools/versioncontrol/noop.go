package versioncontrol

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

type NoOp struct{}

func NewNoOp() *NoOp { return &NoOp{} }

func (n *NoOp) Name() string { return "noop" }

func (n *NoOp) Active() bool { return false }

func (n *NoOp) CreatePR(ctx context.Context, pr PullRequest) (string, error) {
	slog.WarnContext(ctx, "VersionControlAdapter not configured: PR creation skipped", "title", pr.Title)
	return "", nil
}

func (n *NoOp) ListPRs(_ context.Context, _ string, _ time.Time) ([]PRSummary, error) {
	return nil, nil
}

func (n *NoOp) GetCommits(_ context.Context, _ string, _ time.Time) ([]Commit, error) {
	return nil, nil
}

func (n *NoOp) ListPRsFrom(_ context.Context, _, _ string) ([]PRSummary, error) {
	return nil, fmt.Errorf("noop: pull requests from a branch: %w", ErrUnsupported)
}

func (n *NoOp) ListChecks(_ context.Context, _, _ string) ([]CheckRun, error) {
	return nil, fmt.Errorf("noop: checks: %w", ErrUnsupported)
}

func (n *NoOp) ChangedFiles(_ context.Context, _, _ string) ([]string, error) {
	return nil, fmt.Errorf("noop: changed files: %w", ErrUnsupported)
}

func (n *NoOp) ListBranches(_ context.Context, _, _ string) ([]Branch, error) {
	return nil, fmt.Errorf("noop: branches: %w", ErrUnsupported)
}

func (n *NoOp) MarkReady(_ context.Context, _, _ string) error {
	return fmt.Errorf("noop: mark ready: %w", ErrUnsupported)
}

func (n *NoOp) CompareCommits(_ context.Context, _, _, _ string) ([]Commit, error) {
	return nil, fmt.Errorf("noop: compare commits: %w", ErrUnsupported)
}

func (n *NoOp) ListMergedPRs(_ context.Context, _ string, _ int) ([]PRSummary, error) {
	return nil, fmt.Errorf("noop: merged pull requests: %w", ErrUnsupported)
}

func (n *NoOp) ListClosedPRs(_ context.Context, _ string, _ int) ([]PRSummary, error) {
	return nil, fmt.Errorf("noop: closed pull requests: %w", ErrUnsupported)
}

func (n *NoOp) EditPRBody(_ context.Context, _, _, _ string) error {
	return fmt.Errorf("noop: edit pull request body: %w", ErrUnsupported)
}

func (n *NoOp) MergeState(_ context.Context, _, _ string) (string, error) {
	return "", fmt.Errorf("noop: merge state: %w", ErrUnsupported)
}

func (n *NoOp) BranchProtected(_ context.Context, _, _ string) (bool, error) {
	return false, fmt.Errorf("noop: branch protection: %w", ErrUnsupported)
}

func (n *NoOp) HasPullRequestForHead(_ context.Context, _, _ string) (bool, error) {
	return false, fmt.Errorf("noop: pull requests for head: %w", ErrUnsupported)
}

func (n *NoOp) FileAt(_ context.Context, _, _, _ string) (string, error) {
	return "", fmt.Errorf("noop: file at ref: %w", ErrUnsupported)
}

func (n *NoOp) ListPullRequestComments(_ context.Context, _ string, _ int) ([]PullRequestComment, error) {
	return nil, fmt.Errorf("noop: pull request comments: %w", ErrUnsupported)
}
