package audit

import (
	"bytes"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/platform/storage"
)

func TestExportRowCarriesTheAnsweredModel(t *testing.T) {
	store := &fakeExportStore{events: []storage.ToolEvent{{
		ID: "ev-rerouted", ObjectiveID: "obj-1", Kind: storage.ToolEventExecute,
		Model: "model-a", AnsweredModel: "model-b", CreatedAt: exportFrom.Add(time.Minute),
	}}}

	doc, raw := exportDoc(t, store, exportRetention, exportFrom, exportTo)

	row, ok := rowByID(doc.Decisions.Rows, "ev-rerouted")
	if !ok {
		t.Fatalf("row missing from the export: %s", raw)
	}
	if row.Model != "model-a" || row.AnsweredModel != "model-b" {
		t.Errorf("model/answered_model = %q/%q, want model-a/model-b", row.Model, row.AnsweredModel)
	}
	if !bytes.Contains(raw, []byte(`"answered_model":"model-b"`)) {
		t.Errorf("export does not carry answered_model: %s", raw)
	}
}
