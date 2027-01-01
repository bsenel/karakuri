package db

import (
	"fmt"
	"time"

	"github.com/bsenel/karakuri/internal/platform/db/schema"
	"gorm.io/gorm"
)

func RunMigrations(db *gorm.DB, _ string) error {
	if err := db.AutoMigrate(
		&schema.TwinModel{},
		&schema.ObjectiveModel{},
		&schema.LoopIterationModel{},
		&schema.MemoryEpisodicModel{},
		&schema.MemoryProceduralModel{},
		&schema.MemorySemanticModel{},
		&schema.CheckpointModel{},
		&schema.BlobModel{},
		&schema.WorkspaceModel{},
		&schema.ToolEventModel{},
		&schema.LoopStateModel{},
		&schema.ContainerModel{},
		&schema.ResourceScopeModel{},
		&schema.ReconcileStateModel{},
		&schema.ReconcileOutcomeModel{},
		&schema.ReportScheduleModel{},
		&schema.ModelCallModel{},
	); err != nil {
		return err
	}
	return rewriteToolEventTimesToUTC(db)
}

// rewriteToolEventTimesToUTC brings audit rows stored with another zone's offset
// to UTC (EB-003). SQLite holds a datetime as text and compares it as text, so
// those rows were selected, ordered and pruned by their digits. PostgreSQL
// stores an instant and needs nothing.
//
// The conversion is done in Go because SQLite's date functions lose precision
// below a millisecond. A row already in UTC is not touched, so a second run
// changes nothing.
func rewriteToolEventTimesToUTC(db *gorm.DB) error {
	if db.Name() != "sqlite" {
		return nil
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		var rows []struct {
			ID        string
			CreatedAt time.Time
		}
		err := tx.Model(&schema.ToolEventModel{}).Select("id", "created_at").
			Where("created_at GLOB ? AND created_at NOT GLOB ?", "*[+-][0-9][0-9]:[0-9][0-9]", "*[+-]00:00").
			Scan(&rows).Error
		if err != nil {
			return err
		}
		for _, r := range rows {
			err := tx.Model(&schema.ToolEventModel{}).Where("id = ?", r.ID).
				UpdateColumn("created_at", r.CreatedAt.UTC()).Error
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("rewrite tool_events.created_at to UTC: %w", err)
	}
	return nil
}
