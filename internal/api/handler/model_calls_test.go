package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/api/handler"
	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// filterLog keeps the filters the two model call reads were given.
type filterLog struct {
	storage.StorageAdapter
	sums, idle []coreagent.ModelCallFilter
}

func (l *filterLog) SumModelCalls(ctx context.Context, f coreagent.ModelCallFilter) ([]coreagent.ModelCallSum, error) {
	l.sums = append(l.sums, f)
	return l.StorageAdapter.SumModelCalls(ctx, f)
}

func (l *filterLog) SumIdleModelCalls(ctx context.Context, f coreagent.ModelCallFilter) (coreagent.ModelCallTotals, error) {
	l.idle = append(l.idle, f)
	return l.StorageAdapter.SumIdleModelCalls(ctx, f)
}

// Both reads must count the same calls, so the handler fixes the end of the
// window once when the caller gives none.
func TestModelCallSumsReadOneFixedWindow(t *testing.T) {
	given := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		until string
		// The one record is made now, which is after the caller's until.
		calls int64
	}{
		{name: "no until counts a call made just before the request", calls: 1},
		{name: "the caller's until", until: given.Format(time.RFC3339)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "calls.db"))
			if err != nil {
				t.Fatalf("open db: %v", err)
			}
			if err := platformdb.RunMigrations(db, ""); err != nil {
				t.Fatalf("migrate: %v", err)
			}
			store := &filterLog{StorageAdapter: storage.NewGORMStorage(db)}
			before := time.Now()
			if err := store.RecordModelCall(context.Background(), coreagent.ModelCallRecord{
				Call: coreagent.Call{Kind: coreagent.CallPlan}, Provider: "claude", At: before,
			}); err != nil {
				t.Fatalf("record call: %v", err)
			}
			target := "/api/v1/cost/calls"
			if tc.until != "" {
				target += "?until=" + url.QueryEscape(tc.until)
			}
			w := httptest.NewRecorder()
			(&handler.ModelCallHandler{Store: store}).Sums(w, httptest.NewRequest(http.MethodGet, target, nil))
			after := time.Now()
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d: %s", w.Code, w.Body)
			}
			if len(store.sums) != 1 || len(store.idle) != 1 {
				t.Fatalf("reads = %d sums, %d idle; want one of each", len(store.sums), len(store.idle))
			}
			until := store.sums[0].Until
			if !until.Equal(store.idle[0].Until) {
				t.Errorf("until of the sums = %s, of the idle sum = %s", until, store.idle[0].Until)
			}
			switch {
			case tc.until != "":
				if !until.Equal(given) {
					t.Errorf("until = %s, want the caller's %s", until, given)
				}
			case until.Before(before) || until.After(after):
				t.Errorf("until = %s, want the time of the request", until)
			}
			var report coreagent.ModelCallReport
			if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
				t.Fatalf("read report: %v", err)
			}
			if report.Total.Calls != tc.calls {
				t.Errorf("calls = %d, want %d", report.Total.Calls, tc.calls)
			}
		})
	}
}
