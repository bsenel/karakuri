package audit

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/platform/storage"
)

// EB-029: every exported row says whether it was refused for a moved head.
func TestExportRowCarriesTheMovedHead(t *testing.T) {
	store := &fakeExportStore{events: []storage.ToolEvent{
		{ID: "ev-moved", ObjectiveID: "obj-1", Kind: storage.ToolEventExecute,
			HeadMoved: true, CreatedAt: exportFrom.Add(time.Minute)},
		{ID: "ev-refused", ObjectiveID: "obj-1", Kind: storage.ToolEventExecute,
			CreatedAt: exportFrom.Add(2 * time.Minute)},
	}}

	_, raw := exportDoc(t, store, exportRetention, exportFrom, exportTo)

	var doc struct {
		Decisions struct {
			Rows []map[string]any `json:"rows"`
		} `json:"decisions"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, row := range doc.Decisions.Rows {
		id, _ := row["id"].(string)
		got[id] = row["head_moved"]
	}
	for id, want := range map[string]bool{"ev-moved": true, "ev-refused": false} {
		if got[id] != want {
			t.Errorf("%s: head_moved = %v, want %v: %s", id, got[id], want, raw)
		}
	}
}

// Phase 55 step 3: every exported row says whether its outcome is unknown.
func TestExportRowCarriesTheUnknownOutcome(t *testing.T) {
	store := &fakeExportStore{events: []storage.ToolEvent{
		{ID: "ev-cut", ObjectiveID: "obj-1", Kind: storage.ToolEventExecute,
			OutcomeUnknown: true, CreatedAt: exportFrom.Add(time.Minute)},
		{ID: "ev-refused", ObjectiveID: "obj-1", Kind: storage.ToolEventExecute,
			CreatedAt: exportFrom.Add(2 * time.Minute)},
	}}

	_, raw := exportDoc(t, store, exportRetention, exportFrom, exportTo)

	var doc struct {
		Decisions struct {
			Rows []map[string]any `json:"rows"`
		} `json:"decisions"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, row := range doc.Decisions.Rows {
		id, _ := row["id"].(string)
		got[id] = row["outcome_unknown"]
	}
	for id, want := range map[string]bool{"ev-cut": true, "ev-refused": false} {
		if got[id] != want {
			t.Errorf("%s: outcome_unknown = %v, want %v: %s", id, got[id], want, raw)
		}
	}
}
