package loop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sync"
	"sync/atomic"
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
		// Beside the requested id above; empty when the response named none.
		AnsweredModel: p.answeredModel,
		TemplateID:    sc.obj.TemplateID,
		PayloadJSON:   string(pj),
		CreatedAt:     now,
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
	// Skipped is true when the action never ran because one it depends on
	// failed. It is Errored too, and no criterion counts it as a run.
	Skipped bool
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

	// Once per pass: every action of the pass is the same twin's. When the
	// tenant cannot be told, each call fails in the gateway rather than run
	// with the empty tenant, which is served with the deployment's secret.
	tenant, tenantErr := tenantOfTwin(ctx, sc.svc.store, sc.twinID)

	// Phase 48 step 2: an action starts once what it depends on has finished,
	// and at most ceiling run at once. Each action's slot in the three slices
	// below is its index in the plan, so the outcomes, and with them the
	// iteration record, keep plan order whatever order the actions finish in.
	n := len(p.Actions)
	ceiling := actionsAtOnce(sc.obj.Description, sc.svc.maxParallelActions)
	deps := p.resolvedDependencies()
	done := make([]chan struct{}, n)
	for i := range done {
		done[i] = make(chan struct{})
	}
	produced := make([]bool, n)
	slots := make([]actionOutcome, n)
	failed := make([]bool, n) // read only after done[i] is closed
	// Which of the failed ones may have written all the same (Phase 55); read
	// as failed is.
	unknown := make([]bool, n)
	// Set for an action refused for quota after another one was; each slot is
	// written by its own goroutine and read after wg.Wait.
	laterRefusal := make([]bool, n)
	var outOfQuota atomic.Bool
	var evidenceMu sync.Mutex

	// audited holds an action's audit row back until every earlier action has
	// finished, so the rows are written in plan order. Every earlier action
	// has been given its slot before this one, so none waits on a later one.
	audited := func(i int) func(write func()) {
		return func(write func()) {
			for j := 0; j < i; j++ {
				<-done[j]
			}
			write()
		}
	}

	runAction := func(i int, action plannedAction) actionOutcome {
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
			running := StopAction{
				CapabilityID: action.CapabilityID,
				EnvID:        envAdapter,
				Ref:          ref,
			}
			sc.state.startAction(running)
			defer sc.state.endActionOf(running)
			result, err := run(actCtx)
			// A provider that refused for quota refuses the next action too: the
			// pass stops spending actions here (Phase 40 step 8). Read by type,
			// never by text, so an exit 1 with nothing said goes on as before.
			// Noted here and not after gw.Call, which returns only once every
			// earlier action has finished and the audit row is written.
			var quota *coreerrors.ProviderRateLimitError
			if errors.As(err, &quota) {
				sc.state.mu.Lock()
				sc.state.outOfQuota = true
				// The longest wait any refusal named: one that names no reset
				// never erases it.
				sc.state.retryAfter = max(sc.state.retryAfter, quota.RetryAfter)
				sc.state.mu.Unlock()
				// Phase 48 step 4: an action already running when another was
				// refused is not a failure of its own. Its audit row, written by
				// the gateway, still says the call was refused.
				laterRefusal[i] = outOfQuota.Swap(true)
			}
			if err != nil {
				// What the call reported beside its error stays: a coding
				// agent refused for quota still names the salvage ref its
				// edits went to (Phase 40 step 8).
				result.Success = false
				if result.Error == "" {
					result.Error = err.Error()
				}
			}
			if result.OutcomeUnknown {
				result.Success = false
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
					sent := ctx.Err() == nil
					res, err := targetEnv.Act(ctx, environment.Action{
						CapabilityID: capability.CapabilityID(action.CapabilityID),
						Params:       params,
					})
					if sent && cutByContext(ctx, err) && sc.svc.changesOutside(action.CapabilityID) {
						res.OutcomeUnknown = true
					}
					return res, err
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
			// Read by the gateway's own timeout alone.
			ChangesOutside: sc.svc.changesOutside(action.CapabilityID),
			EnvID:          envAdapter,
			Unrouted:       targetEnv == nil,
			Params:         params,
			LoopID:         sc.loopID,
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
			InOrder:    audited(i),
		}, perform)

		// A refusal skips the action and records why, rather than failing the
		// iteration: the loop can still make progress on whatever else it
		// planned, and the operator sees a bounded twin rather than a broken one.
		var refused *gateway.QuotaRefusal
		if errors.As(err, &refused) {
			sc.svc.reportCapabilityPressure(ctx, sc, action.CapabilityID, i, refused.Decision)
			return actionOutcome{
				CapabilityID: action.CapabilityID,
				Result:       result,
				Errored:      true,
			}
		}

		// A pack's server answered instead of perform (Phase 39 step 3): it
		// was carried out, so only the gateway's error makes it errored. Left
		// at its default, stepVerify read every routed verifier as
		// verifier_error and never reached the pack's result.
		if !performed {
			errored = err != nil
			actErr = err
		}

		sc.recordAgentRuns(ctx, action.CapabilityID, result.AgentRuns)

		// d. Emit artifact_written if blobs produced
		if len(result.ArtifactSHAs) > 0 {
			sc.svc.hub.Publish(ctx, event.Event{
				Type:        event.TypeArtifactWritten,
				ObjectiveID: string(sc.obj.ID),
				Payload:     map[string]any{"shas": result.ArtifactSHAs, "capability": action.CapabilityID},
				Timestamp:   time.Now().UTC(),
			})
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
			evidenceMu.Lock()
			sc.evidence = sc.evidence.WithSource(envAdapter)
			evidenceMu.Unlock()
			sc.state.markReadThirdParty()
		}

		return actionOutcome{
			CapabilityID: action.CapabilityID,
			EnvID:        envAdapter,
			Params:       params,
			Result:       result,
			Errored:      errored,
			Err:          actErr,
		}
	}

	// The dispatcher takes the actions in plan order: it waits for what the
	// action depends on, then for a slot, and only then starts it. A ceiling
	// of one therefore runs the plan exactly in order, and no action waits on
	// a later one.
	var wg sync.WaitGroup
	sem := make(chan struct{}, ceiling)
dispatch:
	for i, action := range p.Actions {
		skippedFor := -1
		for _, d := range deps[i] {
			<-done[d]
			// An absent depends_on only orders the action after the one before
			// it, as a plan always ran; a plan that names its dependencies is
			// the one that means "do not run this if that failed".
			if failed[d] && action.DependsOn != nil && skippedFor < 0 {
				skippedFor = d
			}
		}
		// Phase 48 step 3: an earlier action whose declared paths overlap this
		// one's finishes first. Waiting in plan order means no action waits on
		// a later one. This is not a dependency: a failed overlapping action
		// does not skip this one, only depends_on does that.
		for j := 0; j < i; j++ {
			if pathsOverlap(p.Actions[j].Paths, action.Paths) {
				<-done[j]
			}
		}
		// Phase 48 step 4: out of quota stops new starts, not running work. An
		// action that depends on the refused one is not a failure of its own,
		// so it gets no skipped outcome either: nothing further is reported.
		// The same holds for one whose dependency failed for another reason:
		// the pass ends waiting for quota, so what was not reached has no
		// outcome.
		if outOfQuota.Load() {
			break dispatch
		}
		if skippedFor >= 0 {
			slots[i] = actionOutcome{
				CapabilityID: action.CapabilityID,
				EnvID:        action.EnvID,
				Params:       action.Params,
				Errored:      true,
				Skipped:      true,
				Err:          fmt.Errorf("skipped: it depends on action %d, which failed", skippedFor),
			}
			if unknown[skippedFor] {
				slots[i].Err = fmt.Errorf("skipped: it depends on action %d, whose outcome is unknown", skippedFor)
			}
			slots[i].Result = environment.ActionResult{Success: false, Error: slots[i].Err.Error()}
			produced[i], failed[i] = true, true
			close(done[i])
			continue
		}

		sem <- struct{}{}
		if outOfQuota.Load() {
			// A provider that refused for quota refuses the next action too
			// (Phase 40 step 8): nothing further starts, even in a free slot.
			<-sem
			break dispatch
		}
		produced[i] = true
		wg.Add(1)
		go func(i int, action plannedAction) {
			defer wg.Done()
			defer close(done[i])
			defer func() { <-sem }()
			out := runAction(i, action)
			slots[i] = out
			failed[i] = out.Errored || !out.Result.Success
			unknown[i] = out.Result.OutcomeUnknown
		}(i, action)
	}
	wg.Wait()

	outcomes := make([]actionOutcome, 0, n)
	successCount := 0
	for i := range slots {
		if !produced[i] || laterRefusal[i] {
			continue
		}
		outcomes = append(outcomes, slots[i])
		if slots[i].Result.Success {
			successCount++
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

// changesOutside reports whether a cut call of a capability may have changed
// something outside the process. A tool discovered from an MCP server always
// may, whatever its server declares (ADR 022).
func (s *serviceImpl) changesOutside(capID string) bool {
	if capability.IsMCPCapability(capability.CapabilityID(capID)) {
		return true
	}
	if s.capReg == nil {
		return false
	}
	cap, ok := s.capReg.Get(capability.CapabilityID(capID))
	return ok && cap.ChangesOutside
}

// cutByContext reports whether err says a call ended by deadline or
// cancellation. A stop cancels with its own cause, which an HTTP client returns
// instead of context.Canceled.
func cutByContext(ctx context.Context, err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		(err != nil && ctx.Err() != nil && errors.Is(err, context.Cause(ctx)))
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
