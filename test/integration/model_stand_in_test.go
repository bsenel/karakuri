package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// nothingToAdd is the stand-in's answer when a test scripted none: no plan.
func nothingToAdd(string) string { return "nothing to add" }

// modelReply answers a Messages API request body with the model's text.
// scriptModel replaces it for one test.
var modelReply = nothingToAdd

// standInModels keeps the server a test is about to build off every real model
// (EB-024), whatever keys and CLIs the host has. Claude is pointed at a local
// stand-in for the Messages API. Gemini has no base URL setting, so its keys are
// cleared, which leaves its CLI fallback, and a `gemini` that only fails is put
// first on the PATH.
func standInModels(t *testing.T) {
	t.Helper()
	reply := modelReply
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_test", "type": "message", "role": "assistant", "model": "claude-sonnet-4-6",
			"content":     []map[string]any{{"type": "text", "text": reply(string(body))}},
			"stop_reason": "end_turn",
			"usage":       map[string]any{"input_tokens": 1, "output_tokens": 1},
		})
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_API_KEY", "not-a-real-key")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)

	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GOOGLE_AI_API_KEY", "")
	dir := t.TempDir()
	// #nosec G306 -- a stub executable in the test's own temporary directory
	if err := os.WriteFile(filepath.Join(dir, "gemini"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatalf("write the gemini stand-in: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
