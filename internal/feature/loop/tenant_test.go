package loop

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/bsenel/karakuri/internal/core/capability"
	corecontainer "github.com/bsenel/karakuri/internal/core/container"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	featurecontainer "github.com/bsenel/karakuri/internal/feature/container"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// Phase 39 step 5, slice S2: the orchestrator names the tenant of every call
// from the twin's organisation. The tenant is the nearest org the twin's
// declared membership reaches (container.TenantOf); a twin in no org has the
// empty tenant, as every call had before this step. A twin whose tenant cannot
// be told, because its membership reaches two orgs or cannot be read, gets no
// call and no environment with the empty tenant: the empty tenant is served
// with the deployment's own secret, so falling back to it would hand one
// tenant's work the deployment's credentials.
//
// The packs here are the neutral stubs of pack_signals_test.go.

// placeTwin declares twinID's membership in containers built for the test.
func placeTwin(t *testing.T, store storage.StorageAdapter, twinID string, containerIDs ...string) {
	t.Helper()
	if err := featurecontainer.NewService(store).SetResourceContainers(context.Background(), "twin", twinID, containerIDs); err != nil {
		t.Fatalf("declare the membership of %s: %v", twinID, err)
	}
}

func createContainer(t *testing.T, store storage.StorageAdapter, kind corecontainer.Kind, name, parent string) corecontainer.Container {
	t.Helper()
	c, err := featurecontainer.NewService(store).Create(context.Background(), featurecontainer.CreateRequest{Kind: kind, Name: name, ParentID: parent})
	if err != nil {
		t.Fatalf("create %s %q: %v", kind, name, err)
	}
	return c
}

// withTwin gives the fixture's objective a twin and saves it.
func withTwin(t *testing.T, svc *serviceImpl, obj objective.Objective, twinID string) objective.Objective {
	t.Helper()
	obj.TwinID = twinID
	if err := svc.store.SaveObjective(context.Background(), obj); err != nil {
		t.Fatalf("save objective: %v", err)
	}
	return obj
}

func TestAPassOfATwinInAnOrgCallsThePackWithThatOrgAsTheTenant(t *testing.T) {
	called := newLifecyclePack(toolCheck)
	svc, req, _ := packLoopFixture(t, signalPlan(plannedTool(toolCheck)), called)
	acme := createContainer(t, svc.store, corecontainer.KindOrg, "acme", "")
	eng := createContainer(t, svc.store, corecontainer.KindTeam, "Engineering", acme.ID)
	req.Objective = withTwin(t, svc, req.Objective, "twin-acme")
	placeTwin(t, svc.store, "twin-acme", eng.ID)

	runBounded(t, svc, req)

	calls := called.toolCalls()
	if len(calls) != 1 {
		t.Fatalf("the pack received %d tool calls, want the pass's one action", len(calls))
	}
	if got := calls[0].contract.TenantID; got != acme.ID {
		t.Errorf("the call contract's TenantID = %q, want %q: the twin's team belongs to that org", got, acme.ID)
	}
	if got := calls[0].contract.TwinID; got != "twin-acme" {
		t.Errorf("the call contract's TwinID = %q, want twin-acme", got)
	}

	// A signal keyed on another tenant than its calls would name a pass the
	// pack never kept, and would not reach it at all: the gateway matches a
	// signal to the packs it called on the tenant too.
	passEnded := called.received(domain.ToolPassEnded)
	if len(passEnded) != 1 {
		t.Fatalf("the pack received %d pass-ended signals, want one: a signal without the call's tenant does not reach the pack", len(passEnded))
	}
	if got := passEnded[0].contract.TenantID; got != acme.ID {
		t.Errorf("pass-ended TenantID = %q, want %q, the tenant its calls carried", got, acme.ID)
	}
	if passKey(passEnded[0].contract) != passKey(calls[0].contract) {
		t.Errorf("pass-ended names %+v, the call named %+v; the signal must name the pass the call did", passEnded[0].contract, calls[0].contract)
	}
	objectiveEnded := called.received(domain.ToolObjectiveEnded)
	if len(objectiveEnded) != 1 {
		t.Fatalf("the pack received %d objective-ended signals, want one: a signal without the call's tenant does not reach the pack", len(objectiveEnded))
	}
	if got := objectiveEnded[0].contract.TenantID; got != acme.ID {
		t.Errorf("objective-ended TenantID = %q, want %q", got, acme.ID)
	}
}

// A twin in no org is every twin before this step: its calls and signals carry
// the empty tenant, and the pack serves them with the deployment's secret.
func TestAPassOfATwinInNoOrgCallsThePackWithTheEmptyTenant(t *testing.T) {
	called := newLifecyclePack(toolCheck)
	svc, req, _ := packLoopFixture(t, signalPlan(plannedTool(toolCheck)), called)
	project := createContainer(t, svc.store, corecontainer.KindProject, "cross-org", "")
	req.Objective = withTwin(t, svc, req.Objective, "twin-loose")
	placeTwin(t, svc.store, "twin-loose", project.ID)

	runBounded(t, svc, req)

	calls := called.toolCalls()
	if len(calls) != 1 {
		t.Fatalf("the pack received %d tool calls, want one", len(calls))
	}
	if got := calls[0].contract.TenantID; got != "" {
		t.Errorf("TenantID = %q for a twin in no org, want the empty tenant", got)
	}
	if got := called.received(domain.ToolPassEnded); len(got) != 1 || got[0].contract.TenantID != "" {
		t.Errorf("pass-ended signals = %+v, want one with the empty tenant", got)
	}
	if got := called.received(domain.ToolObjectiveEnded); len(got) != 1 || got[0].contract.TenantID != "" {
		t.Errorf("objective-ended signals = %+v, want one with the empty tenant", got)
	}
}

// A twin whose membership reaches two orgs has no tenant the orchestrator can
// name. Its action fails with an error the outcome records, the pack's server
// is never called (not with the empty tenant, not with either org), and the
// gateway's audit row records the failure like any failed action.
func TestACallOfATwinWhoseTenantCannotBeToldFailsAndNeverReachesThePack(t *testing.T) {
	ctx := context.Background()
	pack := newLifecyclePack(toolWrite, toolRun)
	sc, env := shareFixture(t, pack, "loop-tenant-0001")
	acme := createContainer(t, sc.svc.store, corecontainer.KindOrg, "acme", "")
	globex := createContainer(t, sc.svc.store, corecontainer.KindOrg, "globex", "")
	placeTwin(t, sc.svc.store, sc.twinID, acme.ID, globex.ID)

	outcomes := stepAct(ctx, sc, plan{
		Confidence: 0.9,
		Actions:    []plannedAction{{CapabilityID: toolRun, EnvID: signalEnv}},
	})

	if calls := pack.toolCalls(); len(calls) != 0 {
		t.Errorf("the pack's server received %+v; a call whose tenant cannot be told must not reach it", calls)
	}
	if n := env.count(); n != 0 {
		t.Errorf("the in-process environment ran %d actions; the call goes nowhere", n)
	}
	if len(outcomes) != 1 {
		t.Fatalf("outcomes = %+v, want the one action", outcomes)
	}
	out := outcomes[0]
	if out.Result.Success || !out.Errored {
		t.Errorf("outcome = %+v, want the action failed and errored", out)
	}
	if !strings.Contains(strings.ToLower(out.Result.Error), "tenant") {
		t.Errorf("the recorded error %q does not say the tenant could not be told", out.Result.Error)
	}

	rows, err := sc.svc.store.ListToolEvents(ctx, storage.ToolEventFilter{ObjectiveID: string(sc.obj.ID)})
	if err != nil {
		t.Fatalf("list tool events: %v", err)
	}
	var mine []storage.ToolEvent
	for _, r := range rows {
		if r.Capability == toolRun {
			mine = append(mine, r)
		}
	}
	if len(mine) != 1 {
		t.Fatalf("audit rows for the action = %+v, want exactly one, like any failed action", mine)
	}
	if mine[0].Success {
		t.Errorf("the audit row says the action succeeded: %+v", mine[0])
	}
	if mine[0].Kind != storage.ToolEventExecute {
		t.Errorf("audit row kind = %q, want %q: it is a failed action, not a refusal of authority or quota", mine[0].Kind, storage.ToolEventExecute)
	}
}

// tenantRecordingEnv is an environment that sees: it observes and hashes.
type tenantRecordingEnv struct{ id environment.EnvironmentID }

func (e *tenantRecordingEnv) ID() environment.EnvironmentID { return e.id }
func (e *tenantRecordingEnv) Domain() string                { return "test" }
func (e *tenantRecordingEnv) Observe(context.Context, environment.ObservationQuery) (environment.Observation, error) {
	return environment.Observation{EnvID: e.id}, nil
}
func (e *tenantRecordingEnv) Act(context.Context, environment.Action) (environment.ActionResult, error) {
	return environment.ActionResult{Success: true}, nil
}
func (e *tenantRecordingEnv) Subscribe(context.Context, environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	return nil, nil
}
func (e *tenantRecordingEnv) Snapshot(context.Context) (environment.EnvironmentSnapshot, error) {
	return environment.EnvironmentSnapshot{EnvID: e.id, SHA: "sha-" + string(e.id)}, nil
}

// tenantRegistry registers a pack environment and a tool-source environment,
// each recording the build contexts it is handed.
func tenantRegistry(t *testing.T) (*environment.Registry, func() []environment.BuildContext) {
	t.Helper()
	var mu sync.Mutex
	var built []environment.BuildContext
	reg := environment.NewRegistry()
	for _, f := range []struct {
		id     environment.EnvironmentID
		domain string
	}{
		{"test.env.tenant", "test"},
		{"mcp.env.tenant", capability.MCPDomain},
	} {
		id := f.id
		if err := reg.Register(environment.Factory{
			EnvID:  id,
			Domain: f.domain,
			Build: func(ctx environment.BuildContext) (environment.Environment, error) {
				mu.Lock()
				built = append(built, ctx)
				mu.Unlock()
				return &tenantRecordingEnv{id: id}, nil
			},
		}); err != nil {
			t.Fatalf("register %s: %v", id, err)
		}
	}
	return reg, func() []environment.BuildContext {
		mu.Lock()
		defer mu.Unlock()
		return append([]environment.BuildContext(nil), built...)
	}
}

func TestBuildEnvironmentsPutsTheTwinsTenantOnTheBuildContext(t *testing.T) {
	ctx := context.Background()
	svc, _, store := newResumeFixture(t)
	acme := createContainer(t, store, corecontainer.KindOrg, "acme", "")
	eng := createContainer(t, store, corecontainer.KindTeam, "Engineering", acme.ID)
	placeTwin(t, store, "twin-acme", eng.ID)
	reg, built := tenantRegistry(t)

	envs := BuildEnvironments(ctx, store, reg, svc.hub, objective.Objective{ID: "obj-tenant", Domain: "test", TwinID: "twin-acme"})

	if len(envs) != 2 {
		t.Fatalf("built %d environments, want the pack's and the tool source's", len(envs))
	}
	got := built()
	if len(got) != 2 {
		t.Fatalf("factories were handed %d build contexts, want two", len(got))
	}
	for _, bc := range got {
		if bc.TenantID != acme.ID {
			t.Errorf("BuildContext = %+v, want TenantID %q", bc, acme.ID)
		}
		if bc.TwinID != "twin-acme" {
			t.Errorf("BuildContext.TwinID = %q, want twin-acme", bc.TwinID)
		}
	}
}

// A twin whose tenant cannot be told gets no environment built for it: built
// with the empty tenant, the environment would see with the deployment's own
// secret. Nor is it left out: reconcile hashes exactly these environments, and
// one that disappeared reads as drift (compare: "an environment that has
// disappeared since the last convergence changed the world"), so leaving them
// out would be a false move, not blindness. Each is there under its own ID and
// cannot see: Observe errs, Snapshot has no SHA (AGENTS.md rule 10).
func TestBuildEnvironmentsForATwinWhoseTenantCannotBeToldBuildsBlindEnvironments(t *testing.T) {
	ctx := context.Background()
	svc, _, store := newResumeFixture(t)
	acme := createContainer(t, store, corecontainer.KindOrg, "acme", "")
	globex := createContainer(t, store, corecontainer.KindOrg, "globex", "")
	placeTwin(t, store, "twin-split", acme.ID, globex.ID)
	reg, built := tenantRegistry(t)

	envs := BuildEnvironments(ctx, store, reg, svc.hub, objective.Objective{ID: "obj-split", Domain: "test", TwinID: "twin-split"})

	for _, bc := range built() {
		if bc.TenantID == "" {
			t.Errorf("a factory was handed %+v: an environment built with the empty tenant sees with the deployment's secret", bc)
		}
	}
	ids := map[environment.EnvironmentID]bool{}
	for _, env := range envs {
		ids[env.ID()] = true
		if _, err := env.Observe(ctx, environment.ObservationQuery{}); err == nil {
			t.Errorf("environment %s observed for a twin whose tenant cannot be told; it must say it cannot see", env.ID())
		} else if !strings.Contains(strings.ToLower(err.Error()), "tenant") {
			t.Errorf("environment %s Observe error = %q; it should say the tenant cannot be told", env.ID(), err)
		}
		snap, err := env.Snapshot(ctx)
		if err == nil && snap.SHA != "" {
			t.Errorf("environment %s hashed to %q; a blind environment has no SHA", env.ID(), snap.SHA)
		}
	}
	for _, want := range []environment.EnvironmentID{"test.env.tenant", "mcp.env.tenant"} {
		if !ids[want] {
			t.Errorf("environments = %v, want %s there and blind, not left out", ids, want)
		}
	}
}
