package audit

import (
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// A quota question the sweep closed was decided by nobody, so it is neither an
// intervention nor a resolved checkpoint (Phase 53 step 6).
func TestExportDoesNotCountAnExpiredQuotaQuestionAsADecision(t *testing.T) {
	at := exportFrom.Add(time.Hour)
	question := resolved("cp-quota", at, at)
	question.Reason = checkpoint.ReasonQuotaTradeoff
	question.Decision.Choice, question.Decision.Approver = "reject", checkpoint.ApproverTimeout
	store := &fakeExportStore{checkpoints: []checkpoint.Checkpoint{question}}
	store.events = append(store.events, storage.ToolEvent{
		ID: "ev-quota", ObjectiveID: "obj-1", Kind: storage.ToolEventRejection, CreatedAt: at,
		EscalationReason: checkpoint.ReasonQuotaUnanswered, Approver: checkpoint.ApproverTimeout,
	})
	doc, _ := exportDoc(t, store, exportRetention, exportFrom, exportTo)
	o := doc.Oversight
	if o.PersonConsulted || len(o.Interventions) != 0 || o.CheckpointsResolved != 0 {
		t.Errorf("person consulted, interventions, resolved = %v, %d, %d; want false, 0, 0",
			o.PersonConsulted, len(o.Interventions), o.CheckpointsResolved)
	}
	if o.CheckpointsRaised != 1 || len(doc.PendingCheckpoints) != 0 {
		t.Errorf("raised, pending = %d, %d; want 1, 0", o.CheckpointsRaised, len(doc.PendingCheckpoints))
	}
}
