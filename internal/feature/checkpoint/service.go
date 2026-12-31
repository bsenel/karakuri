package checkpoint

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// LoopResumer delivers a reviewer's decision to the loop goroutine that is
// blocked waiting for it.
//
// It is an interface declared here, rather than a direct dependency on the
// loop service, because the loop service already depends on this package —
// it is what creates checkpoints when it escalates. Bootstrap closes the
// cycle with SetResumer once both services exist.
type LoopResumer interface {
	// ResumeCheckpoint hands the decision to whichever loop is waiting on
	// this checkpoint, reporting whether one was. False is an ordinary
	// answer, not an error: a checkpoint raised by an operator, or one
	// whose loop lives on another replica, has nobody waiting here.
	ResumeCheckpoint(ctx context.Context, checkpointID string, d corecheckpoint.Decision) (bool, error)
}

type Service struct {
	store   storage.StorageAdapter
	hub     *event.Hub
	resumer LoopResumer
}

func NewService(store storage.StorageAdapter, hub *event.Hub) *Service {
	return &Service{store: store, hub: hub}
}

// SetResumer wires the loop service in after construction, breaking the cycle
// between a loop that raises checkpoints and a checkpoint that resumes loops.
// A service with no resumer still records decisions; it just cannot unblock
// anything, which is the behaviour every caller had before Phase 20.
func (s *Service) SetResumer(r LoopResumer) { s.resumer = r }

// CreateOptions carries the planner draft surfaced to reviewers when a
// loop escalates (Phase 13.5). All fields are optional — callers that
// don't have planner context (legacy code paths, manual checkpoints) pass
// a zero-value struct.
type CreateOptions struct {
	Capability   capability.CapabilityID
	Confidence   float64
	Actions      []corecheckpoint.Action
	AuditEventID string
	// PlanID names the plan Actions show; empty when the checkpoint approves
	// no plan (budget pauses, manual checkpoints).
	PlanID string
	// WorldState is what the planner saw when it escalated; nil when the
	// caller has none (budget pauses, manual checkpoints).
	WorldState *loop.WorldState
	// ExpiresAt is when an unanswered checkpoint lapses into a rejection; nil
	// when the caller sets no limit.
	ExpiresAt *time.Time
}

// Create persists a pending checkpoint and publishes a checkpoint event.
// The CreateOptions block (Phase 13.5) carries the planner draft so the
// GET /api/v1/checkpoints/{id} response surfaces what the reviewer is
// approving. Existing callers that only have headline context pass a
// zero-value CreateOptions.
func (s *Service) Create(
	ctx context.Context,
	objectiveID objective.ObjectiveID,
	twinID, reason, summary string,
	options []string,
	opts CreateOptions,
) (corecheckpoint.Checkpoint, error) {
	id, _ := newID()
	cp := corecheckpoint.Checkpoint{
		ID: id, ObjectiveID: objectiveID, TwinID: twinID,
		Reason: reason, Summary: summary, Options: options,
		Capability:   opts.Capability,
		Confidence:   opts.Confidence,
		Actions:      opts.Actions,
		AuditEventID: opts.AuditEventID,
		PlanID:       opts.PlanID,
		WorldState:   opts.WorldState,
		ExpiresAt:    opts.ExpiresAt,
		Status:       corecheckpoint.StatusPending,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.store.SaveCheckpoint(ctx, cp); err != nil {
		return corecheckpoint.Checkpoint{}, err
	}
	s.hub.Publish(ctx, event.Event{
		Type:        event.TypeCheckpoint,
		ObjectiveID: string(objectiveID),
		TwinID:      twinID,
		Payload: map[string]any{
			"id":             id,
			"summary":        summary,
			"options":        options,
			"capability":     string(opts.Capability),
			"confidence":     opts.Confidence,
			"action_count":   len(opts.Actions),
			"audit_event_id": opts.AuditEventID,
		},
		Timestamp: time.Now().UTC(),
	})
	return cp, nil
}

func (s *Service) Get(ctx context.Context, id string) (corecheckpoint.Checkpoint, error) {
	return s.store.GetCheckpoint(ctx, id)
}

func (s *Service) ListPending(ctx context.Context, twinID string) ([]corecheckpoint.Checkpoint, error) {
	return s.store.ListPendingCheckpoints(ctx, twinID)
}

// Resolve records the decision and delivers it to the loop that raised the
// checkpoint.
//
// Both halves, from one call, is the point. Until Phase 20 these were two
// disconnected paths: resolving a checkpoint wrote the row and the audit
// entry and left the loop goroutine blocked forever, while resuming a loop
// unblocked it and left the checkpoint `pending` for good. Whichever door an
// operator came through, the other half of the state was wrong — and a
// standing objective, which escalates on its own schedule and must carry on
// afterwards, would have wedged on the first one every time.
//
// The record is written before the delivery, deliberately. A crash between
// them leaves a resolved checkpoint and a loop still waiting, which a restart
// recovers from: ResumeStoredLoops replays the iteration and raises a fresh
// checkpoint. The opposite order would leave a loop that had already acted on
// a decision nothing recorded.
func (s *Service) Resolve(ctx context.Context, id string, d corecheckpoint.Decision) error {
	return s.resolve(ctx, id, d, "")
}

// resolve is Resolve with the EscalationReason the audit row is written with.
func (s *Service) resolve(ctx context.Context, id string, d corecheckpoint.Decision, reason string) error {
	if err := s.record(ctx, id, d, reason); err != nil {
		return err
	}
	if s.resumer == nil {
		return nil
	}
	// A checkpoint with nobody waiting is an ordinary case — an operator
	// raised it, or its loop is on another replica — so a false here is not
	// an error and must not fail the request that resolved it.
	_, err := s.resumer.ResumeCheckpoint(ctx, id, d)
	return err
}

// Record persists the operator decision and writes an audit row whose
// Kind matches the choice: "approval" for approve, "rejection" for
// reject, "modification" for modify, "already_delivered" for
// already_delivered. The modification payload carries
// the structured diff (removed_actions, added_constraints,
// revised_confidence) so the audit log shows *what* changed, not just
// *that* something changed (Phase 13.5).
//
// This is the half of Resolve that does not deliver. The loop service calls
// it directly when a decision arrives through POST /loops/{id}/resume, where
// the delivery has already happened and calling Resolve would recurse.
func (s *Service) Record(ctx context.Context, id string, d corecheckpoint.Decision) error {
	return s.record(ctx, id, d, "")
}

// ReasonClosedByStop is the EscalationReason on the rejection row a stop
// leaves when it closes the checkpoint its loop was waiting at (Phase 37 step
// 5). The row keeps the rejection's kind, so the audit log still shows the
// checkpoint closed and by whom; the reason says nobody judged the plan. The
// telemetry reader counts only rejection rows with no reason as a person's.
const ReasonClosedByStop = "closed_by_stop"

// RecordClosedByStop records d, the rejection a stop closes a checkpoint
// with, as Record does, except that its audit row carries ReasonClosedByStop.
// A decision arriving afterwards is refused the same way.
func (s *Service) RecordClosedByStop(ctx context.Context, id string, d corecheckpoint.Decision) error {
	return s.record(ctx, id, d, ReasonClosedByStop)
}

func (s *Service) record(ctx context.Context, id string, d corecheckpoint.Decision, reason string) error {
	// A decided checkpoint is not decided again. A stopped loop's checkpoint
	// is closed as rejected by whoever stopped it, and an approval arriving
	// afterwards must be refused rather than recorded over that (Phase 37
	// step 3).
	if prior, err := s.store.GetCheckpoint(ctx, id); err == nil {
		if prior.Status == corecheckpoint.StatusResolved {
			return fmt.Errorf("checkpoint %q is already resolved", id)
		}
		// A superseded checkpoint showed a plan nobody will run any more, or
		// asked about a shorter quota window; a decision on it authorises
		// nothing (Phase 40 step 5).
		if prior.Status == corecheckpoint.StatusSuperseded {
			return fmt.Errorf("checkpoint %q was superseded by a newer checkpoint", id)
		}
		if err := corecheckpoint.ValidateChoice(d.Choice, prior.Options); err != nil {
			return err
		}
		if err := s.validateQuota(ctx, prior.Reason, d); err != nil {
			return err
		}
	} else if corecheckpoint.ValidateQuotaDecision("", d) != nil {
		// Quota fields are never stored unchecked.
		return err
	}
	if err := s.store.ResolveCheckpoint(ctx, id, d); err != nil {
		return err
	}
	cp, err := s.store.GetCheckpoint(ctx, id)
	if err != nil {
		// Resolve already succeeded — losing the audit record is regrettable
		// but not worth failing the request.
		return nil
	}

	kind := storage.ToolEventApproval
	success := true
	switch d.Choice {
	case "reject":
		kind = storage.ToolEventRejection
		success = false
	case "modify":
		kind = storage.ToolEventModification
		success = true
	case corecheckpoint.ChoiceAlreadyDelivered:
		kind = storage.ToolEventAlreadyDelivered
	}

	payload := map[string]any{
		"checkpoint_id":      id,
		"choice":             d.Choice,
		"note":               d.Note,
		"linked_audit_event": cp.AuditEventID,
	}
	if d.Modifications != nil {
		payload["modifications"] = d.Modifications
	}
	pj, _ := json.Marshal(payload)
	_ = s.store.SaveToolEvent(ctx, storage.ToolEvent{
		ID:               fmt.Sprintf("audit-%d", time.Now().UnixNano()),
		ObjectiveID:      string(cp.ObjectiveID),
		Kind:             kind,
		EscalationReason: reason,
		Approver:         d.Approver,
		PayloadJSON:      string(pj),
		Success:          success,
	})
	return nil
}

// validateQuota refuses a quota decision before it is stored, because nothing
// reads it until a later tick.
func (s *Service) validateQuota(ctx context.Context, reason string, d corecheckpoint.Decision) error {
	if err := corecheckpoint.ValidateQuotaDecision(reason, d); err != nil {
		return err
	}
	if d.Modifications == nil {
		return nil
	}
	for _, id := range d.Modifications.QuotaOrder {
		_, err := s.store.GetReconcileState(ctx, objective.ObjectiveID(id))
		if errors.Is(err, coreerrors.ErrNotFound) {
			return fmt.Errorf("%w: quota_order names %q, which is not a standing objective",
				coreerrors.ErrInvalidInput, id)
		}
		if err != nil {
			return fmt.Errorf("checkpoint: read standing objective %q: %w", id, err)
		}
	}
	return nil
}

// Supersede closes the pending checkpoint id because newer replaces it: it was
// raised for the same objective while id was open (Phase 40 step 5), or it asks
// about a longer quota window (Phase 53 step 6). It stores id as
// superseded with the time it was closed, and writes one supersession audit
// row naming both checkpoints. A checkpoint that is no longer pending is left
// as it is: it was decided, or superseded already.
func (s *Service) Supersede(ctx context.Context, id, newer string) error {
	cp, err := s.store.GetCheckpoint(ctx, id)
	if err != nil {
		return err
	}
	if cp.Status != corecheckpoint.StatusPending {
		return nil
	}
	now := time.Now().UTC()
	cp.Status = corecheckpoint.StatusSuperseded
	cp.ResolvedAt = &now
	if err := s.store.SaveCheckpoint(ctx, cp); err != nil {
		return err
	}
	pj, _ := json.Marshal(map[string]any{
		"checkpoint_id": id,
		"superseded_by": newer,
		"plan_id":       cp.PlanID,
	})
	return s.store.SaveToolEvent(ctx, storage.ToolEvent{
		ID:          fmt.Sprintf("audit-%d", now.UnixNano()),
		ObjectiveID: string(cp.ObjectiveID),
		Kind:        storage.ToolEventSupersession,
		PayloadJSON: string(pj),
		Success:     true,
	})
}

// ExpireDue rejects, as system:timeout, every pending checkpoint whose
// ExpiresAt is before now, and reports how many it rejected. Expiry never
// approves.
//
// It goes the way of Resolve, so the audit row and the loop's reject path are
// the ones a person's rejection takes; a checkpoint with no loop waiting is
// still recorded. The row of a quota_tradeoff checkpoint also carries
// ReasonQuotaUnanswered: it asked about no plan and needed no answer, so its
// lapse is nobody's judgement. One checkpoint failing does not stop the rest:
// the failures come back joined, alongside the count of those that did lapse.
func (s *Service) ExpireDue(ctx context.Context, now time.Time) (int, error) {
	pending, err := s.store.ListPendingCheckpoints(ctx, "")
	if err != nil {
		return 0, fmt.Errorf("checkpoint: list pending for expiry: %w", err)
	}
	var (
		expired int
		errs    []error
	)
	for _, cp := range pending {
		if cp.ExpiresAt == nil || !cp.ExpiresAt.Before(now) {
			continue
		}
		d := corecheckpoint.Decision{
			Choice:   "reject",
			Approver: corecheckpoint.ApproverTimeout,
			Note: fmt.Sprintf("Nobody answered before the checkpoint expired at %s.",
				cp.ExpiresAt.UTC().Format(time.RFC3339)),
		}
		reason := ""
		if cp.Reason == corecheckpoint.ReasonQuotaTradeoff {
			reason = corecheckpoint.ReasonQuotaUnanswered
		}
		if err := s.resolve(ctx, cp.ID, d, reason); err != nil {
			errs = append(errs, fmt.Errorf("checkpoint: expire %s: %w", cp.ID, err))
			continue
		}
		expired++
	}
	return expired, errors.Join(errs...)
}

func newID() (string, error) {
	b := make([]byte, 8)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}
