package loop

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	"github.com/bsenel/karakuri/quota"
)

// Phase 55 step 2: a write whose call was cut after it may have been sent says
// its outcome is unknown.

const (
	outsideCap = "software.act.send_message"
	insideCap  = "software.verify.run_tests"
)

// cutEnv acts, and then returns err beside a result that claims success, so a
// pass shows the loop, not the environment, made it a failure.
type cutEnv struct {
	provEnv
	err   error
	acted int
}

func (e *cutEnv) Act(context.Context, environment.Action) (environment.ActionResult, error) {
	e.acted++
	return environment.ActionResult{Success: true}, e.err
}

func outcomeFixture(t *testing.T, env environment.Environment) *stepContext {
	t.Helper()
	sc := decideFixture(t, coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions})
	reg := capability.NewRegistry()
	for _, c := range []capability.Capability{
		{ID: outsideCap, Domain: "software", ChangesOutside: true},
		{ID: insideCap, Domain: "software"},
	} {
		if err := reg.Register(c); err != nil {
			t.Fatal(err)
		}
	}
	sc.svc.capReg = reg
	sc.envs = []environment.Environment{env}
	return sc
}

func oneActionPlan(capID, envID string) plan {
	return plan{Confidence: 0.9, Actions: []plannedAction{{CapabilityID: capID, EnvID: envID}}}
}

func onlyOutcome(t *testing.T, outcomes []actionOutcome) actionOutcome {
	t.Helper()
	if len(outcomes) != 1 {
		t.Fatalf("outcomes = %+v, want exactly one", outcomes)
	}
	return outcomes[0]
}

func TestAnActionCutAfterItActedSaysWhetherItsOutcomeIsUnknown(t *testing.T) {
	deadline := fmt.Errorf("post message: %w", context.DeadlineExceeded)
	canceled := fmt.Errorf("post message: %w", context.Canceled)
	const envID = "software.env.communication"

	for _, tc := range []struct {
		name    string
		capID   string
		err     error
		unknown bool
	}{
		{"declared capability, deadline", outsideCap, deadline, true},
		{"declared capability, cancelled", outsideCap, canceled, true},
		// An MCP tool may change something, whatever its server declares
		// (ADR 022); this one is in no registry at all.
		{"mcp tool, deadline", "mcp.acme.post", deadline, true},
		{"undeclared capability, deadline", insideCap, deadline, false},
		{"undeclared capability, cancelled", insideCap, canceled, false},
		{"declared capability, ordinary error", outsideCap, errors.New("403 forbidden"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := &cutEnv{provEnv: provEnv{id: envID}, err: tc.err}
			sc := outcomeFixture(t, env)

			got := onlyOutcome(t, stepAct(context.Background(), sc, oneActionPlan(tc.capID, envID)))

			if env.acted != 1 {
				t.Fatalf("the environment acted %d times, want once", env.acted)
			}
			if got.Result.Success {
				t.Error("Success = true for a call that returned an error")
			}
			if got.Result.OutcomeUnknown != tc.unknown {
				t.Errorf("OutcomeUnknown = %v, want %v (error %q)", got.Result.OutcomeUnknown, tc.unknown, got.Result.Error)
			}
		})
	}
}

func TestAnActionNothingCouldTakeHasNoUnknownOutcome(t *testing.T) {
	env := &cutEnv{provEnv: provEnv{id: "software.env.communication"}, err: context.DeadlineExceeded}
	other := &cutEnv{provEnv: provEnv{id: "software.env.ticket"}}
	sc := outcomeFixture(t, env)
	sc.envs = append(sc.envs, other)

	got := onlyOutcome(t, stepAct(context.Background(), sc, oneActionPlan(outsideCap, "software.env.nowhere")))

	if env.acted+other.acted != 0 {
		t.Fatal("an unrouted action reached an environment")
	}
	if got.Result.Success || got.Result.OutcomeUnknown {
		t.Errorf("result = %+v, want a failure whose outcome is known", got.Result)
	}
}

// refusingQuota refuses every capability charge.
type refusingQuota struct{ takeCounter }

func (*refusingQuota) Take(context.Context, quota.Key, quota.Policy, int, time.Time) (quota.Decision, error) {
	return quota.Decision{Allowed: false, Limit: 1}, nil
}

func TestAnActionTheCapabilityQuotaRefusedHasNoUnknownOutcome(t *testing.T) {
	const envID = "software.env.communication"
	env := &cutEnv{provEnv: provEnv{id: envID}, err: context.DeadlineExceeded}
	sc := outcomeFixture(t, env)
	sc.svc.gateway = gateway.New(sc.svc.store, quotaOver(&refusingQuota{}), sc.svc.costs)

	got := onlyOutcome(t, stepAct(context.Background(), sc, oneActionPlan(outsideCap, envID)))

	if env.acted != 0 {
		t.Fatal("an action refused for quota reached its environment")
	}
	if got.Result.Success || got.Result.OutcomeUnknown {
		t.Errorf("result = %+v, want a refusal whose outcome is known", got.Result)
	}
}

// silentPack is a pack's server that never answers until release is closed.
type silentPack struct{ release chan struct{} }

func (*silentPack) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{outsideCap, insideCap}, nil
}

func (p *silentPack) CallTool(context.Context, domain.CallContract, capability.CapabilityID, map[string]any) (environment.ActionResult, error) {
	<-p.release
	return environment.ActionResult{}, nil
}

// servedSoftwareEnv is an environment of the pack the silent server serves.
type servedSoftwareEnv struct{ cutEnv }

func (*servedSoftwareEnv) Domain() string { return "software" }

// The loop reads the declaration from the registry and hands it to the
// gateway, whose own timeout is what cuts this call.
func TestTheLoopTellsTheGatewayWhichCallsMayChangeSomething(t *testing.T) {
	const envID = "software.env.communication"
	for _, tc := range []struct {
		capID   string
		unknown bool
	}{
		{outsideCap, true},
		{insideCap, false},
	} {
		t.Run(tc.capID, func(t *testing.T) {
			sc := outcomeFixture(t, &servedSoftwareEnv{cutEnv{provEnv: provEnv{id: envID}}})
			pack := &silentPack{release: make(chan struct{})}
			t.Cleanup(func() { close(pack.release) })
			gw := gateway.New(sc.svc.store, sc.svc.quota, sc.svc.costs).WithCredentials(nil, 200*time.Millisecond)
			if err := gw.ServePack(context.Background(), "software", pack); err != nil {
				t.Fatalf("serve the pack: %v", err)
			}
			sc.svc.gateway = gw

			got := onlyOutcome(t, stepAct(context.Background(), sc, oneActionPlan(tc.capID, envID)))

			if got.Result.Success {
				t.Error("Success = true for a call the gateway timed out")
			}
			if got.Result.OutcomeUnknown != tc.unknown {
				t.Errorf("OutcomeUnknown = %v, want %v (error %q)", got.Result.OutcomeUnknown, tc.unknown, got.Result.Error)
			}
		})
	}
}
