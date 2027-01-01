package report

import (
	"context"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/digest"
	"github.com/bsenel/karakuri/internal/core/event"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

type modelCallLog struct{ records []coreagent.ModelCallRecord }

func (l *modelCallLog) RecordModelCall(_ context.Context, r coreagent.ModelCallRecord) error {
	l.records = append(l.records, r)
	return nil
}

// proseProvider writes the brief. The embedded interface is nil: only
// the methods below are ever called.
type proseProvider struct{ llm.ProviderAdapter }

func (proseProvider) Name() string { return "claude" }

func (proseProvider) Available(context.Context) bool { return true }

func (proseProvider) Complete(context.Context, llm.CompletionRequest) (llm.CompletionResponse, error) {
	return llm.CompletionResponse{Content: "All quiet."}, nil
}

func TestModelCall_RenderRecordsReport(t *testing.T) {
	log := &modelCallLog{}
	providers := llm.NewRegistry(nil)
	providers.Register(proseProvider{})
	factory := platformagent.NewFactory(providers, event.NewHub(), observability.NewOTel(nil), nil).
		WithModelCallRecorder(log)
	svc := NewService(nil, nil, factory, karakuriquota.Deps{}, Config{})

	svc.render(context.Background(), digest.Digest{TwinID: "twin-1"})

	if len(log.records) != 1 || log.records[0].Kind != coreagent.CallReport {
		t.Fatalf("records = %+v, want one of kind %q", log.records, coreagent.CallReport)
	}
}
