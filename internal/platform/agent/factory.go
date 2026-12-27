// Package agent implements AgentFactory using LangChain Go.
// All LangChain Go imports are confined to this package and internal/platform/llm.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/telemetry"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
)

// Factory implements coreagent.Factory.
type Factory struct {
	providers *llm.Registry
	hub       *event.Hub
	otel      *observability.OTel
	tracer    telemetry.Tracer
	recorder  ModelCallRecorder
}

// NewFactory builds a Factory. A nil tracer means telemetry.NoopTracer.
func NewFactory(providers *llm.Registry, hub *event.Hub, otel *observability.OTel, tracer telemetry.Tracer) *Factory {
	if tracer == nil {
		tracer = telemetry.NoopTracer()
	}
	return &Factory{providers: providers, hub: hub, otel: otel, tracer: tracer}
}

func (f *Factory) New(ctx context.Context, def coreagent.Definition) (coreagent.Agent, error) {
	providerName := def.LLMHints.PreferredProvider
	if providerName == "" {
		providerName = "claude"
	}
	provider, ok := f.providers.Get(providerName)
	if !ok {
		return nil, fmt.Errorf("provider %q not available", providerName)
	}
	return &karakuriAgent{
		def:      def,
		provider: provider,
		hub:      f.hub,
		otel:     f.otel,
		tracer:   f.tracer,
		recorder: f.recorder,
	}, nil
}

type karakuriAgent struct {
	def      coreagent.Definition
	provider llm.ProviderAdapter
	hub      *event.Hub
	otel     *observability.OTel
	tracer   telemetry.Tracer
	recorder ModelCallRecorder
}

func (a *karakuriAgent) Run(ctx context.Context, input coreagent.Input) (coreagent.Output, error) {
	systemPrompt := buildSystemPrompt(a.def, input)
	userPrompt := buildUserPrompt(input)

	// The one point every provider call passes through, so the chat span lives here.
	model := modelOf(a.provider)
	name := telemetry.OpChat
	attrs := []telemetry.Attribute{
		{Key: telemetry.GenAIOperationName, Value: telemetry.OpChat},
		{Key: telemetry.GenAIProviderName, Value: a.provider.Name()},
	}
	if model != "" {
		name += " " + model
		attrs = append(attrs, telemetry.Attribute{Key: telemetry.GenAIRequestModel, Value: model})
	}
	spanCtx, span := a.tracer.Start(ctx, name, attrs...)
	defer span.End()

	start := time.Now()
	resp, err := a.provider.Complete(spanCtx, llm.CompletionRequest{
		SystemPrompt: systemPrompt,
		Messages:     []llm.Message{{Role: "user", Content: userPrompt}},
		Temperature:  a.def.LLMHints.TemperatureMax,
		MaxTokens:    8192,
	})
	a.recordCall(ctx, coreagent.ModelCallRecord{
		Call:     input.Call,
		Provider: a.provider.Name(),
		Model:    model,
		// len of a string is its bytes, not its characters.
		SystemBytes:      len(systemPrompt),
		UserBytes:        len(userPrompt),
		InputTokens:      resp.Usage.InputTokens,
		CacheReadTokens:  resp.Usage.CacheReadTokens,
		CacheWriteTokens: resp.Usage.CacheWriteTokens,
		OutputTokens:     resp.Usage.OutputTokens,
		Failed:           err != nil,
		At:               start,
	})
	if err != nil {
		span.SetError(err.Error())
		return coreagent.Output{}, err
	}
	if resp.InputTokens > 0 {
		span.SetAttributes(telemetry.Attribute{Key: telemetry.GenAIUsageInputTokens, Value: resp.InputTokens})
	}
	if resp.OutputTokens > 0 {
		span.SetAttributes(telemetry.Attribute{Key: telemetry.GenAIUsageOutputTokens, Value: resp.OutputTokens})
	}
	a.recordMetrics(model, resp, time.Since(start))

	a.hub.Publish(ctx, event.Event{
		Type:    event.TypeMemoryLearned,
		Payload: map[string]any{"agent_id": string(a.def.ID), "tokens": resp.TokensUsed},
	})

	return coreagent.Output{
		Content:    resp.Content,
		Confidence: 0.85,
		TokensUsed: resp.TokensUsed,
		Reasoning:  resp.Content,
		// Who served it, so the spend can be attributed. The model name is the
		// adapter's own — a provider that serves several reports which one it
		// used, and one that serves a single model reports that.
		Provider:      a.provider.Name(),
		Model:         model,
		AnsweredModel: resp.AnsweredModel,
	}, nil
}

// recordMetrics records one model call under the legacy metric names and, beside
// them, the GenAI client metrics (Phase 29 Step 1). A provider that does not
// report the input/output split has only its total recorded, under tokens_used:
// a split of zero and zero would be a claim, not an absence.
func (a *karakuriAgent) recordMetrics(model string, resp llm.CompletionResponse, d time.Duration) {
	if a.otel == nil {
		return
	}
	role := a.def.Name
	if role == "" {
		role = string(a.def.ID)
	}
	a.otel.IncAgentInvocation(role)
	a.otel.ObserveAgentLatency(role, d)
	if resp.InputTokens > 0 || resp.OutputTokens > 0 {
		a.otel.RecordChat(a.provider.Name(), model, role, resp.InputTokens, resp.OutputTokens, d)
		return
	}
	a.otel.RecordTokens(role, resp.TokensUsed)
}

func (a *karakuriAgent) Stream(ctx context.Context, input coreagent.Input) (<-chan coreagent.OutputChunk, error) {
	ch := make(chan coreagent.OutputChunk, 8)
	go func() {
		defer close(ch)
		out, err := a.Run(ctx, input)
		if err != nil {
			ch <- coreagent.OutputChunk{Err: err}
			return
		}
		ch <- coreagent.OutputChunk{Content: out.Content, Done: true}
	}()
	return ch, nil
}

func buildSystemPrompt(def coreagent.Definition, input coreagent.Input) string {
	return fmt.Sprintf(
		"You are %s, an autonomous agent. Your reasoning strategy is %s. "+
			"You operate in the %s domain. "+
			"Complete the assigned task and produce structured output.",
		def.Name, string(def.ReasoningStrategy), def.Domain,
	)
}

func buildUserPrompt(input coreagent.Input) string {
	objJSON, _ := json.Marshal(input.Objective)
	memSummary := ""
	if len(input.Memory) > 0 {
		memSummary = fmt.Sprintf("You have %d prior memory entries relevant to this objective.", len(input.Memory))
	}
	return fmt.Sprintf("Objective: %s\n\nTask: %s\n\n%s",
		string(objJSON), input.Task, memSummary)
}

// modelOf reports which model an adapter served, when it can say.
//
// The optional interface rather than a method on ProviderAdapter: most adapters
// wrap a single configured model and a few pick per call, and widening the
// interface would make every adapter answer a question most of them do not
// have. An adapter that stays quiet attributes spend to its provider, which is
// the dimension that matters for a bill.
func modelOf(p llm.ProviderAdapter) string {
	if m, ok := p.(interface{ Model() string }); ok {
		return m.Model()
	}
	return ""
}
