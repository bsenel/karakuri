package storage_test

import (
	"context"
	"testing"

	"github.com/bsenel/karakuri/internal/platform/storage"
)

// Both read paths return the answered model beside the requested one.
func TestToolEventKeepsTheAnsweredModel(t *testing.T) {
	s, _ := newStoreWithDB(t)
	ctx := context.Background()
	for id, answered := range map[string]string{"named": "model-b", "unnamed": ""} {
		if err := s.SaveToolEvent(ctx, storage.ToolEvent{ID: id, ObjectiveID: "obj-1", Model: "model-a", AnsweredModel: answered}); err != nil {
			t.Fatalf("save %s: %v", id, err)
		}
	}

	check := func(path string, e storage.ToolEvent) {
		t.Helper()
		want := map[string]string{"named": "model-b", "unnamed": ""}[e.ID]
		if e.Model != "model-a" || e.AnsweredModel != want {
			t.Errorf("%s %s: model/answered_model = %q/%q, want model-a/%q", path, e.ID, e.Model, e.AnsweredModel, want)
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
