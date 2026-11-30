package loop

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	"github.com/bsenel/karakuri/quota"
)

// Phase 39 step 6, slice S3, the gate: a call the orchestrator's gate denied
// never reaches the pack and mints no credential, and a pack that refuses a
// call fails the action and resolves no checkpoint. The gate is the
// orchestrator's: the decide step's escalation answered by a person, and the
// gateway's capability quota.

// countingIssuer mints a credential per call and counts them.
type countingIssuer struct {
	mu     sync.Mutex
	issues int
}

func (c *countingIssuer) IssueCall(context.Context, domain.CallContract, capability.CapabilityID, time.Duration) (domain.CallCredential, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.issues++
	return domain.CallCredential{ID: "cred", Token: "token", ExpiresAt: time.Now().Add(time.Minute)}, nil
}

func (c *countingIssuer) RevokeCall(string) {}

func (c *countingIssuer) issued() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.issues
}

var _ gateway.CallCredentials = (*countingIssuer)(nil)

// refusingBackend is a capability quota with nothing left: every take is
// refused.
type refusingBackend struct{}

func (refusingBackend) Take(context.Context, quota.Key, quota.Policy, int, time.Time) (quota.Decision, error) {
	return quota.Decision{Allowed: false, Limit: 1, Remaining: 0}, nil
}

func (refusingBackend) Peek(context.Context, quota.Key, quota.Policy, time.Time) (quota.Decision, error) {
	return quota.Decision{Allowed: false}, nil
}

func (refusingBackend) Reset(context.Context, quota.Key) error { return nil }

// refusingPack is a pack's server that refuses every acting call, as the
// software pack does one without a valid credential, and counts the calls.
type refusingPack struct {
	mu    sync.Mutex
	calls int
}

var errPackRefused = errors.New("software: refused: the call's credential is not valid")

func (p *refusingPack) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{toolWrite}, nil
}

func (p *refusingPack) CallTool(_ context.Context, _ domain.CallContract, tool capability.CapabilityID, _ map[string]any) (environment.ActionResult, error) {
	if tool == domain.ToolPassEnded || tool == domain.ToolObjectiveEnded {
		return environment.ActionResult{Success: true}, nil
	}
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	return environment.ActionResult{Success: false, Error: errPackRefused.Error()}, errPackRefused
}

func (p *refusingPack) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// escalateAndAnswer runs one pass whose acting plan the decide step escalates,
// answers the checkpoint with choice, and returns the pack's tool calls and the
// credentials minted once the loop ended.
func escalateAndAnswer(t *testing.T, choice string) (calls, issued, inProcess int) {
	t.Helper()
	pack := newLifecyclePack(toolWrite)
	svc, req, env := packLoopFixture(t, signalPlan(plannedTool(toolWrite)), pack)
	issuer := &countingIssuer{}
	svc.gateway.WithCredentials(issuer, time.Minute)
	ctx := context.Background()
	// A twin's objective: a credential is scoped to a twin, and a call made
	// for none carries no credential whatever the gate decides.
	req.Objective.TwinID = "twin-gate"
	if err := svc.store.SaveObjective(ctx, req.Objective); err != nil {
		t.Fatalf("save the twin's objective: %v", err)
	}

	// No action on the agent's own authority: the decide step escalates the
	// plan to a person.
	req.Agent = traceAgent(coreagent.AuthorityBounds{MaxAutonomousActions: 0})
	run, err := svc.Run(ctx, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	cpID := waitAtCheckpoint(t, svc, run.LoopID)

	if err := svc.cpSvc.Resolve(ctx, cpID, corecheckpoint.Decision{Choice: choice, Approver: "user:ada", Note: "answered"}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	waitStoredCompleted(t, svc.store, run.LoopID)
	return len(pack.toolCalls()), issuer.issued(), env.count()
}

func TestAnActingPlanAPersonRejectsNeverReachesThePackAndMintsNoCredential(t *testing.T) {
	calls, issued, inProcess := escalateAndAnswer(t, corecheckpoint.ChoiceReject)

	if calls != 0 {
		t.Errorf("the pack received %d calls for a plan a person rejected, want none", calls)
	}
	if issued != 0 {
		t.Errorf("issued %d credentials for a plan a person rejected, want none", issued)
	}
	if inProcess != 0 {
		t.Errorf("the in-process environment ran %d actions of a rejected plan", inProcess)
	}
}

// The control: the same plan, approved, reaches the pack with one credential,
// so the rejected case is not passing because nothing could reach the pack.
func TestTheSamePlanApprovedReachesThePackWithOneCredential(t *testing.T) {
	calls, issued, _ := escalateAndAnswer(t, corecheckpoint.ChoiceApprove)

	if calls != 1 {
		t.Errorf("the pack received %d calls for the approved plan, want one", calls)
	}
	if issued != 1 {
		t.Errorf("issued %d credentials for the approved plan's one call, want one", issued)
	}
}

func TestAnActingCallTheCapabilityQuotaRefusesNeverReachesThePackAndMintsNoCredential(t *testing.T) {
	pack := newLifecyclePack(toolWrite)
	sc, env := shareFixture(t, pack, "loop-gate-quota")
	gw := gateway.New(sc.svc.store, quotaOver(refusingBackend{}), sc.svc.costs)
	if err := gw.ServePack(context.Background(), "test", pack); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}
	issuer := &countingIssuer{}
	gw.WithCredentials(issuer, time.Minute)
	sc.svc.gateway = gw

	outcomes := stepAct(context.Background(), sc, plan{
		Confidence: 0.9,
		Actions:    []plannedAction{{CapabilityID: toolWrite, EnvID: signalEnv, Params: map[string]any{"content": "x"}}},
	})

	if len(outcomes) != 1 || !outcomes[0].Errored || outcomes[0].Result.Success {
		t.Errorf("outcomes = %+v; a call the quota refused is one errored, failed outcome", outcomes)
	}
	if len(outcomes) == 1 && !strings.Contains(outcomes[0].Result.Error, "capability quota exhausted") {
		t.Errorf("the outcome says %q; it must say the capability quota refused it", outcomes[0].Result.Error)
	}
	if calls := pack.toolCalls(); len(calls) != 0 {
		t.Errorf("the pack received %d calls the quota refused, want none", len(calls))
	}
	if n := issuer.issued(); n != 0 {
		t.Errorf("issued %d credentials for a call the quota refused, want none", n)
	}
	if n := env.count(); n != 0 {
		t.Errorf("the in-process environment ran %d actions the quota refused", n)
	}
}

func TestAPackThatRefusesACallFailsTheActionAndResolvesNoCheckpoint(t *testing.T) {
	pack := &refusingPack{}
	sc := decideFixture(t, coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions})
	sc.loopID = "loop-gate-refused"
	sc.state.id = sc.loopID
	env := &inProcessCounter{provEnv: provEnv{id: signalEnv}}
	sc.envs = []environment.Environment{env}
	gw := gateway.New(sc.svc.store, quotaOver(&takeCounter{}), sc.svc.costs)
	if err := gw.ServePack(context.Background(), "test", pack); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}
	gw.WithCredentials(&countingIssuer{}, time.Minute)
	sc.svc.gateway = gw
	ctx := context.Background()

	// A checkpoint already waiting on a person for the same objective.
	const pendingID = "cp-pending-before-the-refusal"
	if err := sc.svc.store.SaveCheckpoint(ctx, corecheckpoint.Checkpoint{
		ID:          pendingID,
		ObjectiveID: sc.obj.ID,
		TwinID:      sc.twinID,
		Reason:      "authority_exceeded",
		Summary:     "waiting on a person",
		Options:     []string{"approve", "reject", "modify"},
		Status:      corecheckpoint.StatusPending,
		CreatedAt:   time.Now().Add(-time.Minute).UTC(),
	}); err != nil {
		t.Fatalf("save checkpoint: %v", err)
	}
	before, err := sc.svc.store.GetCheckpoint(ctx, pendingID)
	if err != nil {
		t.Fatalf("get checkpoint: %v", err)
	}

	outcomes := stepAct(ctx, sc, plan{
		Confidence: 0.9,
		Actions:    []plannedAction{{CapabilityID: toolWrite, EnvID: signalEnv, Params: map[string]any{"content": "x"}}},
	})

	if pack.count() != 1 {
		t.Fatalf("the pack received %d calls, want the one it refused", pack.count())
	}
	if len(outcomes) != 1 {
		t.Fatalf("outcomes = %+v, want one", outcomes)
	}
	o := outcomes[0]
	if !o.Errored || o.Result.Success {
		t.Errorf("outcome = %+v; a call the pack refused is an errored, failed action", o)
	}
	if o.Err == nil || !strings.Contains(o.Err.Error(), "refused") {
		t.Errorf("outcome error = %v, want the pack's refusal", o.Err)
	}

	after, err := sc.svc.store.GetCheckpoint(ctx, pendingID)
	if err != nil {
		t.Fatalf("get checkpoint after the refusal: %v", err)
	}
	if after.Status != corecheckpoint.StatusPending || after.Decision != nil || after.ResolvedAt != nil {
		t.Errorf("the checkpoint is %q with decision %+v after the pack refused a call; a refusal resolves nothing", after.Status, after.Decision)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("the pending checkpoint changed when the pack refused a call:\nbefore %+v\nafter  %+v", before, after)
	}
	if n := env.count(); n != 0 {
		t.Errorf("the in-process environment ran %d actions; the pack's refusal must not fall back to it", n)
	}
}
