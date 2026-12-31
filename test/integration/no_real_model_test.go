package integration_test

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// fakeModelCLIs puts a `claude` and a `gemini` first on the PATH that each
// append their name to a record file and exit. They shadow any real CLI, so a
// test that uses them cannot spend anybody's quota. The rest of the PATH stays,
// because the server needs git.
func fakeModelCLIs(t *testing.T) (record string) {
	t.Helper()
	dir := t.TempDir()
	record = filepath.Join(dir, "calls")
	names := []string{"claude", "gemini"}
	for _, name := range names {
		script := "#!/bin/sh\necho " + name + " >> '" + record + "'\n"
		// #nosec G306 -- a stub executable in the test's own temporary directory
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatalf("write fake %s: %v", name, err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, name := range names {
		found, err := exec.LookPath(name)
		if err != nil || found != filepath.Join(dir, name) {
			t.Fatalf("the fake %s does not shadow the PATH: found %q, err %v", name, found, err)
		}
	}
	return record
}

// EB-024: a server built by newTestApp starts real passes, and with no API key
// the providers fall back to the host's CLIs. No test may reach a real model
// unless it asks to.
func TestAnAppBuiltForATestReachesNoRealModel(t *testing.T) {
	record := fakeModelCLIs(t)
	for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "GOOGLE_API_KEY", "GOOGLE_AI_API_KEY"} {
		t.Setenv(name, "")
	}
	ctx := context.Background()

	dbPath := filepath.Join(t.TempDir(), "no-real-model.db")
	apiApp, token, removeDB := newTestApp(t, func(cfg *config.Config) { cfg.Database.DSN = dbPath })
	srv := httptest.NewServer(validateResponses(t, apiApp.Handler()))
	t.Cleanup(func() { srv.Close(); removeDB() })

	twinID := createTwin(t, srv.URL, token, "no-real-model-twin")
	objID := createObjective(t, srv.URL, token, twinID, "keep the build green")
	resp := doJSON(t, token, http.MethodPut, srv.URL+"/api/v1/objectives/"+objID+"/standing", map[string]any{
		"cadence":  map[string]any{"sense": "1h", "min_interval": "30m"},
		"autonomy": map[string]any{"level": "propose", "ceiling": "act_with_notice"},
	})
	assertStatus(t, resp, http.StatusOK)
	resp.Body.Close()

	// Make the reconcile due now, as the restart test does: the first sight of
	// an objective would otherwise only sense the world and record a baseline.
	gormDB, err := platformdb.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	store := storage.NewGORMStorage(gormDB)
	id := objective.ObjectiveID(objID)
	st, err := store.GetReconcileState(ctx, id)
	if err != nil {
		t.Fatalf("get reconcile state: %v", err)
	}
	due := time.Now().UTC().Add(-time.Second)
	st.NextDueAt, st.NextReconcileAt = &due, &due
	if err := store.SaveReconcileState(ctx, st); err != nil {
		t.Fatalf("save reconcile state: %v", err)
	}

	apiApp.Reconcile.Tick(ctx)
	// A pass's outcome is recorded when the pass has ended, whether its loop
	// finished or stopped to ask a human.
	eventually(t, "a pass that ran a loop to end", func() bool {
		history, err := apiApp.Reconcile.History(ctx, id, 10)
		if err != nil {
			t.Fatalf("history: %v", err)
		}
		return slices.ContainsFunc(history, func(o reconcile.Outcome) bool { return o.LoopID != "" })
	})

	calls, err := os.ReadFile(filepath.Clean(record))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatalf("read the record of CLI calls: %v", err)
	}
	t.Errorf("a test app reached a model CLI on the PATH; calls, in order: %s",
		strings.Join(strings.Fields(string(calls)), ", "))
}
