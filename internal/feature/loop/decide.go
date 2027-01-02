package loop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// planID names the plan a checkpoint shows by the digest of its actions, so
// the name says which actions an approval of it covers (Phase 40 step 5).
func planID(actions []corecheckpoint.Action) string {
	raw, _ := json.Marshal(actions)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// biasConfidenceFromHistory adjusts plan confidence based on procedural memory success rates.
// Returns the adjusted confidence and a map of capability IDs with historical data.
func biasConfidenceFromHistory(ctx context.Context, sc *stepContext, p plan) (float64, map[string]float64) {
	confidence := p.Confidence
	capHistory := make(map[string]float64)

	for _, action := range p.Actions {
		rec, err := sc.svc.store.QueryProcedural(ctx, string(sc.agentDef.ID), action.CapabilityID)
		if err != nil {
			continue
		}
		total := rec.SuccessCount + rec.FailureCount
		if total == 0 {
			continue
		}
		successRate := float64(rec.SuccessCount) / float64(total)
		capHistory[action.CapabilityID] = successRate

		if successRate > 0.8 {
			confidence += 0.05
			if confidence > 1.0 {
				confidence = 1.0
			}
		} else if successRate < 0.3 {
			confidence -= 0.1
			if confidence < 0.0 {
				confidence = 0.0
			}
		}
	}

	return confidence, capHistory
}

// effectiveThreshold returns the bounds-check threshold for this
// iteration, lowered by an operator's Decision.Modifications.RevisedConfidence
// when present (Phase 13.5 follow-up). The operator can only LOWER the
// threshold via modify, never raise it — raising would just escalate
// plans the agent already considered acceptable, which is pointless.
// The override is per-iteration: the agent's stated threshold returns
// on the next iteration.
func effectiveThreshold(authorityThreshold float64, mods *corecheckpoint.Modifications) float64 {
	if mods == nil || mods.RevisedConfidence == nil {
		return authorityThreshold
	}
	override := *mods.RevisedConfidence
	if override < authorityThreshold {
		return override
	}
	return authorityThreshold
}

// policyInputs is what AuthorityBounds.DecideActions reads of a plan, for the
// decide step and for the re-check of an approved plan.
func (sc *stepContext) policyInputs(p plan) ([]environment.Action, []string, coreagent.Evidence) {
	// The actions go to the policy whole, parameters included, so the bounds'
	// action limits are checked here with every other bound (Phase 40 step 1).
	planned := make([]environment.Action, 0, len(p.Actions))
	// The prompt of each action that writes files, read from its capability's
	// declaration rather than its name, is what the policy checks against the
	// delivered work: reviewing a delivered step is not redoing it.
	var writes []string
	// The planned actions whose capability declares Delegates, which the
	// policy keeps the agent's CanDelegate bound against. A copy of the
	// evidence, so the iteration's own is not written to.
	ev := sc.evidence
	ev.Delegating = nil
	for _, action := range p.Actions {
		planned = append(planned, environment.Action{CapabilityID: capability.CapabilityID(action.CapabilityID), Params: action.Params})
		if sc.svc.delegates(action.CapabilityID) {
			ev.Delegating = append(ev.Delegating, capability.CapabilityID(action.CapabilityID))
		}
		if prompt, ok := action.Params["prompt"].(string); ok && sc.svc.writes(action.CapabilityID) {
			writes = append(writes, prompt)
		}
	}
	return planned, writes, ev
}

// stateSources puts the third-party sources read into an audit row's payload,
// where this process knows them. A restored loop remembers that it read outside
// text but not from where, so its row leaves the key out rather than state an
// empty list, which says nothing outside was read. That list is written as [],
// never null: rows already stored with null do not say which of the two it was.
func (sc *stepContext) stateSources(payload map[string]any) {
	sc.state.mu.RLock()
	readThirdParty := sc.state.readThirdParty
	sc.state.mu.RUnlock()
	if readThirdParty && len(sc.evidence.ThirdParty) == 0 {
		return
	}
	payload["third_party_sources"] = append([]string{}, sc.evidence.ThirdParty...)
}

// refusePlan records that the bounds refused p, with one audit row, and marks
// the run to end there with nothing carried into act.
func (sc *stepContext) refusePlan(ctx context.Context, p plan, planned []environment.Action, reason string) {
	payload := map[string]any{
		"actions":    planned,
		"confidence": p.Confidence,
	}
	// An empty list says nothing outside was read. A restored plan's evidence
	// is not known, so its row says nothing about it.
	if !sc.planRestored {
		sc.stateSources(payload)
	}
	row := storage.ToolEvent{
		ID:               fmt.Sprintf("audit-%d", time.Now().UnixNano()),
		ObjectiveID:      string(sc.obj.ID),
		AgentID:          string(sc.agentDef.ID),
		Success:          false,
		Confidence:       p.Confidence,
		Kind:             storage.ToolEventRefusal,
		EscalationReason: reason,
		BoundsViolation:  true,
	}
	sc.stampProvenance(&row, p, payload)
	auditPayload, _ := json.Marshal(payload)
	row.PayloadJSON = string(auditPayload)
	_ = sc.svc.store.SaveToolEvent(ctx, row)
	sc.state.recordPlanRefusal(reason)
	// The run ends here: planning again under the same bounds is refused
	// again, and spending the iterations on that would name the run
	// budget_spent (Phase 40 step 7).
	sc.state.mu.Lock()
	sc.state.refused = true
	sc.state.mu.Unlock()
}

// recheckApproved checks an approved plan against the bounds as they are now,
// with the objective read again (Phase 50). Only a refusal stops it: an
// escalation is what the person has just answered, so it asks nothing again,
// and nothing is observed or reasoned.
//
// A loop restored at a checkpoint does not hold the evidence of the process
// that made the plan. That does not matter to the verdict: a refusal rests on
// the action limits alone, never on confidence or evidence. Its row leaves the
// third-party sources out.
func (sc *stepContext) recheckApproved(ctx context.Context, explicit coreagent.Definition, p plan) error {
	obj, err := sc.svc.store.GetObjective(ctx, sc.obj.ID)
	if err != nil {
		return fmt.Errorf("re-check approved actions: fetch objective: %w", err)
	}
	def := SelectAgent(sc.svc.domReg, obj, explicit)
	planned, writes, ev := sc.policyInputs(p)
	threshold := def.Authority.ConfidenceThreshold
	verdict := def.Authority.DecideActions(p.Confidence, threshold, planned, writes, ev)
	if !verdict.Refuse {
		return nil
	}
	// The row records the bounds that refused, not the ones the run began
	// with. The run ends here, so nothing else is decided by them.
	sc.agentDef, sc.threshold = def, threshold
	sc.refusePlan(ctx, p, planned, "refused after approval, by the bounds as they are now: "+verdict.Reason)
	return nil
}

func stepDecide(ctx context.Context, sc *stepContext, p plan, mods *corecheckpoint.Modifications) (plan, bool) {
	// 1. Emit step started
	sc.svc.hub.Publish(ctx, event.Event{
		Type:        event.TypeLoopStepStarted,
		ObjectiveID: string(sc.obj.ID),
		Payload: map[string]any{
			"step":      string(loop.StepDecide),
			"iteration": sc.iteration,
		},
		Timestamp: time.Now().UTC(),
	})

	authority := sc.agentDef.Authority
	escalate := false
	escalateReason := ""

	threshold := effectiveThreshold(authority.ConfidenceThreshold, mods)
	sc.threshold = threshold
	var capHistory map[string]float64

	if mods != nil && mods.RevisedConfidence != nil {
		// 2a. Operator override (Phase 13.5 follow-up): the operator has
		// reviewed the plan and attested a confidence value. Skip the
		// procedural-memory bias — the operator has the final word for
		// this iteration. Bounds are checked against the lowered
		// threshold; effectively, RevisedConfidence is both the asserted
		// confidence AND the per-iteration acceptance bar.
		p.Confidence = *mods.RevisedConfidence
		capHistory = map[string]float64{}
	} else {
		// 2a. Standard path: bias plan confidence from procedural memory
		// history (before authority check).
		adjustedConfidence, ch := biasConfidenceFromHistory(ctx, sc, p)
		p.Confidence = adjustedConfidence
		capHistory = ch
	}

	// 2. Apply the bounds. The policy lives on AuthorityBounds so a pack's
	// declared bounds can be verified by running them — conformance calls this
	// same function, which is the only way a check on a declaration is a check
	// rather than a restatement (Phase 24). What is left here is carrying out
	// the verdict: the audit row, the checkpoint, the trim.
	planned, writes, ev := sc.policyInputs(p)
	verdict := authority.DecideActions(p.Confidence, threshold, planned, writes, ev)
	escalate = verdict.Escalate
	escalateReason = verdict.Reason
	err := validateDependsOn(p)
	if err == nil {
		err = validateDeclaredPaths(p)
	}
	if err != nil {
		// A plan whose dependencies do not form a graph cannot be ordered,
		// so it is refused whole, through the path an action limit takes.
		verdict.Refuse = true
		verdict.Allowed = 0
		verdict.Reason = err.Error()
		escalate = false
	}
	if verdict.Allowed < len(p.Actions) {
		p.Actions = p.Actions[:verdict.Allowed]
	}

	paused := false

	if sc.state.takeAnswered() {
		// A loop replayed after a restart already raised a checkpoint for this
		// pause and its decision is waiting on the channel. Stop here for that
		// one, whatever the re-derived plan's verdict: raising another would
		// leave a checkpoint nobody answers, and going on without reading the
		// decision would let a reject (an expiry is one) pass as an approval.
		sc.state.mu.Lock()
		sc.state.status.Paused = true
		sc.state.mu.Unlock()
		paused = true
	} else if verdict.Refuse {
		// 3a. Outside the action limits at a rung that refuses (Phase 40 step
		// 2): one bounds row, no checkpoint, no pause, and no action carried
		// into act, so the iteration ends having done nothing. The row keeps
		// the plan as drafted, since the trim above has already emptied it.
		sc.refusePlan(ctx, p, planned, verdict.Reason)
	} else if escalate {
		// 3. Write the audit row first so the checkpoint payload can
		// reference its ID — reviewers deep-link from /checkpoints into
		// /audit without joining tables.
		payload := map[string]any{
			"actions":    p.Actions,
			"confidence": p.Confidence,
		}
		// Named in the audit row as well as in the reason string, so a
		// reviewer deep-linking from /checkpoints into /audit can see which
		// sources to go and read without parsing prose.
		sc.stateSources(payload)
		auditID := fmt.Sprintf("audit-%d", time.Now().UnixNano())
		row := storage.ToolEvent{
			ID:               auditID,
			ObjectiveID:      string(sc.obj.ID),
			AgentID:          string(sc.agentDef.ID),
			Success:          false,
			Confidence:       p.Confidence,
			Kind:             storage.ToolEventEscalation,
			EscalationReason: escalateReason,
			BoundsViolation:  true,
		}
		sc.stampProvenance(&row, p, payload)
		auditPayload, _ := json.Marshal(payload)
		row.PayloadJSON = string(auditPayload)
		_ = sc.svc.store.SaveToolEvent(ctx, row)

		// 4. Create checkpoint carrying the planner draft so reviewers
		// see what they're approving without leaving the response.
		options := []string{"approve", "reject", "modify"}
		// A plan can redo work that is delivered already, and the criteria
		// that would show it may need parameters only a plan supplies, so a
		// person can say so (EB-002). A standing objective is never done, nor
		// is one with no required criteria.
		if !sc.obj.IsStanding() && slices.ContainsFunc(sc.obj.SuccessCriteria, objective.Criterion.IsRequired) {
			options = append(options, corecheckpoint.ChoiceAlreadyDelivered)
		}
		summary := fmt.Sprintf("Loop %s iteration %d requires human decision: %s", sc.loopID, sc.iteration, escalateReason)

		actions := make([]corecheckpoint.Action, 0, len(p.Actions))
		var primaryCap string
		for i, a := range p.Actions {
			if i == 0 {
				primaryCap = a.CapabilityID
			}
			actions = append(actions, corecheckpoint.Action{
				CapabilityID: a.CapabilityID,
				Params:       a.Params,
				Reason:       a.Reason,
				EnvID:        a.EnvID,
				DependsOn:    a.DependsOn,
			})
		}

		cpOpts := featurecp.CreateOptions{
			Capability:   capability.CapabilityID(primaryCap),
			Confidence:   p.Confidence,
			Actions:      actions,
			PlanID:       planID(actions),
			AuditEventID: auditID,
			ExpiresAt:    sc.svc.checkpointExpiry(),
		}
		// Record what the planner saw, so the escalation can be replayed.
		if sc.observed != nil {
			cpOpts.WorldState = recordedWorldState(*sc.observed)
		}

		cp, err := sc.svc.cpSvc.Create(ctx,
			sc.obj.ID,
			sc.twinID,
			escalateReason,
			summary,
			options,
			cpOpts,
		)

		cpID := ""
		if err == nil {
			cpID = cp.ID
			sc.svc.supersedeOpenCheckpoints(ctx, cp)
		}

		// Update state
		sc.state.mu.Lock()
		sc.state.status.Paused = true
		cpIDCopy := cpID
		sc.state.result.CheckpointID = &cpIDCopy
		sc.state.mu.Unlock()

		// Emit checkpoint event
		sc.svc.hub.Publish(ctx, event.Event{
			Type:        event.TypeCheckpoint,
			ObjectiveID: string(sc.obj.ID),
			Payload: map[string]any{
				"checkpoint_id": cpID,
				"reason":        escalateReason,
				"loop_id":       sc.loopID,
			},
			Timestamp: time.Now().UTC(),
		})

		paused = true
	}

	// 4. Emit step completed
	sc.svc.hub.Publish(ctx, event.Event{
		Type:        event.TypeLoopStepCompleted,
		ObjectiveID: string(sc.obj.ID),
		Payload: map[string]any{
			"step":                string(loop.StepDecide),
			"escalated":           escalate,
			"refused":             verdict.Refuse,
			"adjusted_confidence": p.Confidence,
			"capability_history":  capHistory,
		},
		Timestamp: time.Now().UTC(),
	})

	return p, paused
}
