package agent

import (
	"context"
	"log/slog"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
)

// recordTimeout bounds the write of one record, which runs on the caller's
// path.
const recordTimeout = 5 * time.Second

// recordCall writes the record of one call. It is best effort: the call's
// result never depends on it. The write outlives the call's context, because a
// cancelled or timed-out call is one that must still be recorded.
func (a *karakuriAgent) recordCall(ctx context.Context, record coreagent.ModelCallRecord) {
	if a.recorder == nil {
		return
	}
	if record.Kind == "" {
		record.Kind = coreagent.CallUnknown
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	if err := a.recorder.RecordModelCall(ctx, record); err != nil {
		slog.Warn("model call not recorded",
			"kind", record.Kind, "objective", record.ObjectiveID, "loop", record.LoopID, "err", err)
	}
}

// ModelCallRecorder keeps one record per model call.
type ModelCallRecorder interface {
	RecordModelCall(ctx context.Context, record coreagent.ModelCallRecord) error
}

// WithModelCallRecorder sets where every model call of the agents built from
// here on is recorded. A nil recorder records nothing.
func (f *Factory) WithModelCallRecorder(r ModelCallRecorder) *Factory {
	f.recorder = r
	return f
}
