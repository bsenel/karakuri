package loop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/environment"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// EB-002: an objective whose work is already delivered is ended by a person
// rejecting the checkpoint on a plan that would redo it, which records a
// delivery as a rejection and a failed loop.
//
// Finding that decides the shape of the fix: the loop cannot settle such an
// objective before it plans. The required criteria of the software templates
// name verifiers that need parameters only a plan supplies (run_tests and lint
// need params.cmd; stream_pr needs params.branch and params.since; ci_green
// needs params.branch), and a criterion's own params exist only for measured
// metrics. So these tests pin the entry's alternative: a plan's checkpoint
// offers a distinct decision, already_delivered, that ends the run as done and
// is not counted as a rejection.
const (
	choiceAlreadyDelivered  = "already_delivered"
	outcomeAlreadyDelivered = loop.RunOutcome("already_delivered")
)

// deliveryWorld serves a write and a verifier. The verifier, like the software
// pack's, can say nothing unless the call names the branch to look at.
type deliveryWorld struct {
	settleEnv
	verifier     environment.ActionResult
	verifierErr  error
	writes, runs atomic.Int32
}

func (e *deliveryWorld) Act(_ context.Context, a environment.Action) (environment.ActionResult, error) {
	if a.CapabilityID != "test.verify.delivered" {
		e.writes.Add(1)
		return environment.ActionResult{Success: true}, nil
	}
	e.runs.Add(1)
	if branch, _ := a.Params["branch"].(string); branch == "" {
		return environment.ActionResult{StateDelta: map[string]any{
			"state": string(objective.CriterionInconclusive), "reason": string(objective.ReasonVerifierError),
		}}, nil
	}
	return e.verifier, e.verifierErr
}

// deliveryPlanner is traceProvider counting the calls made to it.
type deliveryPlanner struct {
	traceProvider
	calls atomic.Int32
}

func (p *deliveryPlanner) Complete(ctx context.Context, r llm.CompletionRequest) (llm.CompletionResponse, error) {
	p.calls.Add(1)
	return p.traceProvider.Complete(ctx, r)
}

const (
	deliveredRedoPlan = `{"actions":[{"capability":"test.act.write","env_id":"test.env.world",` +
		`"params":{"branch":"feature"},"reason":"deliver it"}],"confidence":0.95,"reasoning":"r"}`
	deliveredCheckedPlan = `{"actions":[{"capability":"test.act.write","env_id":"test.env.world","reason":"deliver it"},` +
		`{"capability":"test.verify.delivered","env_id":"test.env.world","params":{"branch":"feature"},"reason":"check it"}],` +
		`"confidence":0.95,"reasoning":"r"}`
)

func deliveredCriteria() []objective.Criterion {
	return []objective.Criterion{{ID: "delivered", Description: "the work is on the branch", Verifier: "test.verify.delivered"}}
}

func deliveryFixture(t *testing.T, world *deliveryWorld, reply string, obj objective.Objective) (*serviceImpl, storage.StorageAdapter, *deliveryPlanner) {
	t.Helper()
	world.id = "test.env.world"
	svc, store, _ := settleLoopFixture(t, world, nil)

	provider := &deliveryPlanner{traceProvider: traceProvider{reply: reply}}
	providers := llm.NewRegistry(nil)
	providers.Register(provider)
	svc.factory = platformagent.NewFactory(providers, svc.hub, svc.otel, nil)

	reg := environment.NewRegistry()
	if err := reg.Register(environment.Factory{
		EnvID:  "test.env.world",
		Domain: "test",
		Serves: []capability.CapabilityID{"test.act.write", "test.verify.delivered"},
		Build: func(environment.BuildContext) (environment.Environment, error) {
			return world, nil
		},
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	svc.envReg = reg
	if err := store.SaveObjective(context.Background(), obj); err != nil {
		t.Fatalf("save objective: %v", err)
	}
	return svc, store, provider
}

func deliveredObjective(criteria []objective.Criterion) objective.Objective {
	return objective.Objective{ID: "obj-delivered", Title: "deliver the slice", Domain: "test", SuccessCriteria: criteria}
}

var (
	deliveredAsks     = coreagent.AuthorityBounds{MaxAutonomousActions: 0}
	deliveredActsFree = coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions}
)

// runToCheckpoint runs the loop until it pauses, and returns the checkpoint it
// waits at and a channel closed when the run ends.
func runToCheckpoint(t *testing.T, svc *serviceImpl, store storage.StorageAdapter, loopID string, obj objective.Objective) (corecheckpoint.Checkpoint, <-chan struct{}) {
	t.Helper()
	req := loop.Request{Objective: obj, Agent: traceAgent(deliveredAsks), MaxIter: 3}
	state := &loopState{
		id:         loopID,
		decisionCh: make(chan corecheckpoint.Decision, 1),
		request:    req,
		result:     loop.Result{LoopID: loopID, ObjectiveID: obj.ID, Status: objective.StatusActive},
		status:     loop.Status{LoopID: loopID, ObjectiveID: obj.ID, Step: loop.StepObserve},
	}
	svc.mu.Lock()
	svc.states[loopID] = state
	svc.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.runLoop(ctx, loopID, req)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	deadline := time.Now().Add(30 * time.Second)
	for {
		// The stored row and not the flag in memory, which is set first: a test
		// that restarts from the store in between would find no paused loop.
		if stored, err := store.GetLoopState(ctx, loopID); err == nil && stored.Paused {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the loop never paused at a checkpoint")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cps := pendingFor(t, store, obj)
	if len(cps) != 1 {
		t.Fatalf("pending checkpoints = %d, want 1", len(cps))
	}
	return cps[0], done
}

// The reproduction, and what EB-002 asks of the run that follows: the person
// who sees the redo says the work is delivered, and the objective ends as done
// with nothing redone and no rejection on record.
func TestDeliveredObjectiveEndsAsDoneNotAsARejection(t *testing.T) {
	world := &deliveryWorld{verifier: environment.ActionResult{Success: true}}
	obj := deliveredObjective(deliveredCriteria())
	svc, store, planner := deliveryFixture(t, world, deliveredRedoPlan, obj)

	cp, done := runToCheckpoint(t, svc, store, "loop-delivered", obj)
	if !slices.Contains(cp.Options, choiceAlreadyDelivered) {
		t.Fatalf("checkpoint options = %v: nothing but a rejection ends a delivered objective", cp.Options)
	}
	if err := svc.cpSvc.Resolve(context.Background(), cp.ID, corecheckpoint.Decision{
		Choice: choiceAlreadyDelivered, Approver: "ada", Note: "merged in pull request #12",
	}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the loop did not end")
	}

	st := finalLoopState(t, store, "loop-delivered")
	if st.Status != objective.StatusCompleted || st.Outcome != outcomeAlreadyDelivered {
		t.Errorf("loop status=%q outcome=%q, want %q/%q",
			st.Status, st.Outcome, objective.StatusCompleted, outcomeAlreadyDelivered)
	}
	got, err := store.GetObjective(context.Background(), obj.ID)
	if err != nil {
		t.Fatalf("get objective: %v", err)
	}
	if got.Status != objective.StatusCompleted {
		t.Errorf("objective status = %q, want %q", got.Status, objective.StatusCompleted)
	}
	if n := world.writes.Load(); n != 0 {
		t.Errorf("the delivered work was redone %d times", n)
	}
	if n := planner.calls.Load(); n != 1 {
		t.Errorf("the planner was called %d times, want once", n)
	}

	rows, err := store.ListToolEvents(context.Background(), storage.ToolEventFilter{ObjectiveID: string(obj.ID)})
	if err != nil {
		t.Fatalf("list tool events: %v", err)
	}
	var ends []string
	kinds := map[string]int{}
	for _, r := range rows {
		kinds[r.Kind]++
		if r.Kind == storage.ToolEventRejection {
			t.Errorf("the audit log counts a delivery as a rejection: %s", r.PayloadJSON)
		}
		if r.Kind != storage.ToolEventRunEnd {
			continue
		}
		var p struct {
			Outcome string `json:"outcome"`
		}
		if err := json.Unmarshal([]byte(r.PayloadJSON), &p); err != nil {
			t.Fatalf("run end payload: %v", err)
		}
		ends = append(ends, p.Outcome)
	}
	if !slices.Equal(ends, []string{choiceAlreadyDelivered}) {
		t.Errorf("run end outcomes = %v, want [%s]", ends, choiceAlreadyDelivered)
	}
	if n := kinds[storage.ToolEventAlreadyDelivered]; n != 1 {
		t.Errorf("already_delivered rows = %d, want 1", n)
	}
	if n := kinds[storage.ToolEventApproval]; n != 0 {
		t.Errorf("approval rows = %d, want 0", n)
	}
}

// deliveredEnding is what a run answered already_delivered leaves behind, less
// the IDs and times that differ from one run to the next.
type deliveredEnding struct {
	Loop, Objective objective.ObjectiveStatus
	Outcome         loop.RunOutcome
	Error           string
	Paused          bool
	Rows            []string
	RunEnd          map[string]any
}

func endingOf(t *testing.T, store storage.StorageAdapter, obj objective.Objective, loopID string) deliveredEnding {
	t.Helper()
	st := finalLoopState(t, store, loopID)
	got, err := store.GetObjective(context.Background(), obj.ID)
	if err != nil {
		t.Fatalf("get objective: %v", err)
	}
	end := deliveredEnding{Loop: st.Status, Objective: got.Status, Outcome: st.Outcome, Error: st.Error, Paused: st.Paused}
	rows, err := store.ListToolEvents(context.Background(), storage.ToolEventFilter{ObjectiveID: string(obj.ID)})
	if err != nil {
		t.Fatalf("list tool events: %v", err)
	}
	for _, r := range rows {
		end.Rows = append(end.Rows, fmt.Sprintf("%s success=%t approver=%s reason=%s",
			r.Kind, r.Success, r.Approver, r.EscalationReason))
		if r.Kind == storage.ToolEventRunEnd {
			if err := json.Unmarshal([]byte(r.PayloadJSON), &end.RunEnd); err != nil {
				t.Fatalf("run end payload: %v", err)
			}
			delete(end.RunEnd, "loop_id")
		}
	}
	slices.Sort(end.Rows)
	return end
}

// rateLimitedPlanner refuses every call, and counts them.
type rateLimitedPlanner struct {
	traceProvider
	calls atomic.Int32
}

func (p *rateLimitedPlanner) Complete(context.Context, llm.CompletionRequest) (llm.CompletionResponse, error) {
	p.calls.Add(1)
	return llm.CompletionResponse{}, &coreerrors.ProviderRateLimitError{Provider: p.Name(), Cause: errors.New("429")}
}

// The same answer given after a restart ends the run as it does without one,
// and asks the model for nothing: a replan that is refused would fail an
// objective the person has just called done.
func TestDeliveredAnswerAfterARestartEndsWithoutANewPlan(t *testing.T) {
	answer := corecheckpoint.Decision{Choice: choiceAlreadyDelivered, Approver: "ada", Note: "merged"}
	ctx := context.Background()
	obj := deliveredObjective(deliveredCriteria())
	const loopID = "loop-delivered-restart"

	live, liveStore, _ := deliveryFixture(t, &deliveryWorld{}, deliveredRedoPlan, obj)
	cp, done := runToCheckpoint(t, live, liveStore, loopID, obj)
	if err := live.cpSvc.Resolve(ctx, cp.ID, answer); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the live loop did not end")
	}
	want := endingOf(t, liveStore, obj, loopID)

	world := &deliveryWorld{}
	before, store, _ := deliveryFixture(t, world, deliveredRedoPlan, obj)
	cp, _ = runToCheckpoint(t, before, store, loopID, obj)
	planner := answerAfterRestart(t, before, store, loopID, cp.ID, answer)

	if n := planner.calls.Load(); n != 0 {
		t.Errorf("the planner was called %d times after the restart, want none", n)
	}
	if n := world.writes.Load(); n != 0 {
		t.Errorf("the delivered work was redone %d times", n)
	}
	if got := endingOf(t, store, obj, loopID); !reflect.DeepEqual(got, want) {
		t.Errorf("ending after a restart:\n got %+v\nwant %+v", got, want)
	}
}

// A run paused after an iteration has criteria its verifiers settled, and may
// hold a remedy. Ending it after a restart keeps them.
func TestDeliveredAnswerAfterARestartKeepsWhatTheRunSettled(t *testing.T) {
	ctx := context.Background()
	obj := deliveredObjective(deliveredCriteria())
	const loopID = "loop-delivered-settled"

	before, store, _ := deliveryFixture(t, &deliveryWorld{}, deliveredRedoPlan, obj)
	cp, _ := runToCheckpoint(t, before, store, loopID, obj)
	stored, err := store.GetLoopState(ctx, loopID)
	if err != nil {
		t.Fatalf("get loop state: %v", err)
	}
	stored.Criteria = deliveredCriteria()
	stored.Criteria[0].State = objective.CriterionNotMet
	stored.Remedy = "push the branch"
	if err := store.SaveLoopState(ctx, stored); err != nil {
		t.Fatalf("save loop state: %v", err)
	}

	answerAfterRestart(t, before, store, loopID, cp.ID,
		corecheckpoint.Decision{Choice: choiceAlreadyDelivered, Approver: "ada"})

	st := finalLoopState(t, store, loopID)
	if len(st.Criteria) != 1 || st.Criteria[0].State != objective.CriterionNotMet || st.Remedy != stored.Remedy {
		t.Errorf("criteria=%+v remedy=%q, want those stored before the restart", st.Criteria, st.Remedy)
	}
}

// answerAfterRestart restores before's paused loop in a new service on the
// same store, whose planner refuses every call, resolves the checkpoint and
// waits for the run to end.
func answerAfterRestart(t *testing.T, before *serviceImpl, store storage.StorageAdapter,
	loopID, checkpointID string, answer corecheckpoint.Decision,
) *rateLimitedPlanner {
	t.Helper()
	ctx := context.Background()
	planner := &rateLimitedPlanner{}
	providers := llm.NewRegistry(nil)
	providers.Register(planner)
	after := &serviceImpl{
		store:   store,
		hub:     before.hub,
		cpSvc:   featurecp.NewService(store, before.hub),
		otel:    before.otel,
		memSvc:  before.memSvc,
		envReg:  before.envReg,
		factory: platformagent.NewFactory(providers, before.hub, before.otel, nil),
		sleep:   func(context.Context, time.Duration) {},
		states:  map[string]*loopState{},
	}
	after.cpSvc.SetResumer(after)
	if err := after.ResumeStoredLoops(ctx); err != nil {
		t.Fatalf("ResumeStoredLoops: %v", err)
	}
	if err := after.cpSvc.Resolve(ctx, checkpointID, answer); err != nil {
		t.Fatalf("resolve after the restart: %v", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		st, err := store.GetLoopState(ctx, loopID)
		if err != nil {
			t.Fatalf("get loop state: %v", err)
		}
		if st.Completed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the restored loop did not end")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return planner
}

// A standing objective has no done to end as, so its checkpoint is unchanged.
func TestDeliveredChoiceIsNotOfferedToAStandingObjective(t *testing.T) {
	world := &deliveryWorld{verifier: environment.ActionResult{Success: true}}
	obj := deliveredObjective(deliveredCriteria())
	obj.Mode = objective.ModeStanding
	if !obj.IsStanding() {
		t.Fatal("fixture: the objective is not standing")
	}
	svc, store, planner := deliveryFixture(t, world, deliveredRedoPlan, obj)

	cp, _ := runToCheckpoint(t, svc, store, "loop-delivered-standing", obj)
	if want := []string{"approve", "reject", "modify"}; !slices.Equal(cp.Options, want) {
		t.Errorf("standing checkpoint options = %v, want %v", cp.Options, want)
	}
	if n := planner.calls.Load(); n != 1 {
		t.Errorf("the planner was called %d times, want once", n)
	}
}

// The loop never calls an objective done on its own unless every required
// criterion was settled met by evidence; otherwise it plans and acts as before.
func TestDeliveredIsNeverAssumedWithoutEvidence(t *testing.T) {
	met := environment.ActionResult{Success: true}
	optionalOnly := deliveredCriteria()
	optionalOnly[0].Required = optional()

	for _, tc := range []struct {
		name     string
		world    *deliveryWorld
		criteria []objective.Criterion
		reply    string
	}{
		{
			name:     "required criterion not met",
			world:    &deliveryWorld{verifier: environment.ActionResult{Success: false, Error: "not on the branch"}},
			criteria: deliveredCriteria(),
			reply:    deliveredCheckedPlan,
		},
		{
			name:     "verifier errors",
			world:    &deliveryWorld{verifierErr: errors.New("forge unreachable")},
			criteria: deliveredCriteria(),
			reply:    deliveredCheckedPlan,
		},
		{
			name: "verifier inconclusive",
			world: &deliveryWorld{verifier: environment.ActionResult{StateDelta: map[string]any{
				"state": "inconclusive", "reason": "no_data",
			}}},
			criteria: deliveredCriteria(),
			reply:    deliveredCheckedPlan,
		},
		{
			name:     "no required criteria",
			world:    &deliveryWorld{verifier: met},
			criteria: optionalOnly,
			reply:    deliveredCheckedPlan,
		},
		{
			name:     "no criteria",
			world:    &deliveryWorld{verifier: met},
			criteria: nil,
			reply:    deliveredCheckedPlan,
		},
		{
			name:     "judged criterion with no evidence",
			world:    &deliveryWorld{verifier: met},
			criteria: []objective.Criterion{{ID: "explained", Description: "the change is explained"}},
			reply:    `{"actions":[],"confidence":0.95,"reasoning":"already done"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obj := deliveredObjective(tc.criteria)
			svc, store, planner := deliveryFixture(t, tc.world, tc.reply, obj)

			runSync(svc, "loop-delivered-guard", loop.Request{Objective: obj, Agent: traceAgent(deliveredActsFree), MaxIter: 1}, nil)

			st := finalLoopState(t, store, "loop-delivered-guard")
			if st.Status == objective.StatusCompleted || st.Outcome != loop.RunBudgetSpent {
				t.Errorf("loop status=%q outcome=%q, want not completed and %q", st.Status, st.Outcome, loop.RunBudgetSpent)
			}
			for _, c := range st.Criteria {
				if tc.name != "no required criteria" && c.State == objective.CriterionMet {
					t.Errorf("criterion %s is met without evidence", c.ID)
				}
			}
			if planner.calls.Load() == 0 {
				t.Error("the planner was never called")
			}
			if tc.reply == deliveredCheckedPlan && tc.world.writes.Load() != 1 {
				t.Errorf("writes = %d, want the plan acted on once", tc.world.writes.Load())
			}
		})
	}
}

// Criteria the verifier settles met in the first iteration end the run there:
// no second plan proposes the delivered work again.
func TestDeliveredInTheFirstIterationIsNotPlannedAgain(t *testing.T) {
	world := &deliveryWorld{verifier: environment.ActionResult{Success: true}}
	obj := deliveredObjective(deliveredCriteria())
	svc, store, planner := deliveryFixture(t, world, deliveredCheckedPlan, obj)

	runSync(svc, "loop-delivered-once", loop.Request{Objective: obj, Agent: traceAgent(deliveredActsFree), MaxIter: 3}, nil)

	st := finalLoopState(t, store, "loop-delivered-once")
	if st.Status != objective.StatusCompleted || st.Outcome != loop.RunConverged {
		t.Errorf("loop status=%q outcome=%q, want %q/%q", st.Status, st.Outcome, objective.StatusCompleted, loop.RunConverged)
	}
	if n := planner.calls.Load(); n != 1 {
		t.Errorf("the planner was called %d times, want once", n)
	}
	if n := world.writes.Load(); n != 1 {
		t.Errorf("writes = %d, want 1", n)
	}
}
