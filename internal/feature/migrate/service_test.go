package migrate_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/feature/migrate"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/db/schema"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// A model call record moves with the database, and a token count nobody
// reported stays unknown rather than becoming 0.
func TestRunCopiesModelCalls(t *testing.T) {
	ctx := context.Background()
	from := filepath.Join(t.TempDir(), "from.db")
	to := filepath.Join(t.TempDir(), "to.db")

	src, err := platformdb.Open("sqlite", from)
	if err != nil {
		t.Fatalf("open source: %v", err)
	}
	if err := platformdb.RunMigrations(src, from); err != nil {
		t.Fatalf("migrate source: %v", err)
	}
	input := 7
	if err := storage.NewGORMStorage(src).RecordModelCall(ctx, coreagent.ModelCallRecord{
		Call:        coreagent.Call{Kind: coreagent.CallPlan, ObjectiveID: "one", LoopID: "loop"},
		InputTokens: &input, At: time.Now(),
	}); err != nil {
		t.Fatalf("record call: %v", err)
	}

	report, err := migrate.Run(ctx, migrate.Plan{FromDriver: "sqlite", FromDSN: from, ToDriver: "sqlite", ToDSN: to})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := report.Tables["model_calls"]; got != 1 {
		t.Errorf("reported model_calls = %d, want 1", got)
	}

	dst, err := platformdb.Open("sqlite", to)
	if err != nil {
		t.Fatalf("open target: %v", err)
	}
	var rows []schema.ModelCallModel
	if err := dst.Find(&rows).Error; err != nil {
		t.Fatalf("read target: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("copied rows = %d, want 1", len(rows))
	}
	if r := rows[0]; r.InputTokens == nil || *r.InputTokens != input || r.OutputTokens != nil {
		t.Errorf("tokens: input %v, output %v; want %d and unknown", r.InputTokens, r.OutputTokens, input)
	}
}

// A source that no server opened since model calls were recorded has no table
// for them; the rest of it still migrates.
func TestRunAcceptsASourceWithoutModelCalls(t *testing.T) {
	ctx := context.Background()
	from := filepath.Join(t.TempDir(), "from.db")
	to := filepath.Join(t.TempDir(), "to.db")

	src, err := platformdb.Open("sqlite", from)
	if err != nil {
		t.Fatalf("open source: %v", err)
	}
	if err := platformdb.RunMigrations(src, from); err != nil {
		t.Fatalf("migrate source: %v", err)
	}
	if err := src.Create(&schema.TwinModel{ID: "twin"}).Error; err != nil {
		t.Fatalf("create twin: %v", err)
	}
	if err := src.Create(&schema.ToolEventModel{ID: "event"}).Error; err != nil {
		t.Fatalf("create tool event: %v", err)
	}
	if err := src.Migrator().DropTable(&schema.ModelCallModel{}); err != nil {
		t.Fatalf("drop model_calls: %v", err)
	}

	report, err := migrate.Run(ctx, migrate.Plan{FromDriver: "sqlite", FromDSN: from, ToDriver: "sqlite", ToDSN: to})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	dst, err := platformdb.Open("sqlite", to)
	if err != nil {
		t.Fatalf("open target: %v", err)
	}
	var twins, events int64
	if err := dst.Model(&schema.TwinModel{}).Count(&twins).Error; err != nil {
		t.Fatalf("count twins: %v", err)
	}
	if err := dst.Model(&schema.ToolEventModel{}).Count(&events).Error; err != nil {
		t.Fatalf("count tool events: %v", err)
	}
	if twins != 1 || events != 1 || report.Tables["twins"] != 1 || report.Tables["tool_events"] != 1 {
		t.Errorf("copied twins %d, tool events %d, reported %v; want one of each", twins, events, report.Tables)
	}
}
