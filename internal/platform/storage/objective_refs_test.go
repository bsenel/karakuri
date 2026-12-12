package storage_test

import (
	"context"
	"slices"
	"testing"

	coreobjective "github.com/bsenel/karakuri/internal/core/objective"
)

func TestObjectiveBranchesRoundTrip(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()
	want := []string{"karakuri/phase-47-*", "karakuri/eb-010-sqlite"}

	if err := store.SaveObjective(ctx, coreobjective.Objective{
		ID: "o-claims", Title: "t", Domain: "software", Refs: want,
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := store.GetObjective(ctx, "o-claims")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !slices.Equal(got.Refs, want) {
		t.Errorf("Refs = %q, want %q", got.Refs, want)
	}
}

// A row written before the column existed claims no branch, and reads back
// that way: it keeps answering for every branch no other objective claims.
func TestObjectiveWrittenWithoutBranchesClaimsNone(t *testing.T) {
	store, db := newStoreWithDB(t)

	if err := db.Exec(
		`INSERT INTO objectives (id, title, domain, created_at, updated_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		"o-old", "older row", "software",
	).Error; err != nil {
		t.Fatalf("insert: %v", err)
	}
	got, err := store.GetObjective(context.Background(), "o-old")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Refs != nil {
		t.Errorf("Refs = %q, want none", got.Refs)
	}
}
