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

// modelCallColumns adds one group of records up. SUM skips NULL and is NULL
// over nothing but NULLs, so an unreported token count is never added as zero;
// COUNT of a column counts the calls that reported it.
const modelCallColumns = `kind,
	COUNT(*) AS calls,
	SUM(CASE WHEN failed THEN 1 ELSE 0 END) AS failed,
	SUM(system_bytes) AS system_bytes,
	SUM(user_bytes) AS user_bytes,
	SUM(input_tokens) AS input_sum,
	COUNT(*) - COUNT(input_tokens) AS input_unknown,
	SUM(cache_read_tokens) AS cache_read_sum,
	COUNT(*) - COUNT(cache_read_tokens) AS cache_read_unknown,
	SUM(cache_write_tokens) AS cache_write_sum,
	COUNT(*) - COUNT(cache_write_tokens) AS cache_write_unknown,
	SUM(output_tokens) AS output_sum,
	COUNT(*) - COUNT(output_tokens) AS output_unknown`

type modelCallSumRow struct {
	Kind              string
	Calls             int64
	Failed            int64
	SystemBytes       int64
	UserBytes         int64
	InputSum          *int64
	InputUnknown      int64
	CacheReadSum      *int64
	CacheReadUnknown  int64
	CacheWriteSum     *int64
	CacheWriteUnknown int64
	OutputSum         *int64
	OutputUnknown     int64
}

// SumModelCalls adds the records up by kind, in the database.
func (s *GORMStorage) SumModelCalls(ctx context.Context, f coreagent.ModelCallFilter) ([]coreagent.ModelCallSum, error) {
	if f.ObjectiveIDs != nil && len(f.ObjectiveIDs) == 0 {
		// A scope that covers no objectives sees no calls.
		return nil, nil
	}
	q := s.db.WithContext(ctx).Model(&schema.ModelCallModel{}).Select(modelCallColumns)
	if !f.Since.IsZero() {
		q = q.Where("created_at >= ?", f.Since.UTC())
	}
	if !f.Until.IsZero() {
		q = q.Where("created_at < ?", f.Until.UTC())
	}
	if f.ObjectiveID != "" {
		q = q.Where("objective_id = ?", f.ObjectiveID)
	}
	if f.ObjectiveIDs != nil {
		q = q.Where("objective_id IN ?", f.ObjectiveIDs)
	}
	var rows []modelCallSumRow
	if err := q.Group("kind").Order("kind").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]coreagent.ModelCallSum, len(rows))
	for i, r := range rows {
		out[i] = coreagent.ModelCallSum{Kind: r.Kind, ModelCallTotals: coreagent.ModelCallTotals{
			Calls: r.Calls, Failed: r.Failed, SystemBytes: r.SystemBytes, UserBytes: r.UserBytes,
			InputTokens:      coreagent.ModelCallTokenSum{Sum: r.InputSum, UnknownCalls: r.InputUnknown},
			CacheReadTokens:  coreagent.ModelCallTokenSum{Sum: r.CacheReadSum, UnknownCalls: r.CacheReadUnknown},
			CacheWriteTokens: coreagent.ModelCallTokenSum{Sum: r.CacheWriteSum, UnknownCalls: r.CacheWriteUnknown},
			OutputTokens:     coreagent.ModelCallTokenSum{Sum: r.OutputSum, UnknownCalls: r.OutputUnknown},
		}}
	}
	return out, nil
}

// SumIdleModelCalls adds up, under the filter of SumModelCalls, the calls of
// loops whose pass ended with no action and nothing filed (Phase 54, Decision).
// Not implemented yet: the tests that pin it are red.
func (s *GORMStorage) SumIdleModelCalls(context.Context, coreagent.ModelCallFilter) (coreagent.ModelCallTotals, error) {
	return coreagent.ModelCallTotals{}, errors.New("the idle model call sum is not implemented")
}
