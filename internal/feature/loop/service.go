// Package loop implements the Karakuri autonomous reasoning loop.
package loop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/telemetry"
	featureart "github.com/bsenel/karakuri/internal/feature/artifact"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	featurememory "github.com/bsenel/karakuri/internal/feature/memory"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/storage"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// Service drives the observe→reason→decide→act→verify→learn loop.
type Service interface {
	Run(ctx context.Context, req loop.Request) (loop.Result, error)
	Resume(ctx context.Context, loopID string, decision corecheckpoint.Decision) (loop.Result, error)
	Status(ctx context.Context, loopID string) (loop.Status, error)
	// ResumeCheckpoint delivers a decision to whichever loop is waiting on
	// the given checkpoint, reporting whether one was. It satisfies
	// checkpoint.LoopResumer, which is how resolving a checkpoint unblocks
	// the loop that raised it.
	ResumeCheckpoint(ctx context.Context, checkpointID string, decision corecheckpoint.Decision) (bool, error)
	// ResumeStoredLoops re-launches non-completed loops persisted by a
	// previous server process. Bootstrap calls this once at startup so loops
	// continue across server restarts (Phase 11).
	ResumeStoredLoops(ctx context.Context) error
	// Stop ends a loop on behalf of principal, for reason, and reports what
	// it found (Phase 37 step 3). An unknown loop is not an error: it is
	// reported as StopFoundUnknown.
	Stop(ctx context.Context, loopID, principal, reason string) (StopResult, error)
}

type loopState struct {
	id         string
	status     loop.Status
	result     loop.Result
	decisionCh chan corecheckpoint.Decision
	request    loop.Request // captured for durable replay on server restart
	// outcome is how the run ended, set when it is finalized, and criteria
	// are the states the last verify step settled. Persisted apart, so one is
	// never read as the other.
	outcome  loop.RunOutcome
	criteria []objective.Criterion
	// answered is set when a loop that was paused before a restart is replayed
	// with the decision on the checkpoint it raised then. stepDecide takes it
	// at the replay's first decide so that checkpoint, and not a new one, is
	// the one the runner reads the decision for.
	answered bool
	// refused is set when stepDecide refuses the plan because the bounds'
	// action limits refuse it (Phase 40 step 7). The runner ends the run at
	// that iteration and finalizeLoop names it refused_by_bounds: nothing
	// failed, so it is not an error.
	refused bool
	// delivered is set when a person answered a checkpoint already_delivered.
	// The run ends completed with its criteria as the verifiers left them.
	delivered bool
	// outOfQuota is set when stepAct finds an action refused by its provider
	// for quota (Phase 40 step 8); retryAfter is how long that provider asked
	// to wait, zero when it did not say. The runner ends the run at that
	// action and finalizeLoop names it waiting_for_quota: not an error,
	// reconcile defers the pass until the quota returns.
	outOfQuota bool
	retryAfter time.Duration
	// approved is the plan a restored loop's checkpoint showed, set when that
	// checkpoint is approved after the restart. The runner takes it at its
	// first iteration and acts on it without observing or reasoning, so the
	// approval runs the plan it was given for (Phase 40 step 5).
	approved *approvedPlan
	runErr   string // the text of the error the run ended with, persisted for reconcile
	// violation is the first bounds violation an action result of the run
	// carried (Phase 40 step 3), persisted so reconcile blocks the stream on
	// it.
	violation *environment.BoundsViolation
	// planRefused is the reason the bounds refused the run's first refused
	// plan (Phase 40 step 14a), persisted so reconcile can raise plan_refused.
	planRefused string
	// remedy is the fix the run's planner named for its blocker (Phase 40
	// step 14b), persisted so reconcile can keep it once the blocker clears.
	remedy string
	// diagnosis is the reasoning of the run's first plan when the request
	// carried a blocker (Phase 40 step 14c), persisted so reconcile records
	// what each attempt found.
	diagnosis string

	// readThirdParty is set once an observation or an action result of the
	// run carried Trust third_party, and stays set (Phase 46, ADR 021).
	readThirdParty bool
	// ended is set when finalizeLoop takes the run's own ending, and stoppedBy
	// and stopReason when Stop takes it instead (Phase 37 step 3). Whichever
	// is set first under mu is the ending; the other then changes nothing.
	ended      bool
	stoppedBy  string
	stopReason string
	// done are the actions an environment has run to an answer, and acting
	// the one it is running now, nil between actions, so a stop can say what
	// the run had done and what it cut (Phase 37 step 5). In memory only: a
	// loop stopped from its stored row alone reports none.
	done   []StopAction
	acting []StopAction
	mu     sync.RWMutex
	// persistMu holds a snapshot and its write together, so a runner's write
	// read before a stop cannot land after the stop's and reopen the row.
	persistMu sync.Mutex
}

// recordViolation keeps the run's first bounds violation; a later one adds
// its own audit row but does not replace the reason the stream blocks on.
func (ls *loopState) recordViolation(v *environment.BoundsViolation) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.violation == nil {
		ls.violation = v
	}
}

// recordPlanRefusal keeps the reason of the run's first refused plan.
func (ls *loopState) recordPlanRefusal(reason string) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.planRefused == "" {
		ls.planRefused = reason
	}
}

// recordRemedy keeps the remedy a plan of the run named (Phase 40 step 14b);
// a later plan that names one replaces it, because that is the fix the run
// applied last, and a plan that names none leaves it as it was. Text kept for
// recall only: nothing in the loop reads it to decide.
func (ls *loopState) recordRemedy(remedy string) {
	if remedy == "" {
		return
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.remedy = remedy
}

// markReadThirdParty records that the run read third-party text. It is called
// at the two sites that already put a source into the run's evidence.
func (ls *loopState) markReadThirdParty() {
	if ls == nil {
		return
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.readThirdParty = true
}

// recordDiagnosis keeps the reasoning of the run's first plan.
func (ls *loopState) recordDiagnosis(reasoning string) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.diagnosis == "" {
		ls.diagnosis = reasoning
	}
}

// stopped reports whether a stop has taken this loop's ending.
func (ls *loopState) stopped() bool {
	ls.mu.RLock()
	defer ls.mu.RUnlock()
	return ls.stoppedBy != ""
}

// finished reports whether the run has taken its own ending.
func (ls *loopState) finished() bool {
	ls.mu.RLock()
	defer ls.mu.RUnlock()
	return ls.ended
}

// markStopped takes the loop's ending for a stop, unless the loop has already
// ended (or evenIfEnded is set, for a watch whose pass ended while the watch
// goes on). It returns the checkpoint the loop was waiting at, if any, and
// whether the stop took the ending.
func (ls *loopState) markStopped(principal, reason string, evenIfEnded bool) (string, bool) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if ls.stoppedBy != "" || (ls.ended && !evenIfEnded) {
		return "", false
	}
	cpID := ""
	if ls.status.Paused && ls.result.CheckpointID != nil {
		cpID = *ls.result.CheckpointID
	}
	ls.stoppedBy, ls.stopReason = principal, reason
	stoppedAt := time.Now().UTC()
	ls.status.Stopped, ls.status.StoppedBy, ls.status.StopReason, ls.status.StoppedAt = true, principal, reason, &stoppedAt
	ls.outcome = loop.RunStopped
	ls.runErr = ""
	ls.result.Status = objective.StatusStopped
	ls.status.Paused = false
	return cpID, true
}

// startAction records that an environment has started running a. A nil
// state, a step run outside a loop, records nothing.
func (ls *loopState) startAction(a StopAction) {
	if ls == nil {
		return
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.acting = append(ls.acting, a)
}

// endActionOf records that a, one of the actions in flight, has returned.
// Under a ceiling above 1 several run at once, so the one that ended is named
// rather than assumed to be the last one started.
func (ls *loopState) endActionOf(a StopAction) {
	if ls == nil {
		return
	}
	ls.mu.Lock()
	defer ls.mu.Unlock()
	for i, in := range ls.acting {
		if in == a {
			ls.done = append(ls.done, in)
			ls.acting = append(ls.acting[:i], ls.acting[i+1:]...)
			return
		}
	}
}

// actions returns the actions that have returned and a copy of the first one
// still in flight, if any. The one in flight is not known to have ended: a
// stop cancels it and does not wait for it.
func (ls *loopState) actions() ([]StopAction, *StopAction) {
	ls.mu.RLock()
	defer ls.mu.RUnlock()
	done := append([]StopAction{}, ls.done...)
	if len(ls.acting) == 0 {
		return done, nil
	}
	cut := ls.acting[0]
	cut.Ended = StopActionEndedUnknown
	return done, &cut
}

// takeAnswered reports whether the replay is still owed the decision on the
// checkpoint it raised before the restart, and clears it: one stored
// checkpoint answers one pause.
func (ls *loopState) takeAnswered() bool {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	answered := ls.answered
	ls.answered = false
	return answered
}

// approvedPlan is a plan a checkpoint showed, with the world state it was
// made from.
type approvedPlan struct {
	plan     plan
	observed loop.WorldState
}

// takeApproved returns the approved plan the runner is still owed, if any,
// and clears it: one approval runs its plan once.
func (ls *loopState) takeApproved() *approvedPlan {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	approved := ls.approved
	ls.approved = nil
	return approved
}

// planShownAt reads back the plan checkpoint cpID showed. It reports false
// when the checkpoint cannot be read or recorded no plan: a row written before
// checkpoints named their plan, or one that approves none (a budget pause).
func (s *serviceImpl) planShownAt(ctx context.Context, cpID string) (approvedPlan, bool) {
	cp, err := s.store.GetCheckpoint(ctx, cpID)
	if err != nil || cp.PlanID == "" {
		return approvedPlan{}, false
	}
	p := plan{Confidence: cp.Confidence}
	for _, a := range cp.Actions {
		p.Actions = append(p.Actions, plannedAction{
			CapabilityID: a.CapabilityID,
			Params:       a.Params,
			Reason:       a.Reason,
			EnvID:        a.EnvID,
			DependsOn:    a.DependsOn,
		})
	}
	approved := approvedPlan{plan: p}
	if cp.WorldState != nil {
		approved.observed = *cp.WorldState
	}
	return approved, true
}

type serviceImpl struct {
	store   storage.StorageAdapter
	factory *platformagent.Factory
	capReg  *capability.Registry
	envReg  *environment.Registry
	memSvc  *featurememory.Service
	cpSvc   *featurecp.Service
	artSvc  *featureart.Service
	hub     *event.Hub
	otel    *observability.OTel
	domReg  *domain.Registry

	// budget bounds each twin's model spend. Nil means unmetered, which is
	// what a caller that has not configured quotas gets.
	budget karakuriquota.TokenBudget

	// quota enforces the per-capability daily allowance, and costs records what
	// the work spent. Both zero-valued on a caller that configured neither.
	quota karakuriquota.Deps
	costs *karakuriquota.Recorder

	// gateway is the one path a tool call takes (Phase 39 step 1, ADR 028):
	// stepAct hands it every routed action. Read it through gate().
	gateway *gateway.Gateway

	// tracer opens the invoke_agent and execute_tool spans. Nil means no
	// tracing; read it through tracing() rather than directly.
	tracer telemetry.Tracer

	// sleep is handed to every stepContext as its wait before the one retry
	// of a rate-limited agent call. Nil waits on the real clock; tests
	// replace it (Phase 36).
	sleep func(context.Context, time.Duration)

	// checkpointTTL is how long a checkpoint this loop creates may wait for
	// an answer. Zero means it carries no expiry.
	checkpointTTL time.Duration

	// maxParallelActions bounds how many of a plan's actions run at once
	// (Phase 48 step 2, loop.max_parallel_actions). Zero means 1.
	maxParallelActions int

	// reasonTimeout is the one deadline for the model calls of a reason step
	// (Phase 51, loop.reason_timeout_seconds). Zero means none.
	reasonTimeout time.Duration

	mu     sync.RWMutex
	states map[string]*loopState // loopID → state
	// cancels holds the cancel function of each loop running in this process,
	// under mu, released when the loop ends; Stop is its only other reader.
	cancels map[string]context.CancelCauseFunc
}

// errLoopStopped is the cause a stopped loop's context is cancelled with.
var errLoopStopped = errors.New("loop stopped")

// track derives the context a loop runs on and keeps its cancel function, so
// a stop from outside can end the loop (Phase 37 step 3).
func (s *serviceImpl) track(parent context.Context, loopID string) context.Context {
	ctx, cancel := context.WithCancelCause(parent)
	s.mu.Lock()
	if s.cancels == nil {
		s.cancels = make(map[string]context.CancelCauseFunc)
	}
	s.cancels[loopID] = cancel
	s.mu.Unlock()
	return ctx
}

// release forgets a loop's cancel function once the loop has ended.
func (s *serviceImpl) release(loopID string) {
	s.mu.Lock()
	cancel := s.cancels[loopID]
	delete(s.cancels, loopID)
	s.mu.Unlock()
	if cancel != nil {
		cancel(nil)
	}
}

// runTracked runs a loop on its tracked context and releases it at the end.
func (s *serviceImpl) runTracked(ctx context.Context, loopID string, req loop.Request) {
	defer s.release(loopID)
	s.runLoop(ctx, loopID, req)
}

func NewService(
	store storage.StorageAdapter,
	factory *platformagent.Factory,
	capReg *capability.Registry,
	envReg *environment.Registry,
	memSvc *featurememory.Service,
	cpSvc *featurecp.Service,
	artSvc *featureart.Service,
	hub *event.Hub,
	otel *observability.OTel,
	domReg *domain.Registry,
	quotaDeps karakuriquota.Deps,
	gw *gateway.Gateway,
	tracer telemetry.Tracer,
	checkpointTTL time.Duration,
	maxParallelActions int,
	reasonTimeout time.Duration,
) Service {
	// The whole Deps rather than just the token budget: the loop now also
	// charges the per-capability allowance and records what work cost, and
	// three parameters that always travel together are a struct.
	return &serviceImpl{
		store:   store,
		factory: factory,
		capReg:  capReg,
		envReg:  envReg,
		memSvc:  memSvc,
		cpSvc:   cpSvc,
		artSvc:  artSvc,
		hub:     hub,
		otel:    otel,
		domReg:  domReg,
		budget:  quotaDeps.TokenBudget,
		quota:   quotaDeps,
		costs:   quotaDeps.Costs,
		gateway: gw,
		tracer:  tracer,
		states:  make(map[string]*loopState),
		cancels: make(map[string]context.CancelCauseFunc),

		checkpointTTL: checkpointTTL,

		maxParallelActions: maxParallelActions,

		reasonTimeout: reasonTimeout,
	}
}

// checkpointExpiry is when a checkpoint created now lapses into a rejection,
// or nil when no duration is configured. The loop only stamps the instant; the
// reconcile tick is what acts on it.
func (s *serviceImpl) checkpointExpiry() *time.Time {
	if s.checkpointTTL <= 0 {
		return nil
	}
	t := time.Now().Add(s.checkpointTTL)
	return &t
}

// tracing returns the tracer to open spans with, never nil, so a service
// built as a struct literal in a test traces nothing rather than panicking.
func (s *serviceImpl) tracing() telemetry.Tracer {
	if s.tracer == nil {
		return telemetry.NoopTracer()
	}
	return s.tracer
}

func (s *serviceImpl) Run(ctx context.Context, req loop.Request) (loop.Result, error) {
	id, err := newLoopID()
	if err != nil {
		return loop.Result{}, fmt.Errorf("generate loop id: %w", err)
	}

	state := &loopState{
		id:         id,
		decisionCh: make(chan corecheckpoint.Decision, 1),
		request:    req,
		result: loop.Result{
			LoopID:      id,
			ObjectiveID: req.Objective.ID,
			Status:      objective.StatusActive,
		},
		status: loop.Status{
			LoopID:      id,
			ObjectiveID: req.Objective.ID,
			Step:        loop.StepObserve,
			Iteration:   0,
		},
	}

	s.mu.Lock()
	s.states[id] = state
	s.mu.Unlock()

	// Persist initial state so a server restart can identify + resume the loop.
	s.persistState(ctx, state, false)

	// Run the loop in background goroutine, on a context only Stop cancels.
	go s.runTracked(s.track(context.Background(), id), id, req) // #nosec G118 -- the loop outlives the request that starts it; it must inherit neither its cancellation nor its caller's values

	return loop.Result{
		LoopID:      id,
		ObjectiveID: req.Objective.ID,
		Status:      objective.StatusActive,
	}, nil
}

func (s *serviceImpl) Resume(ctx context.Context, loopID string, decision corecheckpoint.Decision) (loop.Result, error) {
	s.mu.RLock()
	state, ok := s.states[loopID]
	s.mu.RUnlock()
	if !ok {
		return loop.Result{}, fmt.Errorf("loop %q not found", loopID)
	}
	if state.stopped() {
		return loop.Result{}, fmt.Errorf("loop %q was stopped; a decision authorises nothing", loopID)
	}
	// Nothing reads the decision channel of a finished loop, but its buffer
	// would still take one.
	if state.finished() {
		return loop.Result{}, fmt.Errorf("loop %q has ended; a decision authorises nothing", loopID)
	}

	if err := s.validateDecision(ctx, state, decision); err != nil {
		return loop.Result{}, err
	}
	if err := s.deliver(state, decision); err != nil {
		return loop.Result{}, err
	}

	// The checkpoint this loop was waiting on is now decided, so say so.
	// Before Phase 20 this door left the row `pending` forever: an operator
	// who resumed from the CLI got a running loop and a checkpoint list that
	// never emptied. Record rather than Resolve, because the delivery above
	// is the half Resolve would otherwise repeat.
	state.mu.RLock()
	cpID := state.result.CheckpointID
	result := state.result
	state.mu.RUnlock()
	if cpID != nil && *cpID != "" {
		_ = s.cpSvc.Record(ctx, *cpID, decision)
	}
	return result, nil
}

// ResumeCheckpoint is the other door onto the same act: a reviewer resolving
// the checkpoint itself, without knowing or caring which loop raised it.
//
// The lookup is over the in-memory state map rather than the persisted rows
// because a blocked goroutine is a per-process thing — only the replica
// running the loop can unblock it. A checkpoint whose loop is elsewhere, or
// which no loop raised at all, returns false, and the caller treats that as
// the ordinary answer it is. Such a loop is not lost: it is still paused in
// storage, and a restart replays its iteration and raises a fresh checkpoint.
func (s *serviceImpl) ResumeCheckpoint(_ context.Context, checkpointID string, decision corecheckpoint.Decision) (bool, error) {
	if checkpointID == "" {
		return false, nil
	}

	s.mu.RLock()
	var target *loopState
	for _, state := range s.states {
		state.mu.RLock()
		waiting := state.status.Paused && state.result.CheckpointID != nil && *state.result.CheckpointID == checkpointID
		state.mu.RUnlock()
		if waiting {
			target = state
			break
		}
	}
	s.mu.RUnlock()

	if target == nil {
		return false, nil
	}
	if err := s.deliver(target, decision); err != nil {
		return false, err
	}
	return true, nil
}

// supersedeOpenCheckpoints closes, as superseded by raised, every other
// checkpoint still pending for raised's objective (Phase 40 step 5). A
// re-plan reaches here with one open when a crash fell between creating it and
// storing the paused row: the replay planned again, and the older plan's
// checkpoint would otherwise stay approvable with nobody waiting on it.
// Checkpoints carry no loop ID, so the scope is the objective. One a loop in
// this process is waiting at is left open, so that loop is not wedged. So is a
// quota_tradeoff one, which asks about the deployment and not about a plan.
// Failures are logged, not returned: the new checkpoint stands either way.
func (s *serviceImpl) supersedeOpenCheckpoints(ctx context.Context, raised corecheckpoint.Checkpoint) {
	pending, err := s.store.ListPendingCheckpoints(ctx, raised.TwinID)
	if err != nil {
		slog.Warn("list pending checkpoints to supersede", "checkpoint_id", raised.ID, "error", err)
		return
	}
	for _, cp := range pending {
		if cp.ID == raised.ID || cp.ObjectiveID != raised.ObjectiveID ||
			cp.Reason == corecheckpoint.ReasonQuotaTradeoff || s.waitedOn(cp.ID) {
			continue
		}
		if err := s.cpSvc.Supersede(ctx, cp.ID, raised.ID); err != nil {
			slog.Warn("supersede checkpoint", "checkpoint_id", cp.ID, "superseded_by", raised.ID, "error", err)
		}
	}
}

// waitedOn reports whether a loop in this process is paused at checkpointID.
func (s *serviceImpl) waitedOn(checkpointID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, state := range s.states {
		state.mu.RLock()
		waiting := state.status.Paused && state.result.CheckpointID != nil && *state.result.CheckpointID == checkpointID
		state.mu.RUnlock()
		if waiting {
			return true
		}
	}
	return false
}

// deliver hands a decision to a waiting runner. The channel is buffered to one
// and the send is non-blocking, so a decision arriving for a loop that is not
// at a checkpoint is refused rather than queued for the next escalation.
// validateDecision refuses a choice the loop's checkpoint did not offer, and
// quota fields its checkpoint does not take, before the decision is delivered:
// the runner reads anything other than reject or modify as an approval, so
// delivery is the point of no return. Recording the decision afterwards checks
// the same again.
func (s *serviceImpl) validateDecision(ctx context.Context, state *loopState, d corecheckpoint.Decision) error {
	state.mu.RLock()
	cpID := state.result.CheckpointID
	state.mu.RUnlock()
	var options []string
	var reason string
	if cpID != nil && *cpID != "" {
		if cp, err := s.store.GetCheckpoint(ctx, *cpID); err == nil {
			options, reason = cp.Options, cp.Reason
		}
	}
	if err := corecheckpoint.ValidateChoice(d.Choice, options); err != nil {
		return err
	}
	return corecheckpoint.ValidateQuotaDecision(reason, d)
}

func (s *serviceImpl) deliver(state *loopState, decision corecheckpoint.Decision) error {
	select {
	case state.decisionCh <- decision:
		return nil
	default:
		return fmt.Errorf("loop %q is not waiting for a decision", state.id)
	}
}

func (s *serviceImpl) Status(ctx context.Context, loopID string) (loop.Status, error) {
	s.mu.RLock()
	state, ok := s.states[loopID]
	s.mu.RUnlock()
	if !ok {
		return loop.Status{}, fmt.Errorf("loop %q not found", loopID)
	}

	state.mu.RLock()
	status := state.status
	state.mu.RUnlock()
	return status, nil
}

func newLoopID() (string, error) {
	b := make([]byte, 8)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// persistState writes the current loop state slice to durable storage. Called
// at every iteration boundary so a server crash never loses more than one
// iteration of progress. Storage errors are swallowed — in-memory state is
// always the source of truth for the running process; persistence is a
// best-effort durability layer.
//
// A stopped loop is always written completed, whichever caller writes it, so
// a runner unwinding from the stop cannot put it back in the restart set.
func (s *serviceImpl) persistState(ctx context.Context, state *loopState, completed bool) error {
	if state == nil {
		return nil
	}
	state.persistMu.Lock()
	defer state.persistMu.Unlock()
	state.mu.RLock()
	status := state.status
	req := state.request
	result := state.result
	outcome := state.outcome
	criteria := state.criteria
	runErr := state.runErr
	retryAfter := state.retryAfter
	violation := state.violation
	planRefused := state.planRefused
	remedy := state.remedy
	diagnosis := state.diagnosis
	readThirdParty := state.readThirdParty
	stoppedBy, stopReason := state.stoppedBy, state.stopReason
	state.mu.RUnlock()
	if stoppedBy != "" {
		completed = true
	}

	reqJSON, _ := json.Marshal(req)
	cpID := ""
	if result.CheckpointID != nil {
		cpID = *result.CheckpointID
	}
	persisted := loop.State{
		LoopID:       state.id,
		ObjectiveID:  status.ObjectiveID,
		TwinID:       req.Twin.ID,
		AgentID:      string(req.Agent.ID),
		Iteration:    status.Iteration,
		Paused:       status.Paused,
		Completed:    completed,
		LastStep:     status.Step,
		Status:       result.Status,
		CriteriaMet:  status.CriteriaMet,
		CheckpointID: cpID,
		Outcome:      outcome,
		Criteria:     criteria,
		Error:        runErr,
		StoppedBy:    stoppedBy,
		StopReason:   stopReason,
		RetryAfter:   retryAfter,
		RequestJSON:  string(reqJSON),

		BoundsViolation: violation,

		PlanRefusedReason: planRefused,
		Remedy:            remedy,
		Diagnosis:         diagnosis,
		ReadThirdParty:    readThirdParty,
	}
	return s.store.SaveLoopState(ctx, persisted)
}

// maxResumeConcurrency bounds how many stored loops may be replayed at once on
// start-up.
//
// Without it every non-completed row got its own goroutine immediately, and
// each one opens with observe → reason: a deployment holding thirteen paused
// loops spent thirteen reason steps in the first second of every boot. The
// budget gate cannot catch that — it is checked once per iteration, so all
// thirteen read the allowance before any of them had recorded a token against
// it.
const maxResumeConcurrency = 4

// ResumeStoredLoops re-launches background goroutines for every non-completed
// loop state in storage. Invoked by bootstrap on server start; idempotent on a
// freshly-started server because no goroutines exist yet.
//
// An ACTIVE loop is replayed straight away, bounded by maxResumeConcurrency:
// it was mid-flight when the process died and nobody is waiting on it.
//
// A PAUSED loop is not replayed. It is registered and given a waiter that
// blocks on its decision channel, and the replay happens when — and only when —
// an operator actually resolves the checkpoint. This is the change that stops
// a restart from costing money: a loop paused on a question nobody has
// answered has no work to do, and re-planning it produces a second checkpoint
// asking the same question. The thirteen abandoned loops in a long-lived
// deployment now cost nothing at boot instead of a reason step each.
//
// An approval runs the plan the checkpoint showed (Phase 40 step 5): the
// runner's first iteration acts on the checkpoint's Actions without observing
// or reasoning, so what runs is what the reviewer approved and not a plan
// re-derived from a world that has since moved. Later iterations plan as usual.
//
// A reject or a modify, and an approval of a checkpoint that recorded no plan
// (a row written before checkpoints named theirs), is put back on the channel
// before the runner starts, so the replayed loop reads it at its own first
// decide rather than raising a second checkpoint for the same question.
//
// already_delivered replays nothing: the waiter ends the run itself.
//
// Without any of this a server restart leaves every paused loop permanently
// dead: Resume() pushes into the channel buffer but no goroutine reads it
// (pre-Phase-11 bug surfaced during the Phase 13.5 dogfood).
func (s *serviceImpl) ResumeStoredLoops(ctx context.Context) error {
	states, err := s.store.ListActiveLoopStates(ctx)
	if err != nil {
		return err
	}

	// A replayed loop outlives the call that started it — bootstrap's context
	// is done long before the work is — but detaching it with
	// context.Background() would also drop the values on the caller's, which
	// is where tracing and request identity live. WithoutCancel keeps the
	// values and sheds only the deadline, which is exactly the relationship a
	// background loop has to the start-up that launched it.
	runCtx := context.WithoutCancel(ctx)

	sem := make(chan struct{}, maxResumeConcurrency)
	for _, st := range states {
		var req loop.Request
		if err := json.Unmarshal([]byte(st.RequestJSON), &req); err != nil {
			continue // skip un-resumable rows but keep going
		}
		if s.endedByRestart(ctx, st, req) {
			continue
		}
		ls := &loopState{
			id:             st.LoopID,
			decisionCh:     make(chan corecheckpoint.Decision, 1),
			request:        req,
			readThirdParty: st.ReadThirdParty,
			result: loop.Result{
				LoopID:      st.LoopID,
				ObjectiveID: st.ObjectiveID,
				Status:      st.Status,
			},
			status: loop.Status{
				LoopID:      st.LoopID,
				ObjectiveID: st.ObjectiveID,
				Step:        st.LastStep,
				Iteration:   st.Iteration,
				CriteriaMet: st.CriteriaMet,
				Paused:      st.Paused,
			},
		}
		if st.CheckpointID != "" {
			cpID := st.CheckpointID
			ls.result.CheckpointID = &cpID
		}
		s.mu.Lock()
		s.states[st.LoopID] = ls
		s.mu.Unlock()

		loopID, request := st.LoopID, req
		loopCtx := s.track(runCtx, loopID)
		if st.Paused {
			slog.Info("stored loop is paused; waiting for a decision rather than replaying it",
				"loop", loopID, "objective", st.ObjectiveID)
			go func(ls *loopState) {
				defer s.release(loopID)
				var decision corecheckpoint.Decision
				select {
				case <-loopCtx.Done():
					// Stopped while it waited: there is nothing to replay.
					return
				case d, ok := <-ls.decisionCh:
					if !ok {
						return
					}
					decision = d
				}
				if decision.Choice == corecheckpoint.ChoiceAlreadyDelivered {
					// It calls no model, so it does not wait for a replay slot.
					s.endRestoredDelivered(loopCtx, ls, st)
					return
				}
				ls.mu.Lock()
				cpID := ""
				if ls.result.CheckpointID != nil {
					cpID = *ls.result.CheckpointID
				}
				ls.mu.Unlock()
				approved, recorded := approvedPlan{}, false
				if decision.Choice == corecheckpoint.ChoiceApprove {
					approved, recorded = s.planShownAt(loopCtx, cpID)
				}
				ls.mu.Lock()
				if recorded {
					// The runner acts on the plan the checkpoint showed and
					// reads no decision, so none is handed back.
					ls.approved = &approved
				} else {
					// A reject or a modify, or an approval of a checkpoint
					// that recorded no plan (a row written before checkpoints
					// named theirs): hand the decision back so the replayed
					// runner reads it at its first decide instead of asking a
					// second time. A modify so revises the replay's plan and
					// not the one shown; the revised plan is shown again on a
					// checkpoint of its own before anything runs.
					ls.answered = true
				}
				ls.mu.Unlock()
				if !recorded {
					ls.decisionCh <- decision
				}
				sem <- struct{}{}
				defer func() { <-sem }()
				s.runLoop(loopCtx, loopID, request)
			}(ls)
			continue
		}

		go func() {
			defer s.release(loopID)
			sem <- struct{}{}
			defer func() { <-sem }()
			s.runLoop(loopCtx, loopID, request)
		}()
	}
	return nil
}

// endedByRestart ends a standing objective's stored loop that is not waiting
// at a pending checkpoint, and reports whether it did. Replaying it would be a
// second lifecycle beside reconcile's, which re-runs the pass the restart cut
// off (Phase 40 step 4). A one-shot objective has no supervisor to do that,
// and a pending checkpoint is a person's to answer, so both are left alone.
//
// When the row cannot be stored ended the loop is not replayed either: a
// standing objective's pass is reconcile's to run, and the next boot tries
// again.
func (s *serviceImpl) endedByRestart(ctx context.Context, st loop.State, req loop.Request) bool {
	obj := req.Objective
	if stored, err := s.store.GetObjective(ctx, st.ObjectiveID); err == nil {
		obj = stored
	}
	if !obj.IsStanding() {
		return false
	}
	if st.Paused && st.CheckpointID != "" {
		cp, err := s.store.GetCheckpoint(ctx, st.CheckpointID)
		if err != nil || cp.Status == corecheckpoint.StatusPending {
			return false
		}
	}
	st.Completed = true
	st.Paused = false
	st.Status = objective.StatusStopped
	st.Outcome = loop.RunInterruptedByRestart
	st.Error = ""
	if err := s.store.SaveLoopState(ctx, st); err != nil {
		slog.Warn("could not store a standing objective's interrupted loop as ended",
			"loop", st.LoopID, "objective", st.ObjectiveID, "err", err)
		return true
	}
	// The audit log's record that the run ended, beside the loop row (Phase 40
	// step 7): the same run_end row finalizeLoop writes for a run that ran.
	s.recordRunEnd(ctx, st.LoopID, obj, st.Status, st.Outcome, objective.AllRequiredMet(st.Criteria), st.Criteria, 0, nil)
	slog.Info("ended a standing objective's loop interrupted by a restart; reconcile re-runs its pass",
		"loop", st.LoopID, "objective", st.ObjectiveID)
	return true
}

// Resumer is the optional capability bootstrap looks for at startup to revive
// stored loops. Implementations may live elsewhere if the executor strategy
// changes (Restate, Celery, …) — Phase 11 implements it on the local-goroutine
// service.
type Resumer interface {
	ResumeStoredLoops(ctx context.Context) error
}
