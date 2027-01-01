package eval

import (
	"context"
	"testing"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/event"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

type modelCallLog struct{ records []coreagent.ModelCallRecord }

func (l *modelCallLog) RecordModelCall(_ context.Context, r coreagent.ModelCallRecord) error {
	l.records = append(l.records, r)
	return nil
}

// passProvider answers PASS. The embedded interface is nil: only
// the methods below are ever called.
type passProvider struct{ llm.ProviderAdapter }

func (passProvider) Name() string { return "claude" }

func (passProvider) Available(context.Context) bool { return true }

func (passProvider) Complete(context.Context, llm.CompletionRequest) (llm.CompletionResponse, error) {
	return llm.CompletionResponse{Content: "PASS"}, nil
}

// A judge call of a calibration is not a loop's: it names its objective and no
// loop.
func TestModelCall_CalibrateRecordsEval(t *testing.T) {
	log := &modelCallLog{}
	providers := llm.NewRegistry(nil)
	providers.Register(passProvider{})
	factory := platformagent.NewFactory(providers, event.NewHub(), observability.NewOTel(nil), nil).
		WithModelCallRecorder(log)

	svc := NewService(twoObjectiveStore(), LoopJudge(factory, nil), nil)
	if _, err := svc.Calibrate(context.Background(), storage.ResolvedCheckpointFilter{}); err != nil {
		t.Fatalf("Calibrate: %v", err)
	}

	if len(log.records) != 2 {
		t.Fatalf("wrote %d model call records, want one per checkpoint: %+v", len(log.records), log.records)
	}
	seen := map[string]bool{}
	for _, r := range log.records {
		if r.Kind != coreagent.CallEval || r.LoopID != "" || r.Iteration != 0 {
			t.Errorf("record = %+v, want kind eval with no loop", r.Call)
		}
		seen[r.ObjectiveID] = true
	}
	if !seen["obj-impl"] || !seen["obj-maint"] {
		t.Errorf("objectives recorded = %v, want both judged ones", seen)
	}
}
