package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/api/handler"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/go-chi/chi/v5"
)

// PUT /objectives/{id}/standing takes the branches the objective claims, as
// a total declaration like the rest of its body, and refuses a pattern that
// would claim nothing while reading like a claim.

// newBranchesWorld is the pause world with its objective's row stored, which
// Declare reads before it writes the declaration.
func newBranchesWorld(t *testing.T) *pauseAuditWorld {
	t.Helper()
	w := newPauseAuditWorld(t)
	if err := w.store.SaveObjective(context.Background(), objective.Objective{
		ID: pauseAuditObjective, Title: "branches", Domain: "software", Mode: objective.ModeStanding,
	}); err != nil {
		t.Fatalf("save objective: %v", err)
	}
	return w
}

func declareStanding(t *testing.T, w *pauseAuditWorld, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := &handler.ReconcileHandler{Reconcile: w.svc, Store: w.store}
	r := chi.NewRouter()
	r.Put("/api/v1/objectives/{id}/standing", h.Declare)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/objectives/"+string(pauseAuditObjective)+"/standing", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestDeclareStandingStoresTheClaimedBranches(t *testing.T) {
	w := newBranchesWorld(t)
	if rec := declareStanding(t, w, `{"cadence":{"every":"1h"},"branches":["karakuri/phase-47-*"]}`); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	obj, err := w.store.GetObjective(context.Background(), pauseAuditObjective)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"karakuri/phase-47-*"}; !slices.Equal(obj.Branches, want) {
		t.Errorf("Branches = %q, want %q", obj.Branches, want)
	}

	// Total: a later declaration without branches gives the claim up.
	if rec := declareStanding(t, w, `{"cadence":{"every":"1h"}}`); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
	}
	obj, err = w.store.GetObjective(context.Background(), pauseAuditObjective)
	if err != nil {
		t.Fatal(err)
	}
	if obj.Branches != nil {
		t.Errorf("Branches = %q after a declaration without branches, want none", obj.Branches)
	}
}

func TestDeclareStandingRefusesABranchPatternThatClaimsNothing(t *testing.T) {
	for _, body := range []string{
		`{"cadence":{"every":"1h"},"branches":[""]}`,
		`{"cadence":{"every":"1h"},"branches":["karakuri/[phase"]}`,
	} {
		w := newBranchesWorld(t)
		if rec := declareStanding(t, w, body); rec.Code != http.StatusBadRequest {
			t.Errorf("body %s: status = %d, want 400", body, rec.Code)
		}
		obj, err := w.store.GetObjective(context.Background(), pauseAuditObjective)
		if err != nil {
			t.Fatal(err)
		}
		if obj.Branches != nil {
			t.Errorf("body %s: Branches = %q stored although refused", body, obj.Branches)
		}
	}
}
