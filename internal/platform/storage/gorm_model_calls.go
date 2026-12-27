package storage

import (
	"context"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
)

// RecordModelCall keeps one model call (Phase 54 step 1a). Not written yet:
// the tests come first.
func (s *GORMStorage) RecordModelCall(context.Context, coreagent.ModelCallRecord) error {
	return nil
}
