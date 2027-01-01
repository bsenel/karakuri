//go:build postgres

// Postgres-backed integration test. Opt-in via the `postgres` build tag so the
// default `go test ./...` keeps running against SQLite without external deps.
//
// Run with:
//
//	KARAKURI_TEST_POSTGRES_DSN="host=localhost port=5432 user=karakuri \
//	                            password=secret dbname=karakuri sslmode=disable" \
//	go test -tags=postgres ./test/integration/...
//
// Verifies:
//   - PostgreSQL dialect opens + migrates the schema cleanly
//   - StorageAdapter round-trips a twin (Save → Get → List → UpdateBindings)
//   - The pgvector memory backend initializes (creates the extension + table)
//   - SQLite → Postgres migration via the krk migrate service preserves rows
package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/core/twin"
	"github.com/bsenel/karakuri/internal/feature/migrate"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/db/schema"
	platmem "github.com/bsenel/karakuri/internal/platform/memory"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

func pgDSN(t *testing.T) string {
	dsn := os.Getenv("KARAKURI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("KARAKURI_TEST_POSTGRES_DSN not set; skipping postgres-backed tests")
	}
	return dsn
}

// TestPostgresDialectOpens verifies the postgres dialect can be opened and
// the GORM AutoMigrate pass creates every required table.
func TestPostgresDialectOpens(t *testing.T) {
	dsn := pgDSN(t)
	db, err := platformdb.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if err := platformdb.RunMigrations(db, dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	// Spot-check one table.
	if err := db.AutoMigrate(&schema.TwinModel{}); err != nil {
		t.Fatalf("re-migrate twins: %v", err)
	}
}

// TestPostgresTwinRoundtrip exercises the StorageAdapter against Postgres.
func TestPostgresTwinRoundtrip(t *testing.T) {
	dsn := pgDSN(t)
	db, err := platformdb.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if err := platformdb.RunMigrations(db, dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := storage.NewGORMStorage(db)

	id := "pg-twin-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	tw := twin.DigitalTwin{
		ID: id, Name: "pg-test", Kind: twin.KindTeam, Domain: "software",
		AdapterBindings: map[string]string{"versioncontrol": "acme_github"},
	}
	ctx := context.Background()
	if err := store.SaveTwin(ctx, tw); err != nil {
		t.Fatalf("save twin: %v", err)
	}
	got, err := store.GetTwin(ctx, id)
	if err != nil {
		t.Fatalf("get twin: %v", err)
	}
	if got.AdapterBindings["versioncontrol"] != "acme_github" {
		t.Errorf("bindings round-trip mismatch: %+v", got.AdapterBindings)
	}
}

// TestPgVectorBackendInit verifies the pgvector backend creates its extension
// + table on first init without panicking.
func TestPgVectorBackendInit(t *testing.T) {
	dsn := pgDSN(t)
	db, err := platformdb.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if _, err := platmem.NewSemanticMemoryPgVector(context.Background(), db, 1536); err != nil {
		t.Fatalf("pgvector init: %v (pgvector extension may not be installed on the test database)", err)
	}
}

// TestPostgresIdleSumReadsAPlanHoldingANUL holds the idle sum to a plan row
// PostgreSQL's json operators could refuse to read: a NUL in the reasoning,
// beside a literal backslash followed by u0000 (Phase 54, Decision). Beside the
// pass that acted are passes that did not, so a statement that matches nothing
// fails too.
func TestPostgresIdleSumReadsAPlanHoldingANUL(t *testing.T) {
	dsn := pgDSN(t)
	db, err := platformdb.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if err := platformdb.RunMigrations(db, dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := storage.NewGORMStorage(db)
	ctx := context.Background()

	id := "pg-idle-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	nullID := id + "-null"
	now := time.Now()
	// pass records one ended pass: its model call, its pass row and its plan.
	pass := func(objectiveID, loopID, reasoning string, actions []map[string]any) {
		t.Helper()
		payload, err := json.Marshal(map[string]any{
			"loop_id": loopID, "reasoning": reasoning, "actions": actions,
		})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if err := store.RecordModelCall(ctx, coreagent.ModelCallRecord{
			Call:     coreagent.Call{Kind: coreagent.CallPlan, ObjectiveID: objectiveID, LoopID: loopID},
			Provider: "claude", At: now,
		}); err != nil {
			t.Fatalf("record call: %v", err)
		}
		if err := store.SaveReconcileOutcome(ctx, reconcile.Outcome{
			ID: loopID, LoopID: loopID, ObjectiveID: objective.ObjectiveID(objectiveID),
			Trigger: "schedule", StartedAt: now, EndedAt: now,
		}); err != nil {
			t.Fatalf("record pass: %v", err)
		}
		if err := store.SaveToolEvent(ctx, storage.ToolEvent{
			ID: loopID, ObjectiveID: objectiveID, Kind: storage.ToolEventPlan,
			PayloadJSON: string(payload), CreatedAt: now,
		}); err != nil {
			t.Fatalf("record plan: %v", err)
		}
	}
	pass(id, id, "a NUL \x00 and the text \\u0000", []map[string]any{{"capability": "send_message"}})
	pass(id, id+"-empty", "nothing to do", []map[string]any{})
	// A nil list is written as null.
	pass(nullID, nullID, "nothing to do", nil)

	for _, tc := range []struct{ actions, objectiveID string }{
		{"[]", id},
		{"null", nullID},
	} {
		got, err := store.SumIdleModelCalls(ctx, coreagent.ModelCallFilter{ObjectiveID: tc.objectiveID})
		if err != nil {
			t.Fatalf("sum idle beside actions %s: %v", tc.actions, err)
		}
		if got.Calls != 1 {
			t.Errorf("idle calls = %d, want 1: only the pass with actions %s did not act", got.Calls, tc.actions)
		}
	}
}

// TestSQLiteToPostgresMigration verifies the migrate service copies rows from
// a fresh SQLite source to the test Postgres target. Cleans up the source file;
// leaves the Postgres tables populated (caller is expected to TRUNCATE between
// runs or use a disposable test DB).
func TestSQLiteToPostgresMigration(t *testing.T) {
	dsn := pgDSN(t)
	srcFile, err := os.CreateTemp("", "karakuri-migrate-src-*.db")
	if err != nil {
		t.Fatalf("temp src db: %v", err)
	}
	srcPath := srcFile.Name()
	srcFile.Close()
	defer os.Remove(srcPath)

	// Seed source with a twin via the storage adapter so we know exactly what we expect.
	srcDB, err := platformdb.Open("sqlite", srcPath)
	if err != nil {
		t.Fatalf("open src: %v", err)
	}
	if err := platformdb.RunMigrations(srcDB, srcPath); err != nil {
		t.Fatalf("migrate src: %v", err)
	}
	srcStore := storage.NewGORMStorage(srcDB)
	id := "mig-twin-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := srcStore.SaveTwin(context.Background(), twin.DigitalTwin{
		ID: id, Name: "mig", Kind: twin.KindTeam, Domain: "software",
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	report, err := migrate.Run(context.Background(), migrate.Plan{
		FromDriver: "sqlite", FromDSN: srcPath,
		ToDriver: "postgres", ToDSN: dsn,
	})
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if report.Tables["twins"] < 1 {
		t.Errorf("expected at least 1 twin migrated, got %d", report.Tables["twins"])
	}
}

// TestPostgresMigrationLeavesModelCallIDsUsable records a call after a
// migration: the copied ids must not be given out again.
func TestPostgresMigrationLeavesModelCallIDsUsable(t *testing.T) {
	dsn := pgDSN(t)
	ctx := context.Background()
	srcPath := filepath.Join(t.TempDir(), "src.db")
	src, err := platformdb.Open("sqlite", srcPath)
	if err != nil {
		t.Fatalf("open src: %v", err)
	}
	if err := platformdb.RunMigrations(src, srcPath); err != nil {
		t.Fatalf("migrate src: %v", err)
	}
	// Far past the sequence of a used test database, and new on every run.
	copied := uint(time.Now().UnixNano())
	id := "pg-mig-" + strconv.FormatUint(uint64(copied), 10)
	if err := src.Create(&schema.ModelCallModel{ID: copied, ObjectiveID: id, Kind: coreagent.CallPlan}).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := migrate.Run(ctx, migrate.Plan{
		FromDriver: "sqlite", FromDSN: srcPath, ToDriver: "postgres", ToDSN: dsn,
	}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	dst, err := platformdb.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if err := storage.NewGORMStorage(dst).RecordModelCall(ctx, coreagent.ModelCallRecord{
		Call: coreagent.Call{Kind: coreagent.CallPlan, ObjectiveID: id}, At: time.Now(),
	}); err != nil {
		t.Fatalf("record after migration: %v", err)
	}
	var newest schema.ModelCallModel
	if err := dst.Where("objective_id = ?", id).Order("id DESC").First(&newest).Error; err != nil {
		t.Fatalf("read back: %v", err)
	}
	if newest.ID <= copied {
		t.Errorf("new record has id %d, want one after the copied id %d", newest.ID, copied)
	}
}
