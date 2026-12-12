package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bsenel/karakuri/internal/api/handler"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/version"
)

func TestHealthHandler(t *testing.T) {
	reg := llm.NewRegistry(nil)
	t.Setenv("ANTHROPIC_API_KEY", "fixture-not-a-key")
	claude, err := llm.NewClaudeProvider(llm.WithClaudeModel("claude-sonnet-4-6"))
	if err != nil {
		t.Fatalf("NewClaudeProvider: %v", err)
	}
	reg.Register(claude)
	exporters := observability.NewExporterRegistry()
	exporters.Register(observability.NewLocalFileExporter(t.TempDir(), "ndjson", "ndjson"))

	h := &handler.HealthHandler{
		Providers: reg, Tools: tools.NewRegistry(), Exporters: exporters,
		Sections: map[string]any{"git": map[string]any{"repo_path": "."}},
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected ok, got %v", body["status"])
	}
}

// Phase 47 step 1: the public handler says only that the server is up, and the
// details handler writes what the public one used to.
func TestHealthHandlerPublicAndDetails(t *testing.T) {
	h := &handler.HealthHandler{
		Providers: llm.NewRegistry(nil),
		Tools:     tools.NewRegistry(),
		Exporters: observability.NewExporterRegistry(),
		Sections:  map[string]any{"git": map[string]any{"repo_path": "/srv/karakuri"}},
	}
	get := func(t *testing.T, serve http.HandlerFunc, path string) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		serve(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: status %d", path, w.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		return body
	}

	t.Run("public", func(t *testing.T) {
		body := get(t, h.ServeHTTP, "/api/v1/health")
		if len(body) != 1 || body["status"] != "ok" {
			t.Errorf("public health = %v, want only status ok", body)
		}
	})

	t.Run("details", func(t *testing.T) {
		body := get(t, h.Details, "/api/v1/health/details")
		for _, k := range []string{"status", "providers", "adapters", "mcp", "exporters", "git"} {
			if _, ok := body[k]; !ok {
				t.Errorf("health details has no %q field: %v", k, body)
			}
		}
		if body["version"] != version.Version {
			t.Errorf("health details version = %v, want %q", body["version"], version.Version)
		}
	})
}
