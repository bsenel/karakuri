package storage_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// Phase 54 step 1a: a record is read back as it was written, and a token count
// the provider did not report is still NULL, not 0.
func TestModelCallRecordRoundTripsWithUnknownsKept(t *testing.T) {
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "calls.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	s := storage.NewGORMStorage(db)
	ctx := context.Background()
	n := func(v int) *int { return &v }
	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

	// Two records in the same instant, so the table must not key on the time.
	for _, rec := range []coreagent.ModelCallRecord{
		{
			Call:     coreagent.Call{Kind: coreagent.CallPlan, ObjectiveID: "obj", LoopID: "loop", Iteration: 3},
			Provider: "claude", Model: "m1", SystemBytes: 10, UserBytes: 20,
			InputTokens: n(100), CacheReadTokens: n(0), CacheWriteTokens: n(7), OutputTokens: n(9), At: at,
		},
		{Call: coreagent.Call{Kind: coreagent.CallEval}, Provider: "claude", Failed: true, At: at},
	} {
		if err := s.RecordModelCall(ctx, rec); err != nil {
			t.Fatalf("record %s: %v", rec.Kind, err)
		}
	}

	type row struct {
		objective, loop, provider, model     string
		iteration, system, user              int
		input, cacheRead, cacheWrite, output sql.NullInt64
		failed                               bool
		at                                   time.Time
	}
	read := func(kind string) row {
		t.Helper()
		var r row
		err := db.Raw(`SELECT objective_id, loop_id, iteration, provider, model, system_bytes, user_bytes,
			input_tokens, cache_read_tokens, cache_write_tokens, output_tokens, failed, created_at
			FROM model_calls WHERE kind = ?`, kind).Row().Scan(
			&r.objective, &r.loop, &r.iteration, &r.provider, &r.model, &r.system, &r.user,
			&r.input, &r.cacheRead, &r.cacheWrite, &r.output, &r.failed, &r.at)
		if err != nil {
			t.Fatalf("read the %s record: %v", kind, err)
		}
		return r
	}

	got := read(coreagent.CallPlan)
	if got.objective != "obj" || got.loop != "loop" || got.iteration != 3 || got.provider != "claude" || got.model != "m1" {
		t.Errorf("who and what = %+v", got)
	}
	if got.system != 10 || got.user != 20 || got.failed || !got.at.Equal(at) {
		t.Errorf("sizes, outcome and time = %+v", got)
	}
	for name, c := range map[string]struct {
		got  sql.NullInt64
		want int64
	}{
		"input": {got.input, 100}, "cache read": {got.cacheRead, 0},
		"cache write": {got.cacheWrite, 7}, "output": {got.output, 9},
	} {
		if !c.got.Valid || c.got.Int64 != c.want {
			t.Errorf("%s tokens = %+v, want %d", name, c.got, c.want)
		}
	}

	unknown := read(coreagent.CallEval)
	if !unknown.failed {
		t.Error("the failed call was not read back as failed")
	}
	for name, v := range map[string]sql.NullInt64{
		"input": unknown.input, "cache read": unknown.cacheRead,
		"cache write": unknown.cacheWrite, "output": unknown.output,
	} {
		if v.Valid {
			t.Errorf("%s tokens = %d, want NULL for unknown", name, v.Int64)
		}
	}
}
