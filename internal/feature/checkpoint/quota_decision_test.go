package checkpoint

// Phase 53 step 6: a decision on the quota checkpoint is validated when it is
// recorded, because nothing reads it until a later tick.

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// quotaDecisionFixture is a real store holding the standing objectives ux and
// discovery, and one pending checkpoint of the given reason.
func quotaDecisionFixture(t *testing.T, reason string) (*Service, storage.StorageAdapter, string) {
	t.Helper()
	ctx := context.Background()
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "checkpoint.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := storage.NewGORMStorage(db)
	for _, id := range []objective.ObjectiveID{"ux", "discovery"} {
		if err := store.SaveObjective(ctx, objective.Objective{
			ID: id, TwinID: "twin", Domain: "test", Mode: objective.ModeStanding,
		}); err != nil {
			t.Fatalf("save objective: %v", err)
		}
		if err := store.SaveReconcileState(ctx, reconcile.State{ObjectiveID: id, TwinID: "twin"}); err != nil {
			t.Fatalf("save state: %v", err)
		}
	}
	svc := NewService(store, event.NewHub())
	reset := time.Now().Add(48 * time.Hour)
	cp, err := svc.Create(ctx, "ux", "twin", reason, "s",
		[]string{corecheckpoint.ChoiceApprove, corecheckpoint.ChoiceModify, corecheckpoint.ChoiceReject},
		CreateOptions{ExpiresAt: &reset})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return svc, store, cp.ID
}

func auditRows(t *testing.T, store storage.StorageAdapter) []storage.ToolEvent {
	t.Helper()
	rows, err := store.ListToolEvents(context.Background(), storage.ToolEventFilter{ObjectiveID: "ux"})
	if err != nil {
		t.Fatalf("list audit: %v", err)
	}
	return rows
}

func wantRefused(t *testing.T, reason string, d corecheckpoint.Decision) {
	t.Helper()
	svc, store, id := quotaDecisionFixture(t, reason)
	d.Approver = "user:ada"

	err := svc.Resolve(context.Background(), id, d)

	if !errors.Is(err, coreerrors.ErrInvalidInput) {
		t.Errorf("Resolve = %v, want an ErrInvalidInput refusal", err)
	}
	cp, err := store.GetCheckpoint(context.Background(), id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if cp.Status != corecheckpoint.StatusPending {
		t.Errorf("status = %q, want still pending", cp.Status)
	}
	if rows := auditRows(t, store); len(rows) != 0 {
		t.Errorf("%d audit rows, want none for a refused decision", len(rows))
	}
}

func priority(n int) *int { return &n }

func TestAQuotaModifyIsValidated(t *testing.T) {
	confidence := 0.8
	valid := func() *corecheckpoint.Modifications {
		return &corecheckpoint.Modifications{QuotaReservePriority: priority(20)}
	}
	with := func(change func(*corecheckpoint.Modifications)) *corecheckpoint.Modifications {
		m := valid()
		change(m)
		return m
	}
	for _, tc := range []struct {
		name string
		mods *corecheckpoint.Modifications
	}{
		{"no modifications", nil},
		{"neither quota field", &corecheckpoint.Modifications{}},
		{"an empty order alone", &corecheckpoint.Modifications{QuotaOrder: []string{}}},
		{"priority zero", &corecheckpoint.Modifications{QuotaReservePriority: priority(0)}},
		{"negative priority", &corecheckpoint.Modifications{QuotaReservePriority: priority(-1)}},
		{"blank ID", &corecheckpoint.Modifications{QuotaOrder: []string{"ux", " "}}},
		{"repeated ID", &corecheckpoint.Modifications{QuotaOrder: []string{"ux", "discovery", "ux"}}},
		{"unknown ID", &corecheckpoint.Modifications{QuotaOrder: []string{"ux", "nobody"}}},
		{"removed actions", with(func(m *corecheckpoint.Modifications) { m.RemovedActions = []string{"git.push"} })},
		{"added constraints", with(func(m *corecheckpoint.Modifications) { m.AddedConstraints = []string{"no"} })},
		{"revised confidence", with(func(m *corecheckpoint.Modifications) { m.RevisedConfidence = &confidence })},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantRefused(t, corecheckpoint.ReasonQuotaTradeoff,
				corecheckpoint.Decision{Choice: corecheckpoint.ChoiceModify, Modifications: tc.mods})
		})
	}
}

func TestQuotaFieldsNeedAQuotaModify(t *testing.T) {
	fields := map[string]corecheckpoint.Modifications{
		"priority": {QuotaReservePriority: priority(20)},
		"order":    {QuotaOrder: []string{"ux"}},
	}
	for name, mods := range fields {
		for _, tc := range []struct{ reason, choice string }{
			{corecheckpoint.ReasonQuotaTradeoff, corecheckpoint.ChoiceApprove},
			{corecheckpoint.ReasonQuotaTradeoff, corecheckpoint.ChoiceReject},
			{"low_confidence", corecheckpoint.ChoiceModify},
			{"low_confidence", corecheckpoint.ChoiceApprove},
		} {
			t.Run(name+" with "+tc.choice+" on "+tc.reason, func(t *testing.T) {
				wantRefused(t, tc.reason, corecheckpoint.Decision{Choice: tc.choice, Modifications: &mods})
			})
		}
	}
}

func TestAValidQuotaModifyIsRecorded(t *testing.T) {
	svc, store, id := quotaDecisionFixture(t, corecheckpoint.ReasonQuotaTradeoff)

	err := svc.Resolve(context.Background(), id, corecheckpoint.Decision{
		Choice: corecheckpoint.ChoiceModify, Approver: "user:ada",
		Modifications: &corecheckpoint.Modifications{
			QuotaReservePriority: priority(1), QuotaOrder: []string{"discovery", "ux"},
		},
	})

	if err != nil {
		t.Fatalf("Resolve = %v, want accepted", err)
	}
	rows := auditRows(t, store)
	if len(rows) != 1 || rows[0].Kind != storage.ToolEventModification {
		t.Fatalf("audit rows = %+v, want one modification", rows)
	}
	var payload struct {
		Modifications corecheckpoint.Modifications `json:"modifications"`
	}
	if err := json.Unmarshal([]byte(rows[0].PayloadJSON), &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}
	m := payload.Modifications
	if m.QuotaReservePriority == nil || *m.QuotaReservePriority != 1 ||
		len(m.QuotaOrder) != 2 || m.QuotaOrder[0] != "discovery" || m.QuotaOrder[1] != "ux" {
		t.Errorf("audited modifications = %+v, want priority 1 and order discovery, ux", m)
	}
}
