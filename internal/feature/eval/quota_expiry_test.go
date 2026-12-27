package eval

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/objective"
	featurecheckpoint "github.com/bsenel/karakuri/internal/feature/checkpoint"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// A quota question nobody answered has no label: no person judged a plan
// (Phase 53 step 6).
func TestCalibrateSkipsAnExpiredQuotaQuestion(t *testing.T) {
	ctx := context.Background()
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "eval.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := storage.NewGORMStorage(db)
	if err := store.SaveObjective(ctx, objective.Objective{
		ID: "obj", Title: "Ship it", Domain: "software", TwinID: "twin",
	}); err != nil {
		t.Fatalf("seed objective: %v", err)
	}
	svc := featurecheckpoint.NewService(store, event.NewHub())
	options := []string{"approve", "reject", "modify"}

	plan, err := svc.Create(ctx, "obj", "twin", "authority_bounds", "a plan", options,
		featurecheckpoint.CreateOptions{Actions: []checkpoint.Action{{CapabilityID: "vcs.open_pr", Reason: "draft"}}})
	if err != nil {
		t.Fatalf("create plan checkpoint: %v", err)
	}
	if err := svc.Resolve(ctx, plan.ID, checkpoint.Decision{Choice: "approve", Approver: "owner"}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	due := time.Now().UTC().Add(-time.Minute)
	if _, err := svc.Create(ctx, "obj", "twin", checkpoint.ReasonQuotaTradeoff, "a question", options,
		featurecheckpoint.CreateOptions{ExpiresAt: &due}); err != nil {
		t.Fatalf("create quota checkpoint: %v", err)
	}
	if n, err := svc.ExpireDue(ctx, time.Now().UTC()); err != nil || n != 1 {
		t.Fatalf("ExpireDue = %d, %v; want 1", n, err)
	}

	judge := &fakeJudge{replies: map[string]string{"Ship it": "PASS"}}
	rep, err := NewService(store, func(context.Context, objective.Objective) (coreagent.Agent, error) {
		return judge, nil
	}, nil).Calibrate(ctx, storage.ResolvedCheckpointFilter{})
	if err != nil {
		t.Fatalf("calibrate: %v", err)
	}
	if rep.N != 1 || rep.Agreed != 1 || rep.Skipped != 1 {
		t.Errorf("N, agreed, skipped = %d, %d, %d; want 1, 1, 1", rep.N, rep.Agreed, rep.Skipped)
	}
}
