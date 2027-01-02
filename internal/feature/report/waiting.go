package report

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/bsenel/karakuri/internal/core/digest"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
)

// ProposalReader reads the proposals of a twin's streams from the forge. The
// digest takes it by injection so this package imports no vendor and no domain
// pack.
type ProposalReader interface {
	// StreamProposals returns every proposal the forge holds for the twin's
	// streams, in any state, each tagged with the stream's objective. A forge
	// that cannot be read returns an error, never an empty list (AGENTS.md
	// rule 10).
	StreamProposals(ctx context.Context, twinID string) ([]StreamProposal, error)
}

// StreamProposal is one proposal as the reader found it.
type StreamProposal struct {
	ObjectiveID string
	Number      int
	Title       string
	URL         string
	// State is "open", "merged" or "closed".
	State string
	Draft bool
	// Review is the latest review's state: "approved", "changes_requested",
	// "commented", "none", or "unreadable".
	Review string
	// ReviewedHead reports whether that review was left at the current head.
	ReviewedHead bool
	// WaitingSince and WaitingReason are set on a draft that waits for a person
	// (EB-027): since its newest commit, and for what. Both are zero otherwise.
	// A reason with a zero time is a draft whose waiting state could not be
	// read.
	WaitingSince  time.Time
	WaitingReason string
	// ReviewsUnread says why the reviews could not be read, and is empty when
	// they were. Review is then "unreadable", never "none" (AGENTS.md rule 10).
	ReviewsUnread string
}

// readProposals reads the twin's stream proposals once for the whole digest. No
// reader is an error, not an empty list: a digest that says nothing waits when
// it cannot see would be a lie (AGENTS.md rule 10).
func (s *Service) readProposals(ctx context.Context, twinID string) ([]StreamProposal, error) {
	if s.pulls == nil {
		return nil, errors.New("no forge is wired to read the proposals")
	}
	return s.pulls.StreamProposals(ctx, twinID)
}

// waitingFor lists the open, non-draft proposals of one stream by number. When
// they could not be read it lists none and returns the block that says so.
func waitingFor(prs []StreamProposal, readErr error, objectiveID objective.ObjectiveID, at time.Time) ([]digest.WaitingProposal, *digest.Block) {
	if readErr != nil {
		return nil, &digest.Block{
			Kind:   digest.BlockRemoteUnreadable,
			Reason: "proposals could not be read: " + readErr.Error(),
			At:     at,
		}
	}
	var out []digest.WaitingProposal
	for _, p := range prs {
		if p.ObjectiveID != string(objectiveID) || p.State != "open" || p.Draft {
			continue
		}
		out = append(out, digest.WaitingProposal{
			Number: p.Number, Title: p.Title, URL: p.URL,
			Review: p.Review, ReviewedHead: p.ReviewedHead,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out, nil
}

// unreadReviews is one block per open proposal of the stream whose reviews could
// not be read, dated at (AGENTS.md rule 10).
func unreadReviews(prs []StreamProposal, objectiveID objective.ObjectiveID, at time.Time) []digest.Block {
	var out []digest.Block
	for _, p := range prs {
		if p.ObjectiveID != string(objectiveID) || p.State != "open" || p.ReviewsUnread == "" {
			continue
		}
		out = append(out, digest.Block{
			Kind: digest.BlockRemoteUnreadable, Subject: "#" + strconv.Itoa(p.Number),
			Reason: p.ReviewsUnread, At: at,
		})
	}
	return out
}

// waitingDrafts is one block per draft of the stream that waits for a person
// (EB-027). A draft whose state could not be read says so, dated at (AGENTS.md
// rule 10).
func waitingDrafts(prs []StreamProposal, objectiveID objective.ObjectiveID, at time.Time) []digest.Block {
	var out []digest.Block
	for _, p := range prs {
		if p.ObjectiveID != string(objectiveID) || p.State != "open" || !p.Draft ||
			(p.WaitingReason == "" && p.WaitingSince.IsZero()) {
			continue
		}
		block := digest.Block{
			Kind: digest.BlockWaitingDraft, Subject: "#" + strconv.Itoa(p.Number),
			Reason: p.WaitingReason, At: p.WaitingSince,
		}
		if p.WaitingSince.IsZero() {
			block.Kind, block.At = digest.BlockRemoteUnreadable, at
		}
		out = append(out, block)
	}
	return out
}

// Option configures a Service.
type Option func(*Service)

// WithProposalReader lets the digest list the proposals waiting for a merge.
func WithProposalReader(r ProposalReader) Option {
	return func(s *Service) { s.pulls = r }
}

// WithQuotaReader lets the digest show the provider's quota windows.
func WithQuotaReader(r providerquota.Reader) Option {
	return func(s *Service) { s.quotaReader = r }
}
