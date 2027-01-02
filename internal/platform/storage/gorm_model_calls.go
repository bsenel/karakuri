package storage

import (
	"context"

	"gorm.io/gorm"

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

// modelCallColumns adds a set of records up. SUM skips NULL and is NULL over
// nothing but NULLs, so an unreported token count is never added as zero; COUNT
// of a column counts the calls that reported it. The COALESCEs are for a sum
// without GROUP BY, which answers one row even when no record matches.
const modelCallColumns = `COUNT(*) AS calls,
	COALESCE(SUM(CASE WHEN failed THEN 1 ELSE 0 END), 0) AS failed,
	COALESCE(SUM(system_bytes), 0) AS system_bytes,
	COALESCE(SUM(user_bytes), 0) AS user_bytes,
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

func (r modelCallSumRow) totals() coreagent.ModelCallTotals {
	return coreagent.ModelCallTotals{
		Calls: r.Calls, Failed: r.Failed, SystemBytes: r.SystemBytes, UserBytes: r.UserBytes,
		InputTokens:      coreagent.ModelCallTokenSum{Sum: r.InputSum, UnknownCalls: r.InputUnknown},
		CacheReadTokens:  coreagent.ModelCallTokenSum{Sum: r.CacheReadSum, UnknownCalls: r.CacheReadUnknown},
		CacheWriteTokens: coreagent.ModelCallTokenSum{Sum: r.CacheWriteSum, UnknownCalls: r.CacheWriteUnknown},
		OutputTokens:     coreagent.ModelCallTokenSum{Sum: r.OutputSum, UnknownCalls: r.OutputUnknown},
	}
}

// matchesNoModelCalls is a scope that covers no objectives: it sees no calls.
func matchesNoModelCalls(f coreagent.ModelCallFilter) bool {
	return f.ObjectiveIDs != nil && len(f.ObjectiveIDs) == 0
}

// modelCalls is the records the filter keeps.
func (s *GORMStorage) modelCalls(ctx context.Context, f coreagent.ModelCallFilter) *gorm.DB {
	q := s.db.WithContext(ctx).Model(&schema.ModelCallModel{})
	if !f.Since.IsZero() {
		q = q.Where("created_at >= ?", f.Since.UTC())
	}
	if !f.Until.IsZero() {
		q = q.Where("created_at < ?", f.Until.UTC())
	}
	if f.ObjectiveID != "" {
		q = q.Where("objective_id = ?", f.ObjectiveID)
	}
	if f.LoopID != "" {
		q = q.Where("loop_id = ?", f.LoopID)
	}
	if f.ObjectiveIDs != nil {
		q = q.Where("objective_id IN ?", f.ObjectiveIDs)
	}
	return q
}

// SumModelCalls adds the records up by kind, in the database.
func (s *GORMStorage) SumModelCalls(ctx context.Context, f coreagent.ModelCallFilter) ([]coreagent.ModelCallSum, error) {
	if matchesNoModelCalls(f) {
		return nil, nil
	}
	var rows []modelCallSumRow
	q := s.modelCalls(ctx, f).Select("kind, " + modelCallColumns)
	if err := q.Group("kind").Order("kind").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]coreagent.ModelCallSum, len(rows))
	for i, r := range rows {
		out[i] = coreagent.ModelCallSum{Kind: r.Kind, ModelCallTotals: r.totals()}
	}
	return out, nil
}

// The loops with a plan that reached its first action. The loop id and the
// actions are only in the plan row's payload, and SQLite and PostgreSQL read
// JSON differently. Neither answers NULL, which would empty a NOT IN.
//
// PostgreSQL can refuse to read a document that escapes a NUL, which a plan's
// text may hold, so that escape is replaced first. The replacement is as long,
// so the document stays valid where the six characters follow a backslash.
const (
	actedLoopsSQLite = `SELECT COALESCE(json_extract(payload_json, '$.loop_id'), '') FROM tool_events
		WHERE kind = ? AND json_array_length(payload_json, '$.actions') > 0`
	actedLoopsPostgres = `SELECT COALESCE(replace(payload_json, '\u0000', '\ufffd')::json ->> 'loop_id', '') FROM tool_events
		WHERE kind = ? AND CASE WHEN json_typeof(replace(payload_json, '\u0000', '\ufffd')::json -> 'actions') = 'array'
			THEN json_array_length(replace(payload_json, '\u0000', '\ufffd')::json -> 'actions') ELSE 0 END > 0`
)

// SumIdleModelCalls adds up, under the filter of SumModelCalls, the calls of
// loops whose pass ended with no action and nothing filed (Phase 54, Decision):
// the loop has a pass row, none of its pass rows escalated or raised a
// checkpoint, and no plan of it reached an action. A blocker hand-over is not
// read: no stored data ties one to a pass. The filter bounds the calls, not the
// evidence about their pass. A plan row the audit retention pruned is not seen,
// so its pass counts as idle.
func (s *GORMStorage) SumIdleModelCalls(ctx context.Context, f coreagent.ModelCallFilter) (coreagent.ModelCallTotals, error) {
	if matchesNoModelCalls(f) {
		return coreagent.ModelCallTotals{}, nil
	}
	actedLoops := actedLoopsSQLite
	if s.db.Name() == "postgres" {
		actedLoops = actedLoopsPostgres
	}
	// The objectives whose plan rows are read. The caller's list is left out:
	// bound a second time it would halve how long it may be, and reading more
	// plan rows changes no result.
	planned := f
	planned.ObjectiveIDs = nil
	var row modelCallSumRow
	err := s.modelCalls(ctx, f).Select(modelCallColumns).
		// A pass that started no loop has a row with an empty loop id.
		Where("loop_id <> ''").
		// IN, not a join, so a loop with several pass rows is counted once.
		Where("loop_id IN (SELECT loop_id FROM reconcile_outcomes)").
		Where("loop_id NOT IN (SELECT loop_id FROM reconcile_outcomes WHERE escalated OR checkpoint_id <> '')").
		// A loop writes its plan rows under the objective of its calls, so only
		// the plan rows of the kept calls' objectives are read. Not bounded by
		// the window: a plan row may be older or newer than its pass's calls.
		Where("loop_id NOT IN ("+actedLoops+" AND objective_id IN (?))",
			ToolEventPlan, s.modelCalls(ctx, planned).Select("objective_id")).
		Scan(&row).Error
	if err != nil {
		return coreagent.ModelCallTotals{}, err
	}
	return row.totals(), nil
}
