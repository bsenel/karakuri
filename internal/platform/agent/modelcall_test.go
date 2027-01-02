package agent

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
)

// callRecorder keeps every record, and what the context it was written under
// said at that moment.
type callRecorder struct {
	mu      sync.Mutex
	records []coreagent.ModelCallRecord
	ctxErrs []error
	err     error
}

func (r *callRecorder) RecordModelCall(ctx context.Context, rec coreagent.ModelCallRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = append(r.records, rec)
	r.ctxErrs = append(r.ctxErrs, ctx.Err())
	return r.err
}

func (r *callRecorder) only(t *testing.T) coreagent.ModelCallRecord {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.records) != 1 {
		t.Fatalf("wrote %d model call records, want 1: %+v", len(r.records), r.records)
	}
	return r.records[0]
}

// requestProvider keeps the requests it was sent and, like a real adapter,
// fails a call whose context has ended.
type requestProvider struct {
	*modeledProvider
	requests []llm.CompletionRequest
}

func (p *requestProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.CompletionResponse, error) {
	p.requests = append(p.requests, req)
	if err := ctx.Err(); err != nil {
		return llm.CompletionResponse{}, err
	}
	return p.modeledProvider.Complete(ctx, req)
}

func recordedAgent(t *testing.T, p llm.ProviderAdapter, rec ModelCallRecorder) coreagent.Agent {
	t.Helper()
	providers := llm.NewRegistry(nil)
	providers.Register(p)
	f := NewFactory(providers, event.NewHub(), observability.NewOTel(nil), nil).WithModelCallRecorder(rec)
	a, err := f.New(context.Background(), coreagent.Definition{
		ID: "a1", Name: "tester", LLMHints: capability.LLMHints{PreferredProvider: p.Name()},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return a
}

var testCall = coreagent.Call{Kind: coreagent.CallJudge, ObjectiveID: "obj-1", LoopID: "loop-1", Iteration: 4}

func count(v int) *int { return &v }

func wantTokens(t *testing.T, rec coreagent.ModelCallRecord, input, cacheRead, cacheWrite, output *int) {
	t.Helper()
	for _, c := range []struct {
		name      string
		got, want *int
	}{
		{"input", rec.InputTokens, input},
		{"cache read", rec.CacheReadTokens, cacheRead},
		{"cache write", rec.CacheWriteTokens, cacheWrite},
		{"output", rec.OutputTokens, output},
	} {
		switch {
		case c.want == nil && c.got != nil:
			t.Errorf("%s tokens = %d, want unknown", c.name, *c.got)
		case c.want != nil && c.got == nil:
			t.Errorf("%s tokens unknown, want %d", c.name, *c.want)
		case c.want != nil && *c.got != *c.want:
			t.Errorf("%s tokens = %d, want %d", c.name, *c.got, *c.want)
		}
	}
}

func TestModelCall_OneRunWritesOneRecord(t *testing.T) {
	p := &requestProvider{modeledProvider: newModeled(llm.CompletionResponse{
		Content: "ok", TokensUsed: 19, InputTokens: 12, OutputTokens: 7,
		Usage: llm.Usage{InputTokens: count(12), CacheReadTokens: count(300), CacheWriteTokens: count(40), OutputTokens: count(7)},
	}, nil)}
	rec := &callRecorder{}
	before := time.Now()

	// Multibyte text, so a count of characters is not a count of bytes.
	if _, err := recordedAgent(t, p, rec).Run(context.Background(), coreagent.Input{Task: "plän — 計画", Call: testCall}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	got := rec.only(t)
	if got.Call != testCall {
		t.Errorf("call = %+v, want %+v", got.Call, testCall)
	}
	if got.Provider != p.Name() || got.Model != testModel || got.Failed {
		t.Errorf("provider %q model %q failed %v", got.Provider, got.Model, got.Failed)
	}
	sent := p.requests[0]
	if got.SystemBytes != len(sent.SystemPrompt) || got.UserBytes != len(sent.Messages[0].Content) {
		t.Errorf("bytes = %d/%d, want %d/%d", got.SystemBytes, got.UserBytes, len(sent.SystemPrompt), len(sent.Messages[0].Content))
	}
	if got.At.Before(before) || got.At.After(time.Now()) {
		t.Errorf("time = %v, want the time of the call", got.At)
	}
	wantTokens(t, got, count(12), count(300), count(40), count(7))
}

// The estimate and the older split never stand in for a reported count.
func TestModelCall_UnreportedUsageIsUnknownNotZero(t *testing.T) {
	rec := &callRecorder{}
	p := newModeled(llm.CompletionResponse{Content: "ok", TokensUsed: 30}, nil)

	if _, err := recordedAgent(t, p, rec).Run(context.Background(), coreagent.Input{Task: "t", Call: testCall}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantTokens(t, rec.only(t), nil, nil, nil, nil)
}

func TestModelCall_ReportedZeroStaysZero(t *testing.T) {
	rec := &callRecorder{}
	p := newModeled(llm.CompletionResponse{Content: "ok", Usage: llm.Usage{
		InputTokens: count(0), CacheReadTokens: count(0), CacheWriteTokens: count(0), OutputTokens: count(0),
	}}, nil)

	if _, err := recordedAgent(t, p, rec).Run(context.Background(), coreagent.Input{Task: "t", Call: testCall}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantTokens(t, rec.only(t), count(0), count(0), count(0), count(0))
}

func TestModelCall_ACallWithNoKindIsRecordedAsUnknown(t *testing.T) {
	rec := &callRecorder{}
	p := newModeled(llm.CompletionResponse{Content: "ok"}, nil)

	if _, err := recordedAgent(t, p, rec).Run(context.Background(), coreagent.Input{Task: "t"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := rec.only(t).Kind; got != coreagent.CallUnknown {
		t.Errorf("kind = %q, want %q", got, coreagent.CallUnknown)
	}
}

func TestModelCall_AFailedCallIsRecorded(t *testing.T) {
	rec := &callRecorder{}
	boom := errors.New("provider exploded")
	p := newModeled(llm.CompletionResponse{}, boom)

	_, err := recordedAgent(t, p, rec).Run(context.Background(), coreagent.Input{Task: "t", Call: testCall})
	if !errors.Is(err, boom) {
		t.Fatalf("Run err = %v, want %v", err, boom)
	}
	got := rec.only(t)
	if !got.Failed || got.Call != testCall || got.UserBytes == 0 {
		t.Errorf("record = %+v, want a failed one with the call and the sizes", got)
	}
	wantTokens(t, got, nil, nil, nil, nil)
}

func TestModelCall_AFailedCallKeepsTheUsageItReported(t *testing.T) {
	rec := &callRecorder{}
	p := newModeled(llm.CompletionResponse{Usage: llm.Usage{InputTokens: count(12)}}, errors.New("refused"))

	if _, err := recordedAgent(t, p, rec).Run(context.Background(), coreagent.Input{Task: "t", Call: testCall}); err == nil {
		t.Fatal("Run: want an error")
	}
	wantTokens(t, rec.only(t), count(12), nil, nil, nil)
}

// A call cut by its context is recorded, under a context that can still write.
func TestModelCall_ACancelledCallIsStillRecorded(t *testing.T) {
	rec := &callRecorder{}
	p := &requestProvider{modeledProvider: newModeled(llm.CompletionResponse{Content: "ok"}, nil)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := recordedAgent(t, p, rec).Run(ctx, coreagent.Input{Task: "t", Call: testCall})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v, want context.Canceled", err)
	}
	if got := rec.only(t); !got.Failed {
		t.Errorf("record = %+v, want failed", got)
	}
	if rec.ctxErrs[0] != nil {
		t.Errorf("record written under a context that says %v", rec.ctxErrs[0])
	}
}

func TestModelCall_AFailingRecorderDoesNotFailTheCall(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	rec := &callRecorder{err: errors.New("disk full")}
	p := newModeled(llm.CompletionResponse{Content: "ok", TokensUsed: 5}, nil)

	out, err := recordedAgent(t, p, rec).Run(context.Background(), coreagent.Input{Task: "t", Call: testCall})
	if err != nil || out.Content != "ok" || out.TokensUsed != 5 {
		t.Errorf("out = %+v, err = %v; want the call's result unchanged", out, err)
	}
	rec.only(t)
	if got := logs.String(); !strings.Contains(got, "level=WARN") || !strings.Contains(got, "disk full") {
		t.Errorf("log = %q, want a WARN naming the store's error", got)
	}
}

// The call fields are for the record only: the prompts are byte-identical with
// and without them.
func TestModelCall_TheCallFieldsDoNotReachThePrompt(t *testing.T) {
	p := &requestProvider{modeledProvider: newModeled(llm.CompletionResponse{Content: "ok"}, nil)}
	rec := &callRecorder{}
	a := recordedAgent(t, p, rec)

	for _, call := range []coreagent.Call{{}, testCall} {
		in := coreagent.Input{Objective: map[string]any{"title": "x"}, Task: "t", Call: call}
		if _, err := a.Run(context.Background(), in); err != nil {
			t.Fatalf("Run: %v", err)
		}
	}
	without, with := p.requests[0], p.requests[1]
	if without.SystemPrompt != with.SystemPrompt || without.Messages[0].Content != with.Messages[0].Content {
		t.Errorf("prompt changed with the call fields:\n%q\n%q", without.Messages[0].Content, with.Messages[0].Content)
	}
	if len(rec.records) != 2 {
		t.Errorf("wrote %d records, want 2", len(rec.records))
	}
}
