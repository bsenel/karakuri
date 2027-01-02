package loop

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	"github.com/bsenel/karakuri/internal/platform/storage"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// Phase 54 step 1b: the loop writes one model call record, of kind coding
// agent, for each run an action's result carries, and only for a capability
// that declares Delegates.

const usageEnvID environment.EnvironmentID = "test.env.agent"

// usageCap stays untyped, as it is used as more than one string type.
const usageCap = "test.act.delegate"

// usageStore is the loop's store, keeping the model call records written
// through it. Like a real write it fails under a cancelled context.
type usageStore struct {
	storage.StorageAdapter
	err error

	mu      sync.Mutex
	tried   int
	records []coreagent.ModelCallRecord
}

func (s *usageStore) RecordModelCall(ctx context.Context, r coreagent.ModelCallRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tried++
	if err := errors.Join(ctx.Err(), s.err); err != nil {
		return err
	}
	s.records = append(s.records, r)
	return nil
}

// usageEnv answers every action with result.
type usageEnv struct {
	provEnv
	result environment.ActionResult
	during func()
}

func (e *usageEnv) Act(context.Context, environment.Action) (environment.ActionResult, error) {
	if e.during != nil {
		e.during()
	}
	return e.result, nil
}

// usageServer is a pack's server answering its one tool with result.
type usageServer struct {
	tool   capability.CapabilityID
	result environment.ActionResult
}

func (s usageServer) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{s.tool}, nil
}

func (s usageServer) CallTool(_ context.Context, _ domain.CallContract, tool capability.CapabilityID, _ map[string]any) (environment.ActionResult, error) {
	if tool != s.tool {
		return environment.ActionResult{Success: true}, nil
	}
	return s.result, nil
}

// usageResult carries a run that reported some counts and one that reported
// none.
func usageResult() environment.ActionResult {
	input, zero, output := 7321, 0, 6210
	return environment.ActionResult{Success: true, AgentRuns: []environment.CodingAgentRun{
		{Adapter: "claude_code", Model: "sonnet", PromptBytes: 41,
			Usage: environment.TokenUsage{InputTokens: &input, CacheReadTokens: &zero, OutputTokens: &output}},
		{Adapter: "cursor_cli", PromptBytes: 9, Failed: true},
	}}
}

// usageFixture is a pass whose one environment returns result for capID, which
// declares Delegates when delegates is set.
func usageFixture(t *testing.T, capID string, delegates bool, result environment.ActionResult) (*stepContext, *usageStore, *usageEnv) {
	t.Helper()
	sc := decideFixture(t, coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions})
	sc.iteration = 3
	env := &usageEnv{provEnv: provEnv{id: usageEnvID}, result: result}
	sc.envs = []environment.Environment{env}
	caps := capability.NewRegistry()
	if err := caps.Register(capability.Capability{
		ID: capability.CapabilityID(capID), Name: "Agent", Domain: "test", Writes: true, Delegates: delegates,
	}); err != nil {
		t.Fatalf("register: %v", err)
	}
	sc.svc.capReg = caps
	store := &usageStore{StorageAdapter: sc.svc.store}
	sc.svc.store = store
	return sc, store, env
}

func usagePlan(capID string) plan {
	return plan{Confidence: 0.9, Actions: []plannedAction{{CapabilityID: capID, EnvID: string(usageEnvID)}}}
}

// wantUsageRecords requires one record for each run of usageResult.
func wantUsageRecords(t *testing.T, sc *stepContext, store *usageStore) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	runs := usageResult().AgentRuns
	if len(store.records) != len(runs) {
		t.Fatalf("wrote %d model call records, want %d: %+v", len(store.records), len(runs), store.records)
	}
	for i, run := range runs {
		got := store.records[i]
		if got.At.IsZero() {
			t.Errorf("record %d has no time", i)
		}
		got.At = time.Time{}
		want := coreagent.ModelCallRecord{
			Call: coreagent.Call{Kind: coreagent.CallCodingAgent, ObjectiveID: string(sc.obj.ID),
				LoopID: sc.loopID, Iteration: 3},
			Provider: run.Adapter, Model: run.Model, UserBytes: run.PromptBytes, Failed: run.Failed,
			InputTokens: run.Usage.InputTokens, CacheReadTokens: run.Usage.CacheReadTokens,
			CacheWriteTokens: run.Usage.CacheWriteTokens, OutputTokens: run.Usage.OutputTokens,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("record %d = %+v, want %+v", i, got, want)
		}
	}
}

// An entry with no usage gives a record whose counts are unknown.
func TestUsageOfACodingAgentRunIsRecorded(t *testing.T) {
	sc, store, _ := usageFixture(t, usageCap, true, usageResult())

	stepAct(context.Background(), sc, usagePlan(usageCap))

	wantUsageRecords(t, sc, store)
}

// The pack's server is where a pack's result comes from in a deployment.
func TestUsageFromAPacksServerThroughTheGatewayIsRecorded(t *testing.T) {
	sc, store, _ := usageFixture(t, usageCap, true, environment.ActionResult{})
	gw := gateway.New(store, karakuriquota.Deps{}, sc.svc.costs)
	if err := gw.ServePack(context.Background(), "test", usageServer{tool: usageCap, result: usageResult()}); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}
	sc.svc.gateway = gw

	stepAct(context.Background(), sc, usagePlan(usageCap))

	wantUsageRecords(t, sc, store)
}

func TestUsageOfAFailedActionIsRecorded(t *testing.T) {
	result := usageResult()
	result.Success, result.Error = false, "the run failed"
	sc, store, _ := usageFixture(t, usageCap, true, result)

	stepAct(context.Background(), sc, usagePlan(usageCap))

	wantUsageRecords(t, sc, store)
}

func TestUsageOfACancelledPassIsRecorded(t *testing.T) {
	sc, store, env := usageFixture(t, usageCap, true, usageResult())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	env.during = cancel

	stepAct(ctx, sc, usagePlan(usageCap))

	wantUsageRecords(t, sc, store)
}

// A server this deployment did not write must not be able to write records,
// whatever its tool declares (ADR 022).
func TestUsageFromACapabilityThatDoesNotDelegateWritesNoRecord(t *testing.T) {
	for name, tc := range map[string]struct {
		capID     string
		delegates bool
	}{
		"not declared":        {"test.act.write", false},
		"a third party's MCP": {string(capability.MCPCapabilityID("metrics", "delegate")), true},
	} {
		t.Run(name, func(t *testing.T) {
			sc, store, _ := usageFixture(t, tc.capID, tc.delegates, usageResult())

			outcomes := stepAct(context.Background(), sc, usagePlan(tc.capID))

			if len(outcomes) != 1 || !outcomes[0].Result.Success {
				t.Fatalf("outcomes = %+v, want the action to have run", outcomes)
			}
			if store.tried != 0 {
				t.Errorf("tried to write %d model call records, want none", store.tried)
			}
		})
	}
}

func TestUsageThatCannotBeRecordedDoesNotFailTheAction(t *testing.T) {
	sc, store, _ := usageFixture(t, usageCap, true, usageResult())
	store.err = errors.New("the database is gone")

	outcomes := stepAct(context.Background(), sc, usagePlan(usageCap))

	if len(outcomes) != 1 || !outcomes[0].Result.Success || outcomes[0].Errored {
		t.Errorf("outcomes = %+v, want the one action, succeeded", outcomes)
	}
	if store.tried != 2 {
		t.Errorf("tried to write %d records, want 2: one failed write does not end the rest", store.tried)
	}
}
