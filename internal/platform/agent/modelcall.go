package agent

import (
	"context"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
)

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
