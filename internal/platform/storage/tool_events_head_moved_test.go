package storage_test

import (
	"context"
	"testing"
	"time"

	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/db/schema"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// EB-029: both read paths that return rows return the moved head.
func TestToolEventKeepsAMovedHead(t *testing.T) {
	s, _ := newStoreWithDB(t)
	ctx := context.Background()
	want := map[string]bool{"moved": true, "still": false}
	for id, moved := range want {
		if err := s.SaveToolEvent(ctx, storage.ToolEvent{ID: id, ObjectiveID: "obj-1", HeadMoved: moved}); err != nil {
			t.Fatalf("save %s: %v", id, err)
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
		if e.HeadMoved != want[e.ID] {
			t.Errorf("ListToolEvents %s: HeadMoved = %v, want %v", e.ID, e.HeadMoved, want[e.ID])
		}
		got, err := s.GetToolEvent(ctx, e.ID)
		if err != nil {
			t.Fatalf("get %s: %v", e.ID, err)
		}
		if got.HeadMoved != want[e.ID] {
			t.Errorf("GetToolEvent %s: HeadMoved = %v, want %v", e.ID, got.HeadMoved, want[e.ID])
		}
	}
}

// A row written before the column existed gets it from the migration, and
// reads false.
func TestAToolEventWrittenBeforeTheHeadMovedColumnReadsFalse(t *testing.T) {
	s, db := newStoreWithDB(t)
	ctx := context.Background()
	const column = "head_moved"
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
	if got.HeadMoved {
		t.Error("HeadMoved = true for a row written before the column")
	}
}
