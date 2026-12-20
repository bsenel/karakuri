package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/api/handler"
	karakuriauth "github.com/bsenel/karakuri/internal/auth"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/go-chi/chi/v5"
)

// Phase 53 step 2: the reconcile status, over REST and over MCP, carries the
// provider's quota windows beside state and history.

type statusQuotaReader struct {
	windows []providerquota.Window
	err     error
}

func (r statusQuotaReader) Windows(context.Context) ([]providerquota.Window, error) {
	return r.windows, r.err
}

func twoWindows() statusQuotaReader {
	short, long := 0.83, 0.0
	at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	reset := at.Add(time.Hour)
	return statusQuotaReader{windows: []providerquota.Window{
		{Name: "five_hour", UsedShare: &short, ResetsAt: &reset, ObservedAt: at},
		{Name: "seven_day", UsedShare: &long, ObservedAt: at},
	}}
}

// quotaStatusCases are the things a status can be asked over.
func quotaStatusCases() map[string]providerquota.Reader {
	return map[string]providerquota.Reader{
		"two windows": twoWindows(),
		"unsupported": statusQuotaReader{err: providerquota.ErrUnsupported},
		"no reader":   nil,
	}
}

func wantQuotaStatus(t *testing.T, body string, reader providerquota.Reader) {
	t.Helper()
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	for _, field := range []string{"state", "history", "quota"} {
		if _, ok := got[field]; !ok {
			t.Fatalf("no %q field in %s", field, body)
		}
	}
	var quota providerquota.Status
	if err := json.Unmarshal(got["quota"], &quota); err != nil {
		t.Fatalf("decode quota %s: %v", got["quota"], err)
	}
	// Compacted, because the MCP tool's text may be indented.
	compact, err := json.Marshal(got["quota"])
	if err != nil {
		t.Fatal(err)
	}
	if fake, ok := reader.(statusQuotaReader); ok && fake.err == nil {
		if quota.State != "known" || len(quota.Windows) != 2 {
			t.Fatalf("quota = %s, want two known windows", compact)
		}
		for _, want := range []string{`"five_hour"`, `"used_share":0.83`, `"resets_at"`, `"seven_day"`, `"used_share":0,`} {
			if !strings.Contains(string(compact), want) {
				t.Errorf("quota = %s, want it to hold %s", compact, want)
			}
		}
		return
	}
	if quota.State != "unknown" || quota.Reason == "" {
		t.Errorf("quota = %s, want unknown with a reason", compact)
	}
	for _, absent := range []string{`"used_share"`, `"windows"`} {
		if strings.Contains(string(compact), absent) {
			t.Errorf("unknown quota = %s holds %s", compact, absent)
		}
	}
}

func TestReconcileGetCarriesTheQuotaWindows(t *testing.T) {
	for name, reader := range quotaStatusCases() {
		t.Run(name, func(t *testing.T) {
			w := newPauseAuditWorld(t)
			if reader != nil {
				w.svc.WithQuotaReader(reader)
			}
			h := &handler.ReconcileHandler{Reconcile: w.svc, Store: w.store}
			r := chi.NewRouter()
			r.Get("/api/v1/objectives/{id}/reconcile", h.Get)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
				"/api/v1/objectives/"+string(pauseAuditObjective)+"/reconcile", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
			}
			wantQuotaStatus(t, rec.Body.String(), reader)
		})
	}
}

func TestMCPReconcileStatusCarriesTheQuotaWindows(t *testing.T) {
	for name, reader := range quotaStatusCases() {
		t.Run(name, func(t *testing.T) {
			w := newPauseAuditWorld(t)
			if reader != nil {
				w.svc.WithQuotaReader(reader)
			}
			f := newMCPFixture(t, karakuriauth.ActionObjectiveRead)
			f.h.Reconcile = w.svc
			res := toolResult(t, f.call(t, "reconcile_status", map[string]any{"objective_id": string(pauseAuditObjective)}))
			if res.IsError {
				t.Fatalf("reconcile_status failed: %s", res.Text())
			}
			wantQuotaStatus(t, res.Text(), reader)
		})
	}
}
