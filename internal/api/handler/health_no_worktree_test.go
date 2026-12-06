package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/api/handler"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/tools"
)

// Phase 39 step 4, slice S3: git.WorktreeManager leaves the core's wiring, so
// GET /health has no worktree manager to report on. git.worktree_manager is
// gone; git.repo_path stays as it was. The handler is built without naming
// the Worktrees field so this test compiles before and after it goes.
func TestHealthNamesNoWorktree(t *testing.T) {
	h := &handler.HealthHandler{
		Providers: llm.NewRegistry(nil),
		Tools:     tools.NewRegistry(),
		Exporters: observability.NewExporterRegistry(),
		Details:   (&config.Config{Git: config.GitConfig{RepoPath: "/srv/karakuri"}}).HealthDetails(),
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	for _, k := range worktreeKeys(body, "") {
		t.Errorf("GET /health has the field %q; the core holds no worktree manager, the software pack keeps its own worktrees", k)
	}

	git, ok := body["git"].(map[string]any)
	if !ok {
		t.Fatalf("GET /health git = %#v, want an object with repo_path", body["git"])
	}
	if git["repo_path"] != "/srv/karakuri" {
		t.Errorf("GET /health git.repo_path = %v, want %q unchanged", git["repo_path"], "/srv/karakuri")
	}
}

// worktreeKeys is every key, dotted from the root, of a decoded JSON value
// whose name holds "worktree".
func worktreeKeys(v any, at string) []string {
	var found []string
	switch x := v.(type) {
	case map[string]any:
		for k, sub := range x {
			path := k
			if at != "" {
				path = at + "." + k
			}
			if strings.Contains(strings.ToLower(k), "worktree") {
				found = append(found, path)
			}
			found = append(found, worktreeKeys(sub, path)...)
		}
	case []any:
		for _, sub := range x {
			found = append(found, worktreeKeys(sub, at+"[]")...)
		}
	}
	return found
}
