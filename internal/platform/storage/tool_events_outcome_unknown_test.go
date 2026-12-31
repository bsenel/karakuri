package storage_test

import (
	"context"
	"testing"
	"time"

	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/db/schema"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// Phase 55 step 3: both read paths that return rows return the unknown outcome.
func TestToolEventKeepsAnUnknownOutcome(t *testing.T) {
	s, _ := newStoreWithDB(t)
	ctx := context.Background()
	want := map[string]bool{"unknown": true, "known": false}
	for id, unknown := range want {
		if err := s.SaveToolEvent(ctx, storage.ToolEvent{ID: id, ObjectiveID: "obj-1", OutcomeUnknown: unknown}); err != nil {
			t.Fatalf("save %s: %v", id, err)
		}
	}

	check := func(path string, e storage.ToolEvent) {
		t.Helper()
		if e.OutcomeUnknown != want[e.ID] {
			t.Errorf("%s %s: OutcomeUnknown = %v, want %v", path, e.ID, e.OutcomeUnknown, want[e.ID])
		}
	}

	events, err := s.ListToolEvents(ctx, storage.ToolEventFilter{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("listed %d rows, want 2", len(events))
	}
	for _, e := range events {
		check("ListToolEvents", e)
		got, err := s.GetToolEvent(ctx, e.ID)
		if err != nil {
			t.Fatalf("get %s: %v", e.ID, err)
		}
		check("GetToolEvent", got)
	}
}

// A row written before the column existed gets it from the migration, and
// reads false.
func TestAToolEventWrittenBeforeTheOutcomeColumnReadsKnown(t *testing.T) {
	s, db := newStoreWithDB(t)
	ctx := context.Background()
	const column = "outcome_unknown"
	if db.Migrator().HasColumn(&schema.ToolEventModel{}, column) {
		if err := db.Exec("ALTER TABLE tool_events DROP COLUMN " + column).Error; err != nil {
			t.Fatalf("drop the column: %v", err)
		}
	}
	if err := db.Exec("INSERT INTO tool_events (id, objective_id, kind, created_at) VALUES (?, ?, ?, ?)",
		"old", "obj-1", storage.ToolEventExecute, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)).Error; err != nil {
		t.Fatalf("insert the old row: %v", err)
	}

	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if !db.Migrator().HasColumn(&schema.ToolEventModel{}, column) {
		t.Fatalf("the migration adds no %s column to tool_events", column)
	}
	got, err := s.GetToolEvent(ctx, "old")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.OutcomeUnknown {
		t.Error("OutcomeUnknown = true for a row written before the column")
	}
}
