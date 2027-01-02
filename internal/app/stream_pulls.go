package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	domainsw "github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/core/objective"
	featurereport "github.com/bsenel/karakuri/internal/feature/report"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// streamPullRequests reads a twin's stream pull requests over the version
// control instance the twin is bound to (Phase 40 step 14). It lives here
// because it joins the report feature, the software pack's branch rule and the
// tool registry, which none of them may import from one another.
type streamPullRequests struct {
	store storage.StorageAdapter
	tools *tools.Registry
}

var _ featurereport.ProposalReader = streamPullRequests{}

// StreamProposals lists the open pull requests of the twin's streams. A
// pull request belongs to the standing objective whose template owns its head
// branch, the rule the git observation uses (domainsw.StreamOfBranch); one no
// stream owns is left out. An inactive forge or a failed read is an error, never
// an empty list (AGENTS.md rule 10).
func (r streamPullRequests) StreamProposals(ctx context.Context, twinID string) ([]featurereport.StreamProposal, error) {
	if r.tools == nil {
		return nil, errors.New("no tool registry")
	}
	t, err := r.store.GetTwin(ctx, twinID)
	if err != nil {
		return nil, fmt.Errorf("read twin: %w", err)
	}
	vc, ok := r.tools.VC.Resolve(t.AdapterBindings["versioncontrol"])
	if !ok || !vc.Active() {
		return nil, errors.New("no version control adapter is bound to the twin")
	}
	objectives, err := r.store.ListObjectives(ctx, storage.ObjectiveFilter{
		TwinID: twinID,
		Mode:   string(objective.ModeStanding),
	})
	if err != nil {
		return nil, fmt.Errorf("list objectives: %w", err)
	}
	byTemplate := map[string]objective.ObjectiveID{}
	for _, o := range objectives {
		if _, seen := byTemplate[o.TemplateID]; !seen && o.TemplateID != "" {
			byTemplate[o.TemplateID] = o.ID
		}
	}
	// A zero since lists every open pull request, not only the recent ones.
	prs, err := vc.ListPRs(ctx, "", time.Time{})
	if err != nil {
		return nil, fmt.Errorf("list pull requests: %w", err)
	}
	now := time.Now()
	var out []featurereport.StreamProposal
	for _, pr := range prs {
		id, ok := byTemplate[domainsw.StreamOfBranch(pr.HeadBranch)]
		if !ok {
			continue
		}
		var unread string
		reviews, err := vc.ListReviews(ctx, "", pr.ID)
		state, atHead := latestReview(reviews, pr.HeadSHA)
		if err != nil {
			// A cancelled call is no fault of this pull request.
			if ctx.Err() != nil {
				return nil, fmt.Errorf("list reviews of #%s: %w", pr.ID, err)
			}
			// Unread is not "none", and hides no other proposal (AGENTS.md
			// rule 10).
			state, atHead = "unreadable", false
			unread = domainsw.WaitingCause("reviews could not be read: " + err.Error())
		}
		since, reason, _, err := domainsw.WaitingDraft(ctx, vc, "", pr, prs, now)
		if err != nil {
			// A cancelled call is no fault of this draft.
			if ctx.Err() != nil {
				return nil, err
			}
			// One unreadable draft must not hide the others, nor read as not
			// waiting (AGENTS.md rule 10).
			reason = domainsw.WaitingCause("the waiting state could not be read: " + err.Error())
		}
		// A complete checklist leaves the reason to what mark_ready said.
		if !since.IsZero() && domainsw.ChecklistComplete(pr.Body) {
			reason = r.markReadyRefusal(ctx, string(id), pr.HeadBranch, since, reason)
		}
		out = append(out, featurereport.StreamProposal{
			ObjectiveID: string(id), Number: pr.Number, Title: pr.Title, URL: pr.URL,
			State: "open", Draft: pr.Draft, Review: state, ReviewedHead: atHead,
			WaitingSince: since, WaitingReason: reason, ReviewsUnread: unread,
		})
	}
	return out, nil
}

// markReadyRefusal is the error of the newest mark_ready audit row of the
// objective for branch written since its newest commit, when that call failed
// for something other than the checklist or the checks, and otherwise otherwise
// (EB-027). A log that cannot be read keeps the draft listed and says so
// (AGENTS.md rule 10).
func (r streamPullRequests) markReadyRefusal(ctx context.Context, objectiveID, branch string, since time.Time, otherwise string) string {
	const unread = "every item is ticked, and mark_ready's refusal could not be read: "
	// Newest first. The filter cannot name a capability, so that is matched here.
	rows, err := r.store.ListToolEvents(ctx, storage.ToolEventFilter{
		ObjectiveID: objectiveID, Kind: storage.ToolEventExecute, CreatedAtSince: &since,
	})
	if err != nil {
		return domainsw.WaitingCause(unread + err.Error())
	}
	for _, row := range rows {
		if row.Capability != domainsw.CapMarkReady {
			continue
		}
		// The payload the gateway writes: the call's params and its result. The
		// branch is read first, so another call's odd row cannot speak for this
		// draft: a row that names no readable branch is nobody's.
		var named struct {
			Params struct {
				Branch string `json:"branch"`
			} `json:"params"`
		}
		if err := json.Unmarshal([]byte(row.PayloadJSON), &named); err != nil || named.Params.Branch != branch {
			continue
		}
		var call struct {
			Result struct {
				Error      string
				StateDelta struct {
					Items    *int     `json:"checklist_items"`
					Unticked []string `json:"unticked"`
					Failing  []string `json:"failing"`
					Pending  []string `json:"pending"`
				}
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(row.PayloadJSON), &call); err != nil {
			return domainsw.WaitingCause(unread + err.Error())
		}
		// This is read only for a complete checklist and checks just found green,
		// so a refusal for either has been answered since.
		delta := call.Result.StateDelta
		answered := len(delta.Unticked) > 0 || (delta.Items != nil && *delta.Items == 0) ||
			len(delta.Failing) > 0 || len(delta.Pending) > 0
		if row.Success || call.Result.Error == "" || answered {
			return otherwise
		}
		return domainsw.WaitingCause(call.Result.Error)
	}
	return otherwise
}

// latestReview is the state of the newest review that says something
// (approved, changes_requested, commented) and whether it was left at head;
// "none" when nobody has reviewed. Pending and dismissed reviews say nothing.
func latestReview(reviews []versioncontrol.Review, head string) (string, bool) {
	for i := len(reviews) - 1; i >= 0; i-- {
		switch reviews[i].State {
		case "approved", "changes_requested", "commented":
			return reviews[i].State, head != "" && reviews[i].CommitID == head
		}
	}
	return "none", false
}
