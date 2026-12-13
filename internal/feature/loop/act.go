package loop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/telemetry"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// savePlanBeforeAct stores the plan with the loop it belongs to before any of
// its actions runs (Phase 40 step 9a). A loop cut during act, by the quota or a
// restart, never reaches stepLearn, so without this row the pass that resumes
// it cannot tell which ref the plan named. Best effort, like the learn row.
func savePlanBeforeAct(ctx context.Context, sc *stepContext, p plan) {
	in, err := json.Marshal(map[string]any{"loop_id": sc.loopID, "plan": p})
	if err != nil {
		return
	}
	_ = sc.svc.store.SaveLoopIteration(ctx, storage.LoopIteration{
		ID:          fmt.Sprintf("li-act-%s-%d", sc.loopID, sc.iteration),
		ObjectiveID: string(sc.obj.ID),
		Number:      sc.iteration,
		Step:        string(loop.StepAct),
		InputJSON:   string(in),
		OutputJSON:  "{}",
		CreatedAt:   time.Now().UTC(),
	})
}

// savePlanAuditRow writes the plan to the audit log before its first action
// runs (Phase 40 step 14b): its reasoning, its actions and, when the request
// carried one, the blocker it answers. The loop reads nothing from the blocker
// here; it records what the request held. Best effort, like savePlanBeforeAct.
func savePlanAuditRow(ctx context.Context, sc *stepContext, p plan) {
	payload := map[string]any{
		"loop_id": sc.loopID, "iteration": sc.iteration,
		"reasoning": p.Reasoning, "actions": p.Actions, "confidence": p.Confidence,
	}
	if u := sc.unblock; u != nil {
		payload["blocker"] = map[string]any{"kind": u.Kind, "subject": u.Subject, "count": u.Count}
	}
	pj, err := json.Marshal(payload)
	if err != nil {
		return
	}
	now := time.Now().UTC()
	_ = sc.svc.store.SaveToolEvent(ctx, storage.ToolEvent{
		ID:          fmt.Sprintf("plan-%s-%d-%d", sc.loopID, sc.iteration, now.UnixNano()),
		ObjectiveID: string(sc.obj.ID),
		AgentID:     string(sc.agentDef.ID),
		Kind:        storage.ToolEventPlan,
		Success:     true,
		Confidence:  p.Confidence,
		Provider:    p.provider,
		Model:       p.model,
		TemplateID:  sc.obj.TemplateID,
		PayloadJSON: string(pj),
		CreatedAt:   now,
	})
}

// actionOutcome pairs an action with what it produced.
//
// stepAct returns these rather than bare results because a result cannot say
// which capability made it, and the two steps downstream both need to know:
// verify, to match a criterion's verifier against the action that was supposed
// to satisfy it, and learn, to attribute a success rate to the right
// capability.
//
// They were paired by slice index before — stepLearn read results[i] beside
// p.Actions[i] — which holds only while nothing ever skips or reorders. verify
// did not pair them at all: a criterion verified by run_tests was met if *any*
// action succeeded, so an unrelated send_message could satisfy it.
type actionOutcome struct {
	CapabilityID string
	EnvID        string
	// Params are the parameters the action ran with, so each measurement's
	// audit row can say how it was taken.
	Params map[string]any
	Result environment.ActionResult

	// Errored is true when the action could not be carried out at all — the
	// environment returned an error, or nothing could take it — as distinct
	// from one that ran and reported failure. For a verifier it is a
	// verifier_error, which says nothing about the work.
	Errored bool
	// Err is the error the environment returned, when it returned one, so
	// verify can tell a verifier that cannot measure from one that failed.
	Err error
}

// results extracts the bare results, for the callers that genuinely do not
// care which action produced which.
func results(outcomes []actionOutcome) []environment.ActionResult {
	out := make([]environment.ActionResult, 0, len(outcomes))
	for _, o := range outcomes {
		out = append(out, o.Result)
	}
	return out
}

func stepAct(ctx context.Context, sc *stepContext, p plan) []actionOutcome {
	// 1. Emit step started
	sc.svc.hub.Publish(ctx, event.Event{
		Type:        event.TypeLoopStepStarted,
		ObjectiveID: string(sc.obj.ID),
		Payload: map[string]any{
			"step":      string(loop.StepAct),
			"iteration": sc.iteration,
		},
		Timestamp: time.Now().UTC(),
	})

	outcomes := make([]actionOutcome, 0, len(p.Actions))
	successCount := 0

	// Once per pass: every action of the pass is the same twin's. When the
	// tenant cannot be told, each call fails in the gateway rather than run
	// with the empty tenant, which is served with the deployment's secret.
	tenant, tenantErr := tenantOfTwin(ctx, sc.svc.store, sc.twinID)

	for i, action := range p.Actions {
		// a. Find the environment that runs this action.
		targetEnv, routedBy := sc.svc.resolveEnv(sc.envs, action)

		// A copy, so an environment that writes into its params never writes
		// into the plan's own map, which a replay of the plan reads again.
		params := maps.Clone(action.Params)
		if params == nil {
			params = make(map[string]any)
		}

		envAdapter := ""
		if targetEnv != nil {
			envAdapter = string(targetEnv.ID())
		}
		// Whether the action could not be carried out at all, as opposed to
		// ran and reported failure.
		errored := true
		var actErr error

		// a2. The gateway charges the twin's daily capability allowance before
		// the action, runs it, and writes its audit row and its cost (Phase 39
		// step 1). What only the loop decides, the span and the unrouted
		// message, happens inside perform and runTool.
		//
		// runTool wraps a call that runs a tool, in process or on a pack's
		// server, with its one execute_tool span and names it for a stop's
		// audit record. A quota-refused or unrouted action ran no tool, so a
		// span for it would claim one did (Phase 29 Step 2 in docs/roadmap.md).
		runTool := func(ctx context.Context, run gateway.Perform) (environment.ActionResult, error) {
			actCtx, span := sc.svc.tracing().Start(ctx, "execute_tool "+action.CapabilityID,
				telemetry.Attribute{Key: telemetry.GenAIOperationName, Value: telemetry.OpExecuteTool},
				telemetry.Attribute{Key: telemetry.GenAIToolName, Value: action.CapabilityID},
				telemetry.Attribute{Key: telemetry.AttrKarakuriEnvironmentID, Value: envAdapter},
			)
			defer span.End()
			// Named for a stop's audit record, with the ref a cut
			// delegation may have left half done (Phase 37 step 5); ended
			// however the call ends.
			ref := ""
			if name := sc.svc.cutRefParam(targetEnv); name != "" {
				ref, _ = params[name].(string)
			}
			sc.state.startAction(StopAction{
				CapabilityID: action.CapabilityID,
				EnvID:        envAdapter,
				Ref:          ref,
			})
			defer sc.state.endAction()
			result, err := run(actCtx)
			if err != nil {
				// What the call reported beside its error stays: a coding
				// agent refused for quota still names the salvage ref its
				// edits went to (Phase 40 step 8).
				result.Success = false
				if result.Error == "" {
					result.Error = err.Error()
				}
			}
			if !result.Success {
				span.SetError(result.Error)
			}
			return result, err
		}
		// A pack with a server has no in-process path (ADR 028 section b):
		// an action resolved to one of its environments that the gateway did
		// not route to the server is one the server does not serve.
		gw := sc.svc.gate()
		packServed := targetEnv != nil && gw.Serves(targetEnv.Domain())
		performed := false
		perform := func(ctx context.Context) (environment.ActionResult, error) {
			performed = true

			var result environment.ActionResult
			switch {
			case packServed:
				actErr = fmt.Errorf("the server of pack %s does not serve %s; its environments do not run in process",
					targetEnv.Domain(), action.CapabilityID)
				result = environment.ActionResult{Success: false, Error: actErr.Error()}
			case targetEnv != nil:
				var err error
				result, err = runTool(ctx, func(ctx context.Context) (environment.ActionResult, error) {
					return targetEnv.Act(ctx, environment.Action{
						CapabilityID: capability.CapabilityID(action.CapabilityID),
						Params:       params,
					})
				})
				errored = err != nil
				actErr = err
			default:
				// Nothing declared it serves this capability, and the plan's
				// env_id matched nothing either. Used to silently succeed with
				// Success=true; now fails honestly so the audit trail and verify
				// step see the gap instead of treating it as work done.
				available := make([]string, 0, len(sc.envs))
				for _, env := range sc.envs {
					available = append(available, string(env.ID()))
				}

				// Which failure this is decides what an operator does about it, so
				// the message has to distinguish them rather than defaulting to
				// "no environment matches env_id" and sending whoever reads it
				// looking in the wrong place.
				var serves []string
				activeServers := 0
				if sc.svc.envReg != nil {
					for _, id := range sc.svc.envReg.ServedBy(capability.CapabilityID(action.CapabilityID)) {
						serves = append(serves, string(id))
						for _, env := range sc.envs {
							if env.ID() == id {
								activeServers++
								break
							}
						}
					}
				}

				var errMsg string
				switch {
				case len(serves) == 0:
					// Nothing anywhere claims it: the plan named a capability no
					// enabled pack serves.
					errMsg = fmt.Sprintf("no environment matches env_id=%q (available: %v)", action.EnvID, available)
				case activeServers == 0:
					// A pack to enable or an adapter to bind.
					errMsg = fmt.Sprintf("capability %q is served by %v, none of which this twin has active (available: %v)",
						action.CapabilityID, serves, available)
				default:
					// Several active environments claim it, so routing declined to
					// choose and the plan's env_id matched nothing. The pack is
					// what needs fixing; conformance names it.
					errMsg = fmt.Sprintf("capability %q is served by %v — more than one, so routing deferred to env_id=%q, which matches no active environment (available: %v)",
						action.CapabilityID, serves, action.EnvID, available)
				}

				result = environment.ActionResult{
					Success: false,
					Error:   errMsg,
					StateDelta: map[string]any{
						"capability": action.CapabilityID,
						"status":     "unrouted",
						"env_id":     action.EnvID,
						"available":  available,
						"served_by":  serves,
					},
				}
				sc.svc.hub.Publish(ctx, event.Event{
					Type:        event.TypeAdapterSkipped,
					ObjectiveID: string(sc.obj.ID),
					Payload: map[string]any{
						"capability": action.CapabilityID,
						"reason":     "unrouted",
						"env_id":     action.EnvID,
						"available":  available,
						"served_by":  serves,
					},
					Timestamp: time.Now().UTC(),
				})
			}
			return result, actErr
		}
		result, err := gw.Call(ctx, gateway.Call{
			Caller:      gateway.CallerLoop,
			TwinID:      sc.twinID,
			ObjectiveID: string(sc.obj.ID),
			AgentID:     string(sc.agentDef.ID),
			Capability:  action.CapabilityID,
			EnvID:       envAdapter,
			Unrouted:    targetEnv == nil,
			Params:      params,
			LoopID:      sc.loopID,
			// The rest of the call contract a pack's server receives (ADR
			// 028 section b). The tenant is the twin's nearest org (Phase 39
			// step 5); the action is named by its place in this pass.
			TenantID:   tenant,
			TenantErr:  tenantErr,
			Pass:       sc.iteration,
			ActionID:   fmt.Sprintf("%s-%d-%d", sc.loopID, sc.iteration, i),
			Bounds:     sc.agentDef.Authority,
			Index:      i,
			RoutedBy:   routedBy,
			Confidence: p.Confidence,
			Stamp: func(row *storage.ToolEvent, payload map[string]any) {
				sc.stampProvenance(row, p, payload)
			},
			AroundPack: runTool,
		}, perform)

		// A refusal skips the action and records why, rather than failing the
		// iteration: the loop can still make progress on whatever else it
		// planned, and the operator sees a bounded twin rather than a broken one.
		var refused *gateway.QuotaRefusal
		if errors.As(err, &refused) {
			sc.svc.reportCapabilityPressure(ctx, sc, action.CapabilityID, i, refused.Decision)
			outcomes = append(outcomes, actionOutcome{
				CapabilityID: action.CapabilityID,
				Result:       result,
				Errored:      true,
			})
			continue
		}

		// A pack's server answered instead of perform (Phase 39 step 3): it
		// was carried out, so only the gateway's error makes it errored. Left
		// at its default, stepVerify read every routed verifier as
		// verifier_error and never reached the pack's result.
		if !performed {
			errored = err != nil
			actErr = err
		}

		// d. Emit artifact_written if blobs produced
		if len(result.ArtifactSHAs) > 0 {
			sc.svc.hub.Publish(ctx, event.Event{
				Type:        event.TypeArtifactWritten,
				ObjectiveID: string(sc.obj.ID),
				Payload:     map[string]any{"shas": result.ArtifactSHAs, "capability": action.CapabilityID},
				Timestamp:   time.Now().UTC(),
			})
		}

		if result.Success {
			successCount++
		}

		// f2. An action that did something outside its declared bounds, such
		// as a push to a ref it never named (Phase 40 step 3): the gateway
		// wrote its bounds row, and the run's state keeps the first such
		// violation so reconcile can block the stream on it.
		if v := result.BoundsViolation; v != nil {
			sc.state.recordViolation(v)
		}

		// A result carrying somebody else's writing — a scraped page, a fetched
		// issue body — puts its environment into evidence for every plan
		// drafted from here on. This is the wider of the two surfaces:
		// researchEnv's observation says only whether its adapter is wired and
		// returns the pages themselves here, one step after the decision that
		// would have gated them.
		// envAdapter is empty only when nothing ran the action, and an unrouted
		// result is built by the loop with no trust on it — so WithSource's own
		// empty guard is the whole handling this needs. Substituting a
		// capability ID would put the wrong kind of identifier in a reason
		// string that tells a reviewer which environment to go and read.
		if result.Trust.IsThirdParty() {
			sc.evidence = sc.evidence.WithSource(envAdapter)
			sc.state.markReadThirdParty()
		}

		outcomes = append(outcomes, actionOutcome{
			CapabilityID: action.CapabilityID,
			EnvID:        envAdapter,
			Params:       params,
			Result:       result,
			Errored:      errored,
			Err:          actErr,
		})

		// A provider that refused for quota refuses the next action too: the
		// pass stops spending actions here (Phase 40 step 8). Read by type,
		// never by text, so an exit 1 with nothing said goes on as before.
		var quota *coreerrors.ProviderRateLimitError
		if errors.As(actErr, &quota) {
			sc.state.mu.Lock()
			sc.state.outOfQuota = true
			sc.state.retryAfter = quota.RetryAfter
			sc.state.mu.Unlock()
			break
		}
	}

	// 3. Emit step completed
	successRate := 0.0
	if len(p.Actions) > 0 {
		successRate = float64(successCount) / float64(len(p.Actions))
	}
	sc.svc.hub.Publish(ctx, event.Event{
		Type:        event.TypeLoopStepCompleted,
		ObjectiveID: string(sc.obj.ID),
		Payload: map[string]any{
			"step":         string(loop.StepAct),
			"action_count": len(p.Actions),
			"success_rate": successRate,
		},
		Timestamp: time.Now().UTC(),
	})

	return outcomes
}

// resolveEnv picks the environment that will run an action, and reports which
// of the three rules chose it.
//
// The order is deliberate. A capability exactly one environment declares it
// serves goes there whatever the plan said, because that is not a choice: the
// pack already answered it, and the planner is the one party in the exchange
// that does not know. Deferring to Action.EnvID there is what let a plan that
// wrote code without naming software.env.cli_agent reach noopEnv and report
// "unimplemented" — the model got the routing wrong, and the system treated
// its guess as authoritative. See ADR 019.
//
// EnvID still decides when the registry cannot: a capability nothing claims,
// or one two environments both claim. Ambiguity is not resolved by picking —
// conformance fails the pack that created it, and until then the plan's
// preference is better than map iteration order.
func (s *serviceImpl) resolveEnv(envs []environment.Environment, action plannedAction) (environment.Environment, string) {
	byID := func(id string) environment.Environment {
		for _, env := range envs {
			if string(env.ID()) == id {
				return env
			}
		}
		return nil
	}

	// 1. What the pack declared, narrowed to the environments this loop built.
	var claimed []environment.EnvironmentID
	if s.envReg != nil {
		claimed = s.envReg.ServedBy(capability.CapabilityID(action.CapabilityID))
		var matched []environment.Environment
		for _, id := range claimed {
			if env := byID(string(id)); env != nil {
				matched = append(matched, env)
			}
		}
		if len(matched) == 1 {
			return matched[0], "capability"
		}
		// Something serves this capability and none of it was built here: the
		// twin has not enabled that pack, or its adapter is unbound. That is a
		// missing environment, not a free choice — falling through to the
		// plan's env_id would run a capability on an environment its own pack
		// never said could run it, which is the fall-through this replaced.
		if len(matched) == 0 && len(claimed) > 0 {
			return nil, "unrouted"
		}
	}

	// 2. What the plan asked for.
	if action.EnvID != "" {
		if env := byID(action.EnvID); env != nil {
			return env, "env_id"
		}
	}

	// 3. Nothing claims it, no EnvID given, and only one environment built —
	// unambiguous.
	if action.EnvID == "" && len(envs) == 1 {
		return envs[0], "sole_env"
	}

	return nil, "unrouted"
}

// writes reports whether a capability declared that it changes something
// rather than reading it.
//
// An unknown capability is no write: one the registry has never heard of is
// one no pack declared. A tool discovered from an MCP server is never one
// either, however it declares itself: a server this codebase did not write
// sets that declaration (ADR 022).
func (s *serviceImpl) writes(capID string) bool {
	if s.capReg == nil || capability.IsMCPCapability(capability.CapabilityID(capID)) {
		return false
	}
	cap, ok := s.capReg.Get(capability.CapabilityID(capID))
	return ok && cap.Writes
}

// delegates reports whether a capability declared that it hands its task to a
// coding-agent CLI. Same trust as writes: an unknown capability and an MCP
// tool never count, since a server this codebase did not write sets that
// declaration (ADR 022).
func (s *serviceImpl) delegates(capID string) bool {
	if s.capReg == nil || capability.IsMCPCapability(capability.CapabilityID(capID)) {
		return false
	}
	cap, ok := s.capReg.Get(capability.CapabilityID(capID))
	return ok && cap.Delegates
}
