package loop

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/memory"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/telemetry"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// stepContext is passed to each step function.
type stepContext struct {
	// sleep is the wait before the one retry of a rate-limited agent call.
	// Nil means wait on the real clock; tests replace it (Phase 36).
	sleep      func(context.Context, time.Duration)
	loopID     string
	state      *loopState
	agent      coreagent.Agent
	agentDef   coreagent.Definition
	envs       []environment.Environment
	obj        objective.Objective
	twinID     string
	iteration  int
	svc        *serviceImpl
	memEntries []memory.Entry

	// evidence names the environments that have put a third party's writing in
	// front of the planner during this run — observations in stepObserve,
	// action results in stepAct. It accumulates rather than resetting per
	// iteration: material a planner has already read cannot be un-read, and the
	// act path in particular delivers its payload one step *after* the decision
	// that would have gated it, so the plan it justifies is the next one.
	evidence coreagent.Evidence

	// observed is the world state stepObserve returned this iteration — what
	// the planner saw — so an escalation can record it on the checkpoint.
	observed *loop.WorldState

	// rung is the autonomy rung the request said this run stands on, copied
	// and never inferred: empty for a one-shot run.
	rung objective.AutonomyLevel

	// resume is what the request said the cut-off pass left: the ref's
	// commits and the criteria not settled. Nil for a pass that follows no
	// cut-off one (Phase 40 step 9a).
	resume *loop.Resume
	// unblock is the blocker the request asked this pass to diagnose (step 14b).
	unblock *loop.Unblock
	// held is what the request said the provider's quota held back (Phase 53
	// step 6). Nil for a pass that follows no held one.
	held *loop.Held
	// setAside is what the request said the stream set aside (step 14d).
	setAside []loop.SetAside

	// threshold is the confidence bar stepDecide last applied, which an
	// operator's modify may have lowered below the one the agent declares.
	// The act step records it on the rows for the actions that bar let through.
	threshold float64

	// planRestored is set for an iteration that acts on a plan restored from a
	// checkpoint, whose evidence only the process that drafted it held.
	planRestored bool
}

// stampProvenance records what produced the decision a row is about: the
// columns an auditor filters on, and in the payload the agent definition and
// the bounds that were applied. Shared by the escalation and execute rows so
// the two cannot come to describe the same decision differently.
//
// risk_class is how the template's author regarded the work when the decision
// was taken; it is copied onto the row because a template can be reclassified
// afterwards.
func (sc *stepContext) stampProvenance(e *storage.ToolEvent, p plan, payload map[string]any) {
	authority := sc.agentDef.Authority
	payload["agent_definition_id"] = string(sc.agentDef.ID)
	payload["reasoning_strategy"] = string(sc.agentDef.ReasoningStrategy)
	payload["max_autonomous"] = authority.MaxAutonomousActions
	payload["confidence_threshold"] = authority.ConfidenceThreshold
	payload["effective_threshold"] = sc.threshold
	payload["requires_approval_for"] = authority.RequiresApprovalFor
	payload["risk_class"] = sc.riskClass().String()

	e.Provider = p.provider
	e.Model = p.model
	e.AnsweredModel = p.answeredModel
	e.TemplateID = sc.obj.TemplateID
	e.AutonomyRung = string(sc.rung)
}

// riskClass is the class declared by the template the objective was built from.
// The template is looked up by ID in every registered pack, since a
// cross-domain objective's template may live outside its primary domain. No
// template, or one no pack declares any more, is unclassified.
func (sc *stepContext) riskClass() objective.RiskClass {
	if sc.svc == nil {
		return objective.RiskUnclassified
	}
	if tmpl, ok := FindTemplate(sc.svc.domReg, sc.obj.TemplateID); ok {
		return tmpl.Risk
	}
	return objective.RiskUnclassified
}

func (s *serviceImpl) runLoop(ctx context.Context, loopID string, req loop.Request) {
	s.mu.RLock()
	state := s.states[loopID]
	s.mu.RUnlock()

	// 1. Fetch the full objective from storage
	obj, err := s.store.GetObjective(ctx, req.Objective.ID)
	if err != nil {
		s.finalizeLoop(ctx, state, obj, nil, false, fmt.Errorf("fetch objective: %w", err))
		return
	}

	// 2. Select agent definition. For cross-domain objectives, walk the
	// declared domains in order and pick the first pack that exposes an
	// agent. If none do, fall back to a minimal default tagged with the
	// primary domain.
	agentDef := SelectAgent(s.domReg, obj, req.Agent)

	// 3. Create the agent
	agent, err := s.factory.New(ctx, agentDef)
	if err != nil {
		s.finalizeLoop(ctx, state, obj, nil, false, fmt.Errorf("create agent: %w", err))
		return
	}
	// Every model call the loop makes goes through the agent, so charging the
	// twin's token budget here covers all four of the reflexion call sites
	// rather than only the one in stepReason.
	agent = withBudget(agent, s.budget, s.costs, obj.TwinID, obj.ID)
	// Kept separately from the coreagent.Agent it satisfies, because the
	// per-pass ceiling needs to ask what this run has spent and the interface
	// deliberately does not carry that. Nil when nothing wrapped the agent.
	metered, _ := agent.(*budgetedAgent)

	// 4. Build all environments for the domain. Fetch twin bindings so envs
	// can resolve the correct adapter instance per tenant (ADR 006).
	envs := BuildEnvironments(ctx, s.store, s.envReg, s.hub, obj)

	// 5. Set objective status to active
	_ = s.store.UpdateObjectiveStatus(ctx, obj.ID, objective.StatusActive)

	// 6. Run the iteration loop
	maxIter := req.MaxIter
	if maxIter <= 0 {
		maxIter = obj.MaxIterations
	}
	if maxIter <= 0 {
		maxIter = 50
	}

	sc := &stepContext{
		loopID:   loopID,
		state:    state,
		agent:    agent,
		agentDef: agentDef,
		envs:     envs,
		obj:      obj,
		twinID:   obj.TwinID,
		svc:      s,
		rung:     req.AutonomyRung,
		resume:   req.Resume,
		unblock:  req.Unblock,
		held:     req.Held,
		setAside: req.SetAside,
		sleep:    s.sleep,
	}

	// Whichever way the run leaves, the packs its last pass called hear that
	// the pass ended, and, when the run ended a one-shot objective or a stop
	// cancelled it, that the objective ended (Phase 39 step 4). A run paused
	// at a checkpoint has ended neither.
	defer s.signalRunEnd(ctx, sc)

	// 7. Measure each at_start baseline not measured yet, before the first
	// plan's work can move it (Phase 41 step 7).
	s.measureAtStartBaselines(ctx, sc)

	var (
		score       float64
		criteriaMet bool
		iterations  []loop.Iteration
	)

	agentName := agentDef.Name
	if agentName == "" {
		agentName = string(agentDef.ID)
	}

	for iter := 0; iter < maxIter; iter++ {
		sc.iteration = iter

		// A cancelled context is a stop from outside (Phase 37 step 3): no
		// new iteration starts on it. How the loop decides to end is
		// unchanged; finalizeLoop leaves a stopped loop as Stop stored it.
		if ctx.Err() != nil {
			s.finalizeLoop(ctx, state, obj, iterations, false, context.Cause(ctx))
			return
		}

		// Update state step
		// A spent budget pauses on a checkpoint rather than failing: it is a
		// business limit, not a fault, and the right answer is to ask a human
		// whether to keep going.
		if s.pauseIfBudgetExhausted(ctx, sc) {
			return
		}

		// The objective's own per-pass ceiling, checked in the same place and
		// for the same reason: pausing mid-iteration would leave a half-applied
		// plan — actions taken, none verified — and one iteration may overshoot
		// by whatever it spends. The alternative costs correctness.
		//
		// Unlike the twin's budget above, this raises no checkpoint and is not
		// a failure. A per-pass ceiling needs no human: the next pass starts
		// with a fresh one. The loop stops where it is and reports the score it
		// reached, so the supervisor reschedules normally and the circuit
		// breaker never sees it — an objective that ran out of money has not
		// misbehaved.
		if spent, ceiling, over := perPassCeilingReached(metered, obj); over {
			s.hub.Publish(ctx, event.Event{
				Type:        event.TypeLoopStepCompleted,
				ObjectiveID: string(obj.ID),
				Payload: map[string]any{
					"step":      "budget",
					"iteration": iter,
					"reason":    "per_reconcile_ceiling_reached",
					"spent":     spent,
					"ceiling":   ceiling,
				},
				Timestamp: time.Now().UTC(),
			})
			slog.Info("objective reached its per-pass spend ceiling; ending this pass",
				"objective", string(obj.ID), "spent", spent, "ceiling", ceiling, "iteration", iter)
			break
		}

		// Started after the budget gates, so an iteration that does no work
		// emits no span (Phase 29 Step 2 in docs/roadmap.md). Ended by hand on
		// every exit below; the ctx.Done selects and finalizeLoop stay on ctx.
		ictx, span := s.tracing().Start(ctx, "invoke_agent "+agentName,
			telemetry.Attribute{Key: telemetry.GenAIOperationName, Value: telemetry.OpInvokeAgent},
			telemetry.Attribute{Key: telemetry.GenAIAgentName, Value: agentName},
		)

		var (
			ws loop.WorldState
			p  plan
			// approvedNow is set when a person's approval is what lets p reach
			// act: it may have been waited for long enough for the bounds to
			// have changed (Phase 50).
			approvedNow bool
		)
		approved := state.takeApproved()
		sc.planRestored = approved != nil
		if approved != nil {
			// A loop restored at a checkpoint that has since been approved acts
			// on the plan that checkpoint showed. Observing and reasoning again
			// would put a plan nobody saw in front of an approval of another
			// (Phase 40 step 5). Stored as no longer paused before the actions
			// run, for the reason the approve path below gives (EB-009).
			ws, p = approved.observed, approved.plan
			approvedNow = true
			state.mu.Lock()
			state.status.Iteration = iter
			state.status.Paused = false
			state.mu.Unlock()
			s.persistState(ictx, state, false)
		} else {
			state.mu.Lock()
			state.status.Iteration = iter
			state.status.Step = loop.StepObserve
			state.mu.Unlock()

			// observe
			ws = stepObserve(ictx, sc)
			sc.observed = &ws
			iterations = append(iterations, loop.Iteration{
				Number:    iter,
				Step:      loop.StepObserve,
				Input:     nil,
				Output:    ws,
				Timestamp: time.Now().UTC(),
			})

			// reason
			state.mu.Lock()
			state.status.Step = loop.StepReason
			state.mu.Unlock()

			p = stepReason(ictx, sc, ws)
			state.recordRemedy(p.Remedy)
			inputJSON, _ := json.Marshal(ws)
			outputJSON, _ := json.Marshal(p)
			iterations = append(iterations, loop.Iteration{
				Number:    iter,
				Step:      loop.StepReason,
				Input:     string(inputJSON),
				Output:    string(outputJSON),
				Timestamp: time.Now().UTC(),
			})

			// No plan to decide on: the provider refused twice. End the run with
			// its error rather than asking a human to approve an empty plan; the
			// next pass is reconcile's decision, not the loop's.
			if p.endReason != "" {
				span.End()
				s.finalizeLoop(ctx, state, obj, iterations, false, p.endErr)
				return
			}
			// A pass given a blocker diagnoses before it acts, and its
			// diagnosis is the reasoning its plan returned (Phase 40 step
			// 14c); kept before decide, so a refused plan keeps it too.
			if sc.unblock != nil {
				state.recordDiagnosis(p.Reasoning)
			}

			// decide
			state.mu.Lock()
			state.status.Step = loop.StepDecide
			state.mu.Unlock()

			var paused bool
			p, paused = stepDecide(ictx, sc, p, nil)
			if paused {
				state.mu.Lock()
				state.status.Paused = true
				state.mu.Unlock()

				// Persist the paused state so a server restart picks up the loop
				// in the right shape (Phase 11). The decision channel itself
				// remains in-memory — a new Resume() call will recreate it.
				s.persistState(ictx, state, false)

				// Wait for resume signal. Phase 13.5: switch on Choice.
				// Approve falls through with the draft. Reject finalizes
				// the loop. Modify trims actions + runs a revise pass +
				// re-enters stepDecide once; a second escalation
				// auto-rejects to prevent ping-pong.
				var decision corecheckpoint.Decision
				select {
				case <-ctx.Done():
					span.End()
					s.finalizeLoop(ctx, state, obj, iterations, false, ctx.Err())
					return
				case decision = <-state.decisionCh:
				}

				state.mu.Lock()
				state.status.Paused = false
				state.mu.Unlock()

				approvedNow = true
				switch decision.Choice {
				case "reject":
					s.recordCheckpointTerminal(ictx, state, "rejected_at_checkpoint", decision)
					span.End()
					s.finalizeLoop(ctx, state, obj, iterations, false, fmt.Errorf("rejected_at_checkpoint"))
					return
				case "modify":
					revised, modPaused := s.applyModification(ictx, sc, p, decision)
					p = revised
					// A revision that did not pause was decided a moment ago.
					approvedNow = modPaused
					if modPaused {
						// Re-approval required. Wait once more — the
						// second escalation auto-rejects if it trips again.
						s.persistState(ictx, state, false)
						var second corecheckpoint.Decision
						select {
						case <-ctx.Done():
							span.End()
							s.finalizeLoop(ctx, state, obj, iterations, false, ctx.Err())
							return
						case second = <-state.decisionCh:
						}
						if second.Choice == corecheckpoint.ChoiceAlreadyDelivered {
							decision = second
						} else if second.Choice != "approve" {
							s.recordCheckpointTerminal(ictx, state, "modify_loop_exceeded", second)
							span.End()
							s.finalizeLoop(ctx, state, obj, iterations, false, fmt.Errorf("modify_loop_exceeded"))
							return
						}
						state.mu.Lock()
						state.status.Paused = false
						state.mu.Unlock()
					}
				}
				if decision.Choice == corecheckpoint.ChoiceAlreadyDelivered {
					span.End()
					s.endDelivered(ctx, state, obj, iterations)
					return
				}
				// approve: fall through to act with the (possibly revised) plan.

				// Stored before the actions run, which can take as long as a
				// delegated coding action is allowed: a restart in between must
				// find the decision taken, or ResumeStoredLoops waits for one that
				// was already given and nothing is pending for anyone to answer
				// (EB-009).
				s.persistState(ictx, state, false)
			}
		}

		var recheckErr error
		if approvedNow && ctx.Err() == nil {
			recheckErr = sc.recheckApproved(ictx, req.Agent, p)
		}

		// A stop that arrived while the plan was being made or decided on
		// starts none of its actions.
		if ctx.Err() != nil {
			span.End()
			s.finalizeLoop(ctx, state, obj, iterations, false, context.Cause(ctx))
			return
		}

		// Bounds that could not be checked are not acted on.
		if recheckErr != nil {
			span.End()
			s.finalizeLoop(ctx, state, obj, iterations, false, recheckErr)
			return
		}

		// The bounds refused the plan, here, in a modify's re-decide or in the
		// re-check of an approved plan: the run ends at this iteration with
		// nothing carried into act.
		state.mu.RLock()
		refused := state.refused
		state.mu.RUnlock()
		if refused {
			span.End()
			s.finalizeLoop(ctx, state, obj, iterations, false, nil)
			return
		}

		// act
		state.mu.Lock()
		state.status.Step = loop.StepAct
		state.mu.Unlock()

		savePlanBeforeAct(ictx, sc, p)
		savePlanAuditRow(ictx, sc, p)
		results := stepAct(ictx, sc, p)
		iterations = append(iterations, loop.Iteration{
			Number:    iter,
			Step:      loop.StepAct,
			Input:     p,
			Output:    results,
			Timestamp: time.Now().UTC(),
		})

		// An action's provider refused for quota: verifying would spend the
		// quota that is out, so the run ends here and reconcile defers the
		// pass (Phase 40 step 8).
		state.mu.RLock()
		outOfQuota := state.outOfQuota
		state.mu.RUnlock()
		if outOfQuota {
			span.End()
			s.finalizeLoop(ctx, state, obj, iterations, false, nil)
			return
		}

		// verify
		state.mu.Lock()
		state.status.Step = loop.StepVerify
		state.mu.Unlock()

		score, criteriaMet = stepVerify(ictx, sc, results)
		iterations = append(iterations, loop.Iteration{
			Number:    iter,
			Step:      loop.StepVerify,
			Input:     results,
			Output:    score,
			Timestamp: time.Now().UTC(),
		})

		state.mu.Lock()
		state.status.CriteriaMet = score
		state.criteria = slices.Clone(sc.obj.SuccessCriteria)
		state.mu.Unlock()

		// learn
		state.mu.Lock()
		state.status.Step = loop.StepLearn
		state.mu.Unlock()

		stepLearn(ictx, sc, ws, p, results, score)

		// Persist progress at iteration boundary so a server crash never loses
		// more than one iteration of work (Phase 11).
		s.persistState(ictx, state, false)

		span.End()
		s.signalPassEnded(ctx, sc)
		// Every required criterion met, which an optional one beside them can
		// leave short of a 1.0 score.
		if criteriaMet {
			break
		}
	}

	s.finalizeLoop(ctx, state, obj, iterations, criteriaMet, nil)
}

// endDelivered ends a run a person answered already_delivered: the work is
// there already, so it ends as done, acting on nothing and recording no
// rejection (EB-002).
func (s *serviceImpl) endDelivered(ctx context.Context, state *loopState, obj objective.Objective, iterations []loop.Iteration) {
	state.mu.Lock()
	state.status.Paused = false
	state.delivered = true
	state.mu.Unlock()
	s.finalizeLoop(ctx, state, obj, iterations, false, nil)
}

// endRestoredDelivered is that ending for a loop paused across a restart. It
// does not replay the run: observing and planning again could only fail it, or
// make a plan to throw away. The packs are told as a returning runner tells
// them, and what the run had settled is put back so the ending keeps it.
func (s *serviceImpl) endRestoredDelivered(ctx context.Context, state *loopState, stored loop.State) {
	obj := state.request.Objective
	if current, err := s.store.GetObjective(ctx, stored.ObjectiveID); err == nil {
		obj = current
	}
	state.mu.Lock()
	state.criteria = stored.Criteria
	state.violation = stored.BoundsViolation
	state.planRefused = stored.PlanRefusedReason
	state.remedy = stored.Remedy
	state.diagnosis = stored.Diagnosis
	state.mu.Unlock()
	s.endDelivered(ctx, state, obj, nil)
	s.signalRunEnd(ctx, &stepContext{
		svc: s, state: state, loopID: state.id, obj: obj, twinID: obj.TwinID,
		iteration: stored.Iteration,
	})
}

// applyModification realizes a Decision.Choice="modify" against the
// current draft (Phase 13.5):
//
//  1. Drops any actions matching Modifications.RemovedActions (one
//     match per ID; duplicates after the first match are kept so the
//     operator can drop a single occurrence of a repeated capability).
//  2. Runs stepReasonRevise with the operator note + AddedConstraints
//     as critique input. Never-regress: the trimmed draft is returned
//     on any revise failure.
//  3. Re-enters stepDecide. If the revised plan still trips bounds
//     (modPaused=true), the caller waits for one more approve/reject
//     and auto-rejects on anything else.
//
// Returns the revised plan and whether re-approval is required.
func (s *serviceImpl) applyModification(ctx context.Context, sc *stepContext, draft plan, decision corecheckpoint.Decision) (plan, bool) {
	draft = trimRemovedActions(draft, decision.Modifications)
	revised, applied := stepReasonRevise(ctx, sc, draft, decision)
	revised, paused := stepDecide(ctx, sc, revised, decision.Modifications)

	sc.svc.hub.Publish(ctx, event.Event{
		Type:        event.TypeLoopStepCompleted,
		ObjectiveID: string(sc.obj.ID),
		Payload: map[string]any{
			"step":                  "modify",
			"iteration":             sc.iteration,
			"modify_revise_applied": applied,
			"modify_re_escalated":   paused,
			"plan_action_count":     len(revised.Actions),
			"confidence":            revised.Confidence,
		},
		Timestamp: time.Now().UTC(),
	})
	return revised, paused
}

// trimRemovedActions drops each capability ID in Modifications.RemovedActions
// from the draft exactly once (Phase 13.5). Duplicates after the first
// match are kept so an operator can drop a single occurrence of a
// repeated capability. Returns the draft unchanged when mods is nil or
// RemovedActions is empty.
func trimRemovedActions(p plan, mods *corecheckpoint.Modifications) plan {
	if mods == nil || len(mods.RemovedActions) == 0 {
		return p
	}
	remove := make(map[string]int, len(mods.RemovedActions))
	for _, id := range mods.RemovedActions {
		remove[id]++
	}
	kept := make([]plannedAction, 0, len(p.Actions))
	newIndex := make(map[int]int, len(p.Actions))
	for i, a := range p.Actions {
		if n, ok := remove[a.CapabilityID]; ok && n > 0 {
			remove[a.CapabilityID] = n - 1
			continue
		}
		newIndex[i] = len(kept)
		kept = append(kept, a)
	}
	renumberDependsOn(p, kept, newIndex)
	p.Actions = kept
	return p
}

// renumberDependsOn rewrites the explicit DependsOn of each kept action after
// a checkpoint removed others. newIndex maps an old index to its new one. A
// reference to a kept action is renumbered; a reference to a removed action is
// replaced by that action's own dependencies, followed through further removed
// actions. An action without the field stays without it; one with it keeps it,
// possibly as an explicit empty list. The caller's slices are not mutated.
func renumberDependsOn(old plan, kept []plannedAction, newIndex map[int]int) {
	deps := old.resolvedDependencies()
	for i, a := range old.Actions {
		ni, ok := newIndex[i]
		if !ok || a.DependsOn == nil {
			continue
		}
		renumbered := []int{}
		seen := map[int]bool{}
		var walk func(ref int)
		walk = func(ref int) {
			if n, ok := newIndex[ref]; ok {
				if !seen[n] {
					seen[n] = true
					renumbered = append(renumbered, n)
				}
				return
			}
			if ref < 0 || ref >= i {
				return
			}
			for _, d := range deps[ref] {
				walk(d)
			}
		}
		for _, ref := range *a.DependsOn {
			walk(ref)
		}
		sort.Ints(renumbered)
		kept[ni].DependsOn = &renumbered
	}
}

// recordCheckpointTerminal writes an audit row marking a checkpoint
// resolution that terminates the loop (Phase 13.5). reason is one of
// "rejected_at_checkpoint" or "modify_loop_exceeded".
func (s *serviceImpl) recordCheckpointTerminal(ctx context.Context, state *loopState, reason string, d corecheckpoint.Decision) {
	state.mu.RLock()
	objID := state.status.ObjectiveID
	state.mu.RUnlock()
	payload, _ := json.Marshal(map[string]any{
		"reason":   reason,
		"choice":   d.Choice,
		"note":     d.Note,
		"approver": d.Approver,
	})
	_ = s.store.SaveToolEvent(ctx, storage.ToolEvent{
		ID:               fmt.Sprintf("audit-%d", time.Now().UnixNano()),
		ObjectiveID:      string(objID),
		Kind:             storage.ToolEventRejection,
		EscalationReason: reason,
		Approver:         d.Approver,
		PayloadJSON:      string(payload),
		Success:          false,
	})
}

// recordRunEnd writes the storage.ToolEventRunEnd audit row (Phase 38 step 1):
// how the run ended and every criterion with its state, reason and settlement.
// The hub is not stored, so without this row the record of what a run was
// required to do and did not would end with the process. Its payload is
// {loop_id, objective_id, status, outcome, criteria_met, criteria,
// retry_after?, error?}, criteria in objective.Criterion's JSON form and
// retry_after in loop.State's (nanoseconds), set only when the provider said
// how long its quota is out. A failed write is logged and changes nothing
// about the run.
func (s *serviceImpl) recordRunEnd(ctx context.Context, loopID string, obj objective.Objective, status objective.ObjectiveStatus, outcome loop.RunOutcome, criteriaMet bool, criteria []objective.Criterion, retryAfter time.Duration, runErr error) {
	if criteria == nil {
		criteria = []objective.Criterion{}
	}
	payload := map[string]any{
		"loop_id":      loopID,
		"objective_id": string(obj.ID),
		"status":       string(status),
		"outcome":      string(outcome),
		"criteria_met": criteriaMet,
		"criteria":     criteria,
	}
	if retryAfter > 0 {
		payload["retry_after"] = retryAfter
	}
	if runErr != nil {
		payload["error"] = runErr.Error()
	}
	pj, err := json.Marshal(payload)
	if err != nil {
		slog.Warn("could not encode the run end audit row", "objective", string(obj.ID), "loop", loopID, "error", err)
		return
	}
	now := time.Now().UTC()
	if err := s.store.SaveToolEvent(ctx, storage.ToolEvent{
		ID:          fmt.Sprintf("run-end-%s-%d", loopID, now.UnixNano()),
		ObjectiveID: string(obj.ID),
		Kind:        storage.ToolEventRunEnd,
		TemplateID:  obj.TemplateID,
		Success:     criteriaMet && runErr == nil,
		PayloadJSON: string(pj),
		CreatedAt:   now,
	}); err != nil {
		slog.Warn("could not write the run end audit row", "objective", string(obj.ID), "loop", loopID, "error", err)
	}
}

func (s *serviceImpl) finalizeLoop(ctx context.Context, state *loopState, obj objective.Objective, iterations []loop.Iteration, criteriaMet bool, runErr error) {
	// A stop took this loop's ending and stored it before cancelling: the
	// cancel the runner is unwinding from is not a failure, and nothing here
	// may write over it, publish objective.failed, or touch the objective.
	state.mu.Lock()
	if state.stoppedBy != "" {
		state.mu.Unlock()
		return
	}
	state.ended = true
	refused, delivered := state.refused, state.delivered
	outOfQuota, retryAfter := state.outOfQuota, state.retryAfter
	state.mu.Unlock()

	finalStatus := objective.StatusCompleted
	evtType := event.TypeObjectiveCompleted

	if runErr != nil || (!criteriaMet && !delivered) {
		finalStatus = objective.StatusFailed
		evtType = event.TypeObjectiveFailed
	}

	// How the run ended, recorded apart from the criterion states: a run that
	// stopped without meeting its criteria — out of iterations, or at its
	// per-pass ceiling — has ended, and its verifiers' states stand as they
	// settled them.
	outcome := loop.RunBudgetSpent
	switch {
	case runErr != nil:
		outcome = loop.RunErrored
	case refused:
		// The bounds did what they were declared to do; no error is stored,
		// because reconcile reads that field as the run's failure.
		outcome = loop.RunRefusedByBounds
	case outOfQuota:
		// Not an error either: the retry-after on the row, not an error
		// text, is what reconcile defers the pass by.
		outcome = loop.RunWaitingForQuota
	case delivered:
		outcome = loop.RunAlreadyDelivered
	case criteriaMet:
		outcome = loop.RunConverged
	}

	// A standing objective has no terminal state to be put into. "Completed"
	// would say the work is over on something whose whole point is that it
	// never is, and "failed" would say the same about a single unlucky pass.
	// The supervisor owns those transitions: it writes `converged` when
	// desired and actual agree, and leaves the objective active — with the
	// failure counted, and the circuit breaker deciding when the count is
	// enough to stop — when they do not.
	//
	// The loop's own result still reports what this run achieved. Only the
	// objective row is left alone.
	if obj.ID != "" && !obj.IsStanding() {
		_ = s.store.UpdateObjectiveStatus(ctx, obj.ID, finalStatus)
	}

	state.mu.RLock()
	readThirdParty := state.readThirdParty
	state.mu.RUnlock()
	result := loop.Result{
		LoopID:         state.id,
		ObjectiveID:    obj.ID,
		Status:         finalStatus,
		Iterations:     iterations,
		ReadThirdParty: readThirdParty,
	}

	state.mu.Lock()
	// The supervisor reads what a person decided through this ID (EB-013).
	result.CheckpointID = state.result.CheckpointID
	state.result = result
	state.outcome = outcome
	state.status.Step = loop.StepLearn
	if runErr != nil {
		state.runErr = runErr.Error()
	}
	state.mu.Unlock()

	if obj.ID != "" {
		state.mu.RLock()
		criteria := slices.Clone(state.criteria)
		state.mu.RUnlock()
		// Every criterion as the last verify step left it, with how it was
		// settled, so "the check ran and failed" and "the check never ran"
		// are told apart once the run is over (Phase 38).
		payload := map[string]any{"loop_id": state.id, "criteria_met": criteriaMet, "criteria": criteria}
		if runErr != nil {
			payload["error"] = runErr.Error()
		}
		s.recordRunEnd(ctx, state.id, obj, finalStatus, outcome, criteriaMet, criteria, retryAfter, runErr)
		// Persist the terminal state last (Phase 11): Completed=true keeps it
		// out of the ListActiveLoopStates set used by the restart-resume path,
		// and it is what a caller waits on, so every write of the run is done
		// before it is readable.
		s.persistState(ctx, state, true)
		s.hub.Publish(ctx, event.Event{
			Type:        evtType,
			ObjectiveID: string(obj.ID),
			Payload:     payload,
			Timestamp:   time.Now().UTC(),
		})
		return
	}
	s.persistState(ctx, state, true)
}
