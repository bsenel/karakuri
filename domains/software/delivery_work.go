package software

// Whether delivery has work (Phase 40 step 13), computed without a model.
//
// The delivery stream's reconcile fingerprints this environment's snapshot, so
// the supervisor's existing drift check starts a pass when the verdict moves
// and makes no model call while it does not.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// DeliveryWork is the verdict: whether a delivery pass has anything to do and,
// in words, why or why not.
type DeliveryWork struct {
	HasWork bool
	// Unmergeable is the delivery stream's open pull requests that cannot be
	// merged, by branch, sorted (Phase 40 step 14a). It is not work and moves
	// neither HasWork, Reasons nor the snapshot hash.
	Unmergeable []string
	// UnmergeablePRs is the number of the open pull request on each branch of
	// Unmergeable (Phase 40 step 14b), so a pass sent to repair one knows where
	// to post its diagnosis.
	UnmergeablePRs map[string]int
	// ReportOnly is those of Unmergeable whose every failing check fails at
	// main's head too, sorted, and ReportOnlyChecks their names by branch
	// (Phase 40 step 14d). Like Unmergeable they move nothing else.
	ReportOnly       []string
	ReportOnlyChecks map[string][]string
	// ReportOnlyUnknown is those of Unmergeable for which it is not known
	// whether main fails too, sorted: unknown is not passing.
	ReportOnlyUnknown []string
	// Unchecked is the delivery stream's open pull requests off Unmergeable
	// that the forge did not call mergeable and green, by branch, sorted.
	Unchecked []string
	Reasons   []string
}

var (
	plannedPhaseHeading = regexp.MustCompile(`^## Phase (\d+(?:\.\d+)?)\b.*\(Planned\)\s*$`)
	backlogID           = regexp.MustCompile(`^EB-\d+$`)
	prTitlePhase        = regexp.MustCompile(`(?i)\bphase (\d+(?:\.\d+)?)\b`)
	prTitleBacklogID    = regexp.MustCompile(`\bEB-\d+\b`)
)

// plannedItems lists the roadmap's Planned phases ("phase 40") and Engineering
// Backlog entries whose Status is Planned ("EB-014"), in file order.
func plannedItems(roadmap string) []string {
	var items []string
	for _, line := range strings.Split(roadmap, "\n") {
		if m := plannedPhaseHeading.FindStringSubmatch(line); m != nil {
			items = append(items, "phase "+m[1])
			continue
		}
		if id, status, ok := backlogRow(line); ok && status == "Planned" {
			items = append(items, id)
		}
	}
	return items
}

// backlogRow reads one Engineering Backlog table row's ID and Status; any other
// line is not one.
func backlogRow(line string) (id, status string, ok bool) {
	if !strings.HasPrefix(line, "|") {
		return "", "", false
	}
	cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
	if len(cells) < 2 {
		return "", "", false
	}
	id = strings.TrimSpace(cells[0])
	return id, strings.TrimSpace(cells[len(cells)-1]), backlogID.MatchString(id)
}

// completedStatus is a Status cell that says the whole entry is done: the word
// alone, or followed by a note after punctuation. "Completed in part" is not.
var completedStatus = regexp.MustCompile(`^Completed *($|[:;.—–])`)

// completedEntries is the Engineering Backlog entries whose Status is Completed.
func completedEntries(roadmap string) map[string]bool {
	done := map[string]bool{}
	for _, line := range strings.Split(roadmap, "\n") {
		if id, status, ok := backlogRow(line); ok && completedStatus.MatchString(status) {
			done[id] = true
		}
	}
	return done
}

// ComputeDeliveryWork reads main's roadmap text, the open pull requests and the
// git observation's state (branches_without_pr, unanswered_review_comments).
// A roadmap that could not be read is an error, never "no work" (AGENTS.md rule 10).
func ComputeDeliveryWork(roadmap string, roadmapErr error, prs []versioncontrol.PRSummary, state map[string]any) (DeliveryWork, error) {
	if roadmapErr != nil {
		return DeliveryWork{}, fmt.Errorf("main's roadmap could not be read: %w", roadmapErr)
	}
	// The findings come from the forge too; one that could not be read is
	// blind as well, since an empty list would read as nothing waiting.
	for _, key := range []string{"branches_without_pr_error", "unanswered_review_comments_error", "unmergeable_prs_error"} {
		if msg, ok := state[key]; ok {
			// A forge that has no such signal has no such work; only a read
			// that failed is blind.
			if strings.Contains(fmt.Sprint(msg), versioncontrol.ErrUnsupported.Error()) {
				continue
			}
			return DeliveryWork{}, fmt.Errorf("%s: %v", key, msg)
		}
	}
	covered := map[string]int{} // item -> number of the open pull request that covers it
	for _, pr := range prs {
		for _, m := range prTitlePhase.FindAllStringSubmatch(pr.Title, -1) {
			covered["phase "+m[1]] = pr.Number
		}
		for _, id := range prTitleBacklogID.FindAllString(pr.Title, -1) {
			covered[id] = pr.Number
		}
	}
	var w DeliveryWork
	for _, item := range plannedItems(roadmap) {
		if n, ok := covered[item]; ok {
			w.Reasons = append(w.Reasons, fmt.Sprintf("%s is Planned and pull request %d is open, waiting for the owner", item, n))
			continue
		}
		w.HasWork = true
		w.Reasons = append(w.Reasons, item+" is Planned on main with no open pull request")
	}
	branches, _ := state["branches_without_pr"].([]map[string]any)
	for _, b := range branches {
		w.HasWork = true
		w.Reasons = append(w.Reasons, fmt.Sprintf("branch %v has commits and no pull request", b["branch"]))
	}
	if comments, _ := state["unanswered_review_comments"].([]map[string]any); len(comments) > 0 {
		w.HasWork = true
		w.Reasons = append(w.Reasons, fmt.Sprintf("%d unanswered review comment(s) on stream pull requests", len(comments)))
	}
	// Shown, not work: the delivery stream's own pull requests only.
	unmergeable, _ := state["unmergeable_prs"].([]map[string]any)
	unknown, _ := state["unmergeable_prs_main_unknown"].([]string)
	for _, u := range unmergeable {
		if u["stream"] == roadmapDeliveryTemplateID {
			branch := fmt.Sprint(u["branch"])
			w.Unmergeable = append(w.Unmergeable, branch)
			if n, ok := u["number"].(int); ok && n > 0 {
				if w.UnmergeablePRs == nil {
					w.UnmergeablePRs = map[string]int{}
				}
				w.UnmergeablePRs[branch] = n
			}
			if slices.Contains(unknown, branch) {
				w.ReportOnlyUnknown = append(w.ReportOnlyUnknown, branch)
			}
			if u["main_defect"] == true {
				w.ReportOnly = append(w.ReportOnly, branch)
				if w.ReportOnlyChecks == nil {
					w.ReportOnlyChecks = map[string][]string{}
				}
				w.ReportOnlyChecks[branch], _ = u["failed_checks"].([]string)
			}
		}
	}
	unchecked, _ := state["unmergeable_prs_unchecked"].([]string)
	for _, branch := range unchecked {
		if branchStream(branch) == roadmapDeliveryTemplateID {
			w.Unchecked = append(w.Unchecked, branch)
		}
	}
	sort.Strings(w.Unchecked)
	sort.Strings(w.Unmergeable)
	sort.Strings(w.ReportOnly)
	sort.Strings(w.ReportOnlyUnknown)
	sort.Strings(w.Reasons)
	return w, nil
}

// NewDeliveryWorkEnvironment is the environment the delivery stream's
// reconcile fingerprints: its snapshot is a hash of the computed verdict and
// what it was computed from, so it moves when the work changes and not otherwise.
//
// ownAuthors and posted are what the git observation gets (Phase 40 step 12a):
// whose comments are the deployment's own, and the record of what Karakuri
// posted from a shared account; a nil posted means no record.
func NewDeliveryWorkEnvironment(id environment.EnvironmentID, vc versioncontrol.VersionControlAdapter, readMain func(context.Context) (string, error), ownAuthors config.OwnAuthorsConfig, posted func(context.Context) (map[int64]bool, error)) environment.Environment {
	return &deliveryWorkEnv{id: id, vc: vc, readMain: readMain, ownAuthors: ownAuthors, posted: posted}
}

type deliveryWorkEnv struct {
	id         environment.EnvironmentID
	vc         versioncontrol.VersionControlAdapter
	readMain   func(context.Context) (string, error)
	ownAuthors config.OwnAuthorsConfig
	posted     postedCommentIDs
}

func (e *deliveryWorkEnv) ID() environment.EnvironmentID { return e.id }
func (e *deliveryWorkEnv) Domain() string                { return "software" }

// Observe computes the verdict. Anything it could not read is an error: blind
// must never look like no work.
func (e *deliveryWorkEnv) Observe(ctx context.Context, _ environment.ObservationQuery) (environment.Observation, error) {
	if e.vc == nil || e.readMain == nil {
		return environment.Observation{}, errors.New("no forge or no source for main's roadmap is bound")
	}
	work, _, err := readDeliveryWork(ctx, e.vc, e.readMain, e.ownAuthors, e.posted)
	if err != nil {
		return environment.Observation{}, err
	}
	// Only the verdict, its reasons and branch and check names are exposed: no
	// pull request title or comment body, so the observation carries nothing a
	// third party wrote.
	sum := sha256.Sum256([]byte(fmt.Sprintf("%v|%s", work.HasWork, strings.Join(work.Reasons, "\n"))))
	return environment.Observation{
		EnvID: e.id, State: map[string]any{"has_work": work.HasWork, "reasons": work.Reasons, "unmergeable_prs": work.Unmergeable, "unmergeable_pr_numbers": work.UnmergeablePRs,
			"unmergeable_report_only": work.ReportOnly, "unmergeable_report_only_checks": work.ReportOnlyChecks,
			"unmergeable_report_only_unknown": work.ReportOnlyUnknown, "unmergeable_unchecked": work.Unchecked},
		Version: hex.EncodeToString(sum[:])[:16], Timestamp: time.Now().UTC(), Trust: environment.TrustOperator,
	}, nil
}

// readDeliveryWork reads main's roadmap, the open pull requests and the git
// observation's state, and computes the verdict; the discovery trigger reads
// the same thing, so the two never disagree about what is in the pipeline.
func readDeliveryWork(ctx context.Context, vc versioncontrol.VersionControlAdapter, readMain func(context.Context) (string, error), authors config.OwnAuthorsConfig, posted postedCommentIDs) (DeliveryWork, []versioncontrol.PRSummary, error) {
	roadmap, roadmapErr := readMain(ctx)
	prs, err := vc.ListPRs(ctx, "", time.Time{})
	if err != nil {
		return DeliveryWork{}, nil, fmt.Errorf("open pull requests could not be read: %w", err)
	}
	state := map[string]any{}
	observeBranchesWithoutPR(ctx, vc, "", state)
	observeUnansweredReviewComments(ctx, vc, "", authors, 0, posted, state)
	observeUnmergeablePRs(ctx, vc, "", state)
	work, err := ComputeDeliveryWork(roadmap, roadmapErr, prs, state)
	return work, prs, err
}

func (e *deliveryWorkEnv) Act(_ context.Context, a environment.Action) (environment.ActionResult, error) {
	return environment.ActionResult{Success: false, Error: fmt.Sprintf("%s: the delivery-work environment only observes", a.CapabilityID)}, nil
}

func (e *deliveryWorkEnv) Subscribe(context.Context, environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	return nil, nil
}

// Snapshot has an empty SHA when Observe could not read; the supervisor treats
// that as blind.
func (e *deliveryWorkEnv) Snapshot(ctx context.Context) (environment.EnvironmentSnapshot, error) {
	obs, err := e.Observe(ctx, environment.ObservationQuery{})
	if err != nil {
		// Blind is an empty SHA, not an error (AGENTS.md rule 10).
		return environment.EnvironmentSnapshot{EnvID: e.id}, nil
	}
	return environment.EnvironmentSnapshot{SHA: obs.Version, EnvID: e.id, State: obs.State, Timestamp: obs.Timestamp}, nil
}
