// Package migrate copies all Karakuri persistence between two database backends
// (e.g. SQLite → PostgreSQL). Migration runs at the GORM model layer so every
// column is preserved exactly; the higher-level StorageAdapter DTOs would lose
// fields that aren't part of the public interface.
package migrate

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/db/schema"
)

// Plan describes a migration job (source and destination DSNs).
type Plan struct {
	FromDriver string
	FromDSN    string
	ToDriver   string
	ToDSN      string
	BatchSize  int // defaults to 200
}

// Report summarizes a completed migration.
type Report struct {
	Tables map[string]int `json:"tables"`
}

// Run executes the migration. The destination database receives a fresh
// schema (AutoMigrate) before any rows are copied.
func Run(ctx context.Context, p Plan) (Report, error) {
	if p.BatchSize <= 0 {
		p.BatchSize = 200
	}

	src, err := db.Open(p.FromDriver, p.FromDSN)
	if err != nil {
		return Report{}, fmt.Errorf("open source (%s): %w", p.FromDriver, err)
	}
	dst, err := db.Open(p.ToDriver, p.ToDSN)
	if err != nil {
		return Report{}, fmt.Errorf("open target (%s): %w", p.ToDriver, err)
	}
	if err := db.RunMigrations(dst, p.ToDSN); err != nil {
		return Report{}, fmt.Errorf("create target schema: %w", err)
	}

	report := Report{Tables: map[string]int{}}

	if err := copyTable[schema.TwinModel](ctx, src, dst, p.BatchSize, "twins", report.Tables); err != nil {
		return report, err
	}
	if err := copyTable[schema.ObjectiveModel](ctx, src, dst, p.BatchSize, "objectives", report.Tables); err != nil {
		return report, err
	}
	if err := copyTable[schema.LoopIterationModel](ctx, src, dst, p.BatchSize, "loop_iterations", report.Tables); err != nil {
		return report, err
	}
	if err := copyTable[schema.MemoryEpisodicModel](ctx, src, dst, p.BatchSize, "memory_episodic", report.Tables); err != nil {
		return report, err
	}
	if err := copyTable[schema.MemoryProceduralModel](ctx, src, dst, p.BatchSize, "memory_procedural", report.Tables); err != nil {
		return report, err
	}
	if err := copyTable[schema.MemorySemanticModel](ctx, src, dst, p.BatchSize, "memory_semantic", report.Tables); err != nil {
		return report, err
	}
	if err := copyTable[schema.CheckpointModel](ctx, src, dst, p.BatchSize, "checkpoints", report.Tables); err != nil {
		return report, err
	}
	if err := copyTable[schema.BlobModel](ctx, src, dst, p.BatchSize, "blobs", report.Tables); err != nil {
		return report, err
	}
	if err := copyTable[schema.WorkspaceModel](ctx, src, dst, p.BatchSize, schema.WorkspaceModel{}.TableName(), report.Tables); err != nil {
		return report, err
	}
	if err := copyTable[schema.ToolEventModel](ctx, src, dst, p.BatchSize, "tool_events", report.Tables); err != nil {
		return report, err
	}
	// A source that no server opened since model calls were recorded has no
	// such table, and so nothing to copy.
	if src.Migrator().HasTable(&schema.ModelCallModel{}) {
		if err := copyTable[schema.ModelCallModel](ctx, src, dst, p.BatchSize, "model_calls", report.Tables); err != nil {
			return report, err
		}
		if err := advanceModelCallIDs(ctx, dst); err != nil {
			return report, err
		}
	}

	return report, nil
}

// advanceModelCallIDs moves PostgreSQL's id sequence past the copied rows. Their
// ids are copied as they are, which the sequence does not see, so the next
// records would be refused as duplicates. SQLite needs nothing.
func advanceModelCallIDs(ctx context.Context, dst *gorm.DB) error {
	if dst.Name() != "postgres" {
		return nil
	}
	err := dst.WithContext(ctx).Exec(`SELECT setval(pg_get_serial_sequence('model_calls', 'id'),
		COALESCE(MAX(id), 1), MAX(id) IS NOT NULL) FROM model_calls`).Error
	if err != nil {
		return fmt.Errorf("model_calls: advance ids: %w", err)
	}
	return nil
}

// copyTable streams every row of a GORM model from src to dst in batches.
// Generic over the model type so each table's specific column set is preserved
// without manual conversion code per table.
func copyTable[T any](ctx context.Context, src, dst *gorm.DB, batch int, label string, counts map[string]int) error {
	var rows []T
	if err := src.WithContext(ctx).FindInBatches(&rows, batch, func(_ *gorm.DB, _ int) error {
		if len(rows) == 0 {
			return nil
		}
		// CreateInBatches uses INSERT; dst was AutoMigrate'd just before so the
		// table is empty. If callers ever support incremental migration we'd
		// need to switch to UPSERT (clause.OnConflict).
		if err := dst.WithContext(ctx).CreateInBatches(rows, batch).Error; err != nil {
			return fmt.Errorf("%s: insert batch: %w", label, err)
		}
		counts[label] += len(rows)
		return nil
	}).Error; err != nil {
		return fmt.Errorf("%s: scan source: %w", label, err)
	}
	return nil
}
