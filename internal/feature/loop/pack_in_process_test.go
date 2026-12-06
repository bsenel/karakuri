package loop

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/telemetry"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// Phase 39 step 6, slice S5: after this step the in-process capability path is
// removed for a pack that has a server (docs/roadmap.md, ADR 028 section b).
// An action resolved to an environment of a pack whose server is registered
// never runs that environment's Act in process: what the server lists goes to
// the server, and what it does not list fails, saying so. An environment of a
// pack with no server still runs in process, and an unrouted action still
// fails as before.
//
// A call routed to a pack's server is still a tool call the loop made: it has
// its one execute_tool span and, while it runs, a stop's audit record names it
// (Phase 29 step 2, Phase 37 step 5).

const (
	softwareEnv      = "software.env.cli_agent"
	softwareWrite    = "software.act.write_code"
	softwareUnlisted = "software.act.not_served"
)

// domainCounter is an environment of a given domain that counts the actions
// that reached its Act.
type domainCounter struct {
	inProcessCounter
	domain string
}

func (e *domainCounter) Domain() string { return e.domain }

func newDomainCounter(id, domain string) *domainCounter {
	return &domainCounter{inProcessCounter: inProcessCounter{provEnv: provEnv{id: environment.EnvironmentID(id)}}, domain: domain}
}

// softwarePackFixture is a step context with envs built, whose gateway serves
// the software pack's server (listing softwareWrite only) over a store that
// records the gateway's rows.
func softwarePackFixture(t *testing.T, envs ...environment.Environment) (*stepContext, *lifecyclePack, *gatewayAuditStore) {
	t.Helper()
	sc := decideFixture(t, coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions})
	sc.loopID = "loop-s5"
	sc.state.id = sc.loopID
	sc.envs = envs
	store := &gatewayAuditStore{StorageAdapter: sc.svc.store}
	gw := gateway.New(store, karakuriquota.Deps{}, sc.svc.costs)
	pack := newLifecyclePack(softwareWrite)
	if err := gw.ServePack(context.Background(), "software", pack); err != nil {
		t.Fatalf("serve the software pack: %v", err)
	}
	sc.svc.gateway = gw
	return sc, pack, store
}

// The control: a capability the server lists goes to the server, never to
// the environment's Act. Passes before S5.
func TestAnActionOfASoftwareEnvironmentTheServerListsGoesToTheServerNotInProcess(t *testing.T) {
	env := newDomainCounter(softwareEnv, "software")
	sc, pack, _ := softwarePackFixture(t, env)

	outcomes := stepAct(context.Background(), sc, plan{
		Confidence: 0.9,
		Actions:    []plannedAction{{CapabilityID: softwareWrite, EnvID: softwareEnv, Params: map[string]any{"content": "x"}}},
	})

	if n := env.count(); n != 0 {
		t.Errorf("the software environment's Act ran %d times in process, want none", n)
	}
	if calls := pack.toolCalls(); len(calls) != 1 {
		t.Errorf("the pack's server received %d calls, want the one action", len(calls))
	}
	if len(outcomes) != 1 || outcomes[0].Errored {
		t.Errorf("outcomes = %+v, want one action carried out by the server", outcomes)
	}
}

// S5: a capability the server does not list, which the plan sent to a
// software environment by env_id, has no in-process path left. It fails,
// errored, saying the pack's server does not serve it, with one audit row.
func TestAnActionOfASoftwareEnvironmentTheServerDoesNotListNeverRunsInProcess(t *testing.T) {
	env := newDomainCounter(softwareEnv, "software")
	sc, pack, store := softwarePackFixture(t, env)

	outcomes := stepAct(context.Background(), sc, plan{
		Confidence: 0.9,
		Actions:    []plannedAction{{CapabilityID: softwareUnlisted, EnvID: softwareEnv, Params: map[string]any{"branch": "karakuri/x"}}},
	})

	if n := env.count(); n != 0 {
		t.Errorf("the software environment's Act ran %d times in process; with the pack's server registered it has no in-process path", n)
	}
	if calls := pack.toolCalls(); len(calls) != 0 {
		t.Errorf("the pack's server received %+v for a tool it does not list", calls)
	}
	if len(outcomes) != 1 {
		t.Fatalf("outcomes = %+v, want one", outcomes)
	}
	o := outcomes[0]
	if !o.Errored || o.Result.Success {
		t.Errorf("outcome = %+v; an action nothing may run is errored and failed", o)
	}
	if o.Err == nil || !strings.Contains(o.Err.Error(), "not serve") || !strings.Contains(o.Err.Error(), softwareUnlisted) {
		t.Errorf("outcome error = %v; it must say the pack's server does not serve %s", o.Err, softwareUnlisted)
	}
	if rows := rowsFor(store, softwareUnlisted); len(rows) != 1 || rows[0].Success {
		t.Errorf("audit rows for %s = %+v, want exactly one failed row", softwareUnlisted, rows)
	}
}

// rowsFor is the gateway's rows naming capability.
func rowsFor(store *gatewayAuditStore, capID string) []gatewayRow {
	var out []gatewayRow
	for _, r := range store.saved() {
		if r.Capability == capID {
			out = append(out, gatewayRow{Capability: r.Capability, Success: r.Success})
		}
	}
	return out
}

type gatewayRow struct {
	Capability string
	Success    bool
}

// Controls: an environment of a pack with no server, of any other domain and
// of the mcp domain, still runs in process with the software pack's server
// registered.
func TestAnEnvironmentOfAPackWithNoServerStillRunsInProcess(t *testing.T) {
	for _, tc := range []struct{ id, domain, capID string }{
		{"test.env.other", "test", "test.act.other"},
		{"mcp.env.github", "mcp", "mcp.github.create_issue"},
	} {
		t.Run(tc.domain, func(t *testing.T) {
			env := newDomainCounter(tc.id, tc.domain)
			sc, pack, store := softwarePackFixture(t, env)

			outcomes := stepAct(context.Background(), sc, plan{
				Confidence: 0.9,
				Actions:    []plannedAction{{CapabilityID: tc.capID, EnvID: tc.id}},
			})

			if n := env.count(); n != 1 {
				t.Errorf("the %s environment's Act ran %d times, want once in process", tc.domain, n)
			}
			if calls := pack.toolCalls(); len(calls) != 0 {
				t.Errorf("the software pack's server received %+v for another pack's action", calls)
			}
			if len(outcomes) != 1 || outcomes[0].Errored {
				t.Errorf("outcomes = %+v, want one action carried out in process", outcomes)
			}
			if rows := rowsFor(store, tc.capID); len(rows) != 1 {
				t.Errorf("audit rows for %s = %+v, want exactly one", tc.capID, rows)
			}
		})
	}
}

// Control: an action no environment takes keeps today's unrouted error text,
// StateDelta status and adapter_skipped event with the pack's server
// registered.
func TestAnUnroutedActionStillFailsAsUnroutedWithAPackServerRegistered(t *testing.T) {
	env := newDomainCounter(softwareEnv, "software")
	sc, pack, _ := softwarePackFixture(t, env, newDomainCounter("test.env.other", "test"))
	ctx := context.Background()
	events, unsub := sc.svc.hub.Subscribe(ctx, "obj:"+string(sc.obj.ID))
	defer unsub()

	outcomes := stepAct(ctx, sc, plan{
		Confidence: 0.9,
		Actions:    []plannedAction{{CapabilityID: "test.act.nowhere", EnvID: "test.env.missing"}},
	})

	if len(outcomes) != 1 {
		t.Fatalf("outcomes = %+v, want one", outcomes)
	}
	r := outcomes[0].Result
	if r.Success || !strings.Contains(r.Error, `no environment matches env_id="test.env.missing"`) {
		t.Errorf("result error = %q, want today's unrouted text", r.Error)
	}
	if r.StateDelta["status"] != "unrouted" {
		t.Errorf("StateDelta = %v, want status unrouted", r.StateDelta)
	}
	if n := env.count(); n != 0 || len(pack.toolCalls()) != 0 {
		t.Errorf("an unrouted action reached Act %d times and the pack %d times, want neither", n, len(pack.toolCalls()))
	}
	if !sawAdapterSkipped(events, "test.act.nowhere") {
		t.Error("no adapter_skipped event for the unrouted action")
	}
}

// An action no environment of the objective takes is unrouted even when the
// pack's server lists its capability: the server is not called and no
// credential is minted.
func TestAServedToolAtAnEnvironmentTheObjectiveLacksNeverReachesThePack(t *testing.T) {
	sc, pack, _ := softwarePackFixture(t)
	issuer := &countingIssuer{}
	sc.svc.gateway.WithCredentials(issuer, time.Minute)
	// A credential is scoped to a twin, so the call needs one to be able to
	// mint any.
	sc.twinID = "twin-unrouted"

	outcomes := stepAct(context.Background(), sc, plan{
		Confidence: 0.9,
		Actions:    []plannedAction{{CapabilityID: softwareWrite, EnvID: "test.env.missing", Params: map[string]any{"content": "x"}}},
	})

	if calls := pack.toolCalls(); len(calls) != 0 {
		t.Errorf("the pack's server received %d calls for an action no environment takes, want none", len(calls))
	}
	if len(outcomes) != 1 {
		t.Fatalf("outcomes = %+v, want one", outcomes)
	}
	r := outcomes[0].Result
	if r.Success || r.StateDelta["status"] != "unrouted" {
		t.Errorf("result = %+v, want the unrouted failure", r)
	}
	if n := issuer.issued(); n != 0 {
		t.Errorf("issued %d credentials for an unrouted action, want none", n)
	}
}

func sawAdapterSkipped(events <-chan event.Event, capID string) bool {
	deadline := time.After(2 * time.Second)
	for {
		select {
		case e, ok := <-events:
			if !ok {
				return false
			}
			if e.Type == event.TypeAdapterSkipped {
				if p := e.Payload; p["capability"] == capID && p["reason"] == "unrouted" {
					return true
				}
			}
		case <-deadline:
			return false
		}
	}
}

// routedFixture is a step context with one environment, signalEnv, whose
// gateway routes toolWrite to server, traced by a recording tracer.
func routedFixture(t *testing.T, server domain.PackServer) (*stepContext, *recordingTracer, *inProcessCounter) {
	t.Helper()
	sc := decideFixture(t, coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions})
	sc.loopID = "loop-s5-span"
	sc.state.id = sc.loopID
	env := &inProcessCounter{provEnv: provEnv{id: signalEnv}}
	sc.envs = []environment.Environment{env}
	gw := gateway.New(sc.svc.store, karakuriquota.Deps{}, sc.svc.costs)
	if server != nil {
		if err := gw.ServePack(context.Background(), "test", server); err != nil {
			t.Fatalf("serve the pack: %v", err)
		}
	}
	sc.svc.gateway = gw
	tr := &recordingTracer{}
	sc.svc.tracer = tr
	return sc, tr, env
}

func writeAction() plan {
	return plan{
		Confidence: 0.9,
		Actions:    []plannedAction{{CapabilityID: toolWrite, EnvID: signalEnv, Params: map[string]any{"content": "x", "work_line": "karakuri/s5", "branch": "decoy"}}},
	}
}

// refPack plans its ref from a parameter the orchestrator has never heard of.
type refPack struct{ manyAgentPack }

func (p *refPack) PlannedRef(_ capability.CapabilityID, params map[string]any) (project, base, ref string, ok bool) {
	ref, ok = params["work_line"].(string)
	return "", "", ref, ok && ref != ""
}

// oneToolSpan runs plan p under a root span and returns the one execute_tool
// span it opened, failing when there is not exactly one.
func oneToolSpan(t *testing.T, sc *stepContext, tr *recordingTracer, p plan) (recordedSpan, int) {
	t.Helper()
	ctx, root := tr.Start(context.Background(), "root")
	stepAct(ctx, sc, p)
	root.End()
	tools := tr.named("execute_tool ")
	if len(tools) != 1 {
		t.Fatalf("execute_tool spans = %d, want exactly one for the one call", len(tools))
	}
	return tools[0], tr.snapshot()[0].id
}

// A call routed to a pack's server opens the execute_tool span an in-process
// call opens, with the same name and attributes.
func TestACallRoutedToAPackHasTheExecuteToolSpanAnInProcessCallHas(t *testing.T) {
	inSC, inTr, inEnv := routedFixture(t, nil)
	want, _ := oneToolSpan(t, inSC, inTr, writeAction())
	if inEnv.count() != 1 {
		t.Fatalf("the in-process reference call ran Act %d times, want once", inEnv.count())
	}

	pack := newLifecyclePack(toolWrite)
	sc, tr, env := routedFixture(t, pack)
	got, rootID := oneToolSpan(t, sc, tr, writeAction())

	if env.count() != 0 || len(pack.toolCalls()) != 1 {
		t.Fatalf("Act ran %d times and the pack %d; the call must go to the pack", env.count(), len(pack.toolCalls()))
	}
	if got.name != want.name {
		t.Errorf("span name = %q, want %q as in process", got.name, want.name)
	}
	if !reflect.DeepEqual(got.attrs, want.attrs) {
		t.Errorf("span attributes = %v, want the in-process call's %v", got.attrs, want.attrs)
	}
	if got.attrs[telemetry.GenAIOperationName] != telemetry.OpExecuteTool ||
		got.attrs[telemetry.GenAIToolName] != toolWrite ||
		got.attrs[telemetry.AttrKarakuriEnvironmentID] != signalEnv {
		t.Errorf("span attributes = %v, want the operation, the tool %s and the environment %s", got.attrs, toolWrite, signalEnv)
	}
	if got.parent != rootID || !got.ended || got.err != "" {
		t.Errorf("span = %+v; want a child of the root, ended, with no error", got)
	}
}

func TestACallAPackFailsSetsTheErrorOnItsExecuteToolSpan(t *testing.T) {
	pack := &refusingPack{}
	sc, tr, _ := routedFixture(t, pack)

	got, _ := oneToolSpan(t, sc, tr, writeAction())

	if pack.count() != 1 {
		t.Fatalf("the pack received %d calls, want the one it refused", pack.count())
	}
	if got.err == "" || !got.ended {
		t.Errorf("span = %+v; the pack refused the call, so the span is ended with its error", got)
	}
}

// Controls: a call the quota refused and an unrouted call ran no tool and
// open no span, with a pack's server registered.
func TestAQuotaRefusedOrUnroutedCallOpensNoSpanWithAPackServer(t *testing.T) {
	t.Run("quota refused", func(t *testing.T) {
		pack := newLifecyclePack(toolWrite)
		sc, tr, _ := routedFixture(t, pack)
		gw := gateway.New(sc.svc.store, quotaOver(refusingBackend{}), sc.svc.costs)
		if err := gw.ServePack(context.Background(), "test", pack); err != nil {
			t.Fatalf("serve the pack: %v", err)
		}
		sc.svc.gateway = gw

		stepAct(context.Background(), sc, writeAction())

		if spans := tr.named("execute_tool "); len(spans) != 0 {
			t.Errorf("execute_tool spans = %d for a call the quota refused, want none", len(spans))
		}
		if len(pack.toolCalls()) != 0 {
			t.Error("the quota-refused call reached the pack")
		}
	})
	t.Run("unrouted", func(t *testing.T) {
		pack := newLifecyclePack(toolWrite)
		sc, tr, _ := routedFixture(t, pack)

		stepAct(context.Background(), sc, plan{
			Confidence: 0.9,
			Actions:    []plannedAction{{CapabilityID: "test.act.nowhere", EnvID: "test.env.missing"}},
		})

		if spans := tr.named("execute_tool "); len(spans) != 0 {
			t.Errorf("execute_tool spans = %d for an unrouted call, want none", len(spans))
		}
	})
}

// While a call routed to a pack runs, a stop's audit record names it as the
// cut action, with its capability, environment and the ref the pack reads from
// the plan (Phase 37 step 5). The pack names the parameter, not the loop: the
// ref is the one a pack reading "work_line" returns, not the decoy "branch".
func TestAStopDuringACallRoutedToAPackNamesItsCapabilityEnvironmentAndRef(t *testing.T) {
	pack := newLifecyclePack(toolWrite)
	pack.block = true
	sc, _, _ := routedFixture(t, pack)
	sc.svc.domReg = registryWith(t, &refPack{manyAgentPack{id: "refs"}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		stepAct(ctx, sc, writeAction())
	}()
	select {
	case <-pack.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the pack never received the call")
	}

	_, cut := sc.state.actions()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stepAct did not return once its context was cancelled")
	}

	if cut == nil {
		t.Fatal("no action in flight while the pack ran the call; a stop's audit record would name nothing")
	}
	if cut.CapabilityID != toolWrite || cut.EnvID != signalEnv || cut.Ref != "karakuri/s5" {
		t.Errorf("the cut action = %+v, want capability %s, environment %s and ref karakuri/s5", *cut, toolWrite, signalEnv)
	}
}
