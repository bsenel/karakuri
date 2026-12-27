package loop

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
)

type modelCallLog struct {
	mu      sync.Mutex
	records []coreagent.ModelCallRecord
}

func (l *modelCallLog) RecordModelCall(_ context.Context, r coreagent.ModelCallRecord) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, r)
	return nil
}

// sequenceProvider answers each call with the next error or reply. The
// embedded interface is nil: only the methods below are ever called.
type sequenceProvider struct {
	llm.ProviderAdapter
	replies []string
	errs    []error
	calls   int
}

func (p *sequenceProvider) Name() string { return "claude" }

func (p *sequenceProvider) Available(context.Context) bool { return true }

func (p *sequenceProvider) Complete(context.Context, llm.CompletionRequest) (llm.CompletionResponse, error) {
	i := p.calls
	p.calls++
	if i < len(p.errs) && p.errs[i] != nil {
		return llm.CompletionResponse{}, p.errs[i]
	}
	if i < len(p.replies) {
		return llm.CompletionResponse{Content: p.replies[i]}, nil
	}
	return llm.CompletionResponse{}, errors.New("sequenceProvider: no reply left")
}

// recordedStepContext is a step context whose agent is built by the real
// factory, so the record is written where the server writes it.
func recordedStepContext(t *testing.T, p llm.ProviderAdapter, strategy coreagent.ReasoningStrategy) (*stepContext, *modelCallLog) {
	t.Helper()
	log := &modelCallLog{}
	providers := llm.NewRegistry(nil)
	providers.Register(p)
	def := coreagent.Definition{ID: "test-agent", ReasoningStrategy: strategy}
	agent, err := platformagent.NewFactory(providers, event.NewHub(), observability.NewOTel(nil), nil).
		WithModelCallRecorder(log).New(context.Background(), def)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	sc := scriptedReasonContext(t, agent)
	sc.agentDef = def
	sc.obj = objective.Objective{ID: "obj-calls", Title: "test objective"}
	sc.loopID = "loop-calls"
	sc.iteration = 2
	sc.sleep = func(context.Context, time.Duration) {}
	return sc, log
}

func wantCalls(t *testing.T, log *modelCallLog, kinds ...string) {
	t.Helper()
	log.mu.Lock()
	defer log.mu.Unlock()
	if len(log.records) != len(kinds) {
		t.Fatalf("wrote %d model call records, want %v: %+v", len(log.records), kinds, log.records)
	}
	for i, kind := range kinds {
		want := coreagent.Call{Kind: kind, ObjectiveID: "obj-calls", LoopID: "loop-calls", Iteration: 2}
		if got := log.records[i].Call; got != want {
			t.Errorf("record %d = %+v, want %+v", i, got, want)
		}
	}
}

func TestModelCall_ReasonRecordsPlanCritiqueAndRevise(t *testing.T) {
	p := &sequenceProvider{replies: []string{goodPlan, "the draft misses a test", goodPlan}}
	sc, log := recordedStepContext(t, p, coreagent.ReasoningReflexion)

	stepReason(context.Background(), sc, loop.WorldState{})

	wantCalls(t, log, coreagent.CallPlan, coreagent.CallCritique, coreagent.CallRevise)
}

func TestModelCall_ReasonRecordsTheParseRetry(t *testing.T) {
	p := &sequenceProvider{replies: []string{"not a plan", goodPlan}}
	sc, log := recordedStepContext(t, p, coreagent.ReasoningChainOfThought)

	stepReason(context.Background(), sc, loop.WorldState{})

	wantCalls(t, log, coreagent.CallPlan, coreagent.CallRetry)
}

func TestModelCall_ReasonRecordsTheRateLimitRetry(t *testing.T) {
	p := &sequenceProvider{errs: []error{rateLimited()}, replies: []string{"", goodPlan}}
	sc, log := recordedStepContext(t, p, coreagent.ReasoningChainOfThought)

	stepReason(context.Background(), sc, loop.WorldState{})

	wantCalls(t, log, coreagent.CallPlan, coreagent.CallRetry)
}

func TestModelCall_ReasonReviseRecordsRevise(t *testing.T) {
	p := &sequenceProvider{replies: []string{goodPlan}}
	sc, log := recordedStepContext(t, p, coreagent.ReasoningChainOfThought)

	stepReasonRevise(context.Background(), sc,
		plan{Actions: []plannedAction{{CapabilityID: "lint"}}},
		corecheckpoint.Decision{Choice: "modify", Note: "add a test"})

	wantCalls(t, log, coreagent.CallRevise)
}

func TestModelCall_VerifyRecordsJudge(t *testing.T) {
	p := &sequenceProvider{replies: []string{"PASS"}}
	sc, log := recordedStepContext(t, p, coreagent.ReasoningChainOfThought)
	sc.obj.SuccessCriteria = []objective.Criterion{{ID: "c", Description: "it is done"}}

	stepVerify(context.Background(), sc, []actionOutcome{{CapabilityID: "test.act.ok"}})

	wantCalls(t, log, coreagent.CallJudge)
}
