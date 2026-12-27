package storage

import (
	"context"
	"errors"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/platform/db/schema"
)

// RecordModelCall keeps one model call (Phase 54 step 1a).
func (s *GORMStorage) RecordModelCall(ctx context.Context, r coreagent.ModelCallRecord) error {
	// UTC for the reason SaveToolEvent gives: SQLite compares datetimes as text.
	return s.db.WithContext(ctx).Create(&schema.ModelCallModel{
		ObjectiveID: r.ObjectiveID, LoopID: r.LoopID, Iteration: r.Iteration, Kind: r.Kind,
		Provider: r.Provider, Model: r.Model,
		SystemBytes: r.SystemBytes, UserBytes: r.UserBytes,
		InputTokens: r.InputTokens, CacheReadTokens: r.CacheReadTokens,
		CacheWriteTokens: r.CacheWriteTokens, OutputTokens: r.OutputTokens,
		Failed: r.Failed, CreatedAt: r.At.UTC(),
	}).Error
}

// SumModelCalls adds the records up by kind. Not written yet.
func (s *GORMStorage) SumModelCalls(context.Context, coreagent.ModelCallFilter) ([]coreagent.ModelCallSum, error) {
	return nil, errors.New("sum model calls: not implemented")
}
