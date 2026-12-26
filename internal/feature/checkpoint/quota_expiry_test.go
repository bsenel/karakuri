package checkpoint

// A quota question nobody answered is closed by the sweep, and no person judged
// anything by it (Phase 53 step 6).

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/event"
	coretelemetry "github.com/bsenel/karakuri/internal/core/telemetry"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"github.com/bsenel/karakuri/internal/platform/telemetry"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// expireBesideApproval approves one plan, lets one checkpoint of the given
// reason lapse through ExpireDue, and returns the store both were written to.
func expireBesideApproval(t *testing.T, reason string) storage.StorageAdapter {
	t.Helper()
	ctx := context.Background()
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "expiry.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := storage.NewGORMStorage(db)
	svc := NewService(store, event.NewHub())
	options := []string{"approve", "reject", "modify"}

	plan, err := svc.Create(ctx, "obj", "twin", "authority_bounds", "a plan", options, CreateOptions{})
	if err != nil {
		t.Fatalf("create plan checkpoint: %v", err)
	}
	if err := svc.Resolve(ctx, plan.ID, corecheckpoint.Decision{Choice: "approve", Approver: "owner"}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	due := time.Now().UTC().Add(-time.Minute)
	if _, err := svc.Create(ctx, "obj", "twin", reason, "a question", options,
		CreateOptions{ExpiresAt: &due}); err != nil {
		t.Fatalf("create expiring checkpoint: %v", err)
	}
	if n, err := svc.ExpireDue(ctx, time.Now().UTC()); err != nil || n != 1 {
		t.Fatalf("ExpireDue = %d, %v; want 1", n, err)
	}
	return store
}

func approvalCounts(t *testing.T, store storage.StorageAdapter) (approvals, rejections int) {
	t.Helper()
	snap, err := telemetry.New(store, karakuriquota.Deps{}).Snapshot(context.Background(), coretelemetry.Query{})
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	return snap.Escalation.Approvals, snap.Escalation.Rejections
}

func TestAnExpiredQuotaQuestionIsNotARejectionInTheApprovalRate(t *testing.T) {
	store := expireBesideApproval(t, corecheckpoint.ReasonQuotaTradeoff)
	if a, r := approvalCounts(t, store); a != 1 || r != 0 {
		t.Errorf("approvals, rejections = %d, %d; want 1, 0: nobody rejected anything", a, r)
	}
}

func TestAnExpiredPlanCheckpointIsRecordedAsBefore(t *testing.T) {
	store := expireBesideApproval(t, "authority_bounds")
	if a, r := approvalCounts(t, store); a != 1 || r != 1 {
		t.Errorf("approvals, rejections = %d, %d; want 1, 1", a, r)
	}
	rows, err := store.ListToolEvents(context.Background(),
		storage.ToolEventFilter{Kind: storage.ToolEventRejection})
	if err != nil || len(rows) != 1 {
		t.Fatalf("rejection rows = %d, %v; want 1", len(rows), err)
	}
	if rows[0].EscalationReason != "" || rows[0].Approver != "system:timeout" {
		t.Errorf("reason, approver = %q, %q; want empty, system:timeout",
			rows[0].EscalationReason, rows[0].Approver)
	}
}
