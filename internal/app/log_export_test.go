package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/platform/observability"
)

// EB-006: these go through BootstrapServer and read what the local exporter
// wrote, so they pin that the shipped server installs the log handler.

// builtinLogger is slog's default before any test replaced it: what an embedder
// that never calls slog.SetDefault hands to BootstrapServer.
var builtinLogger = slog.Default()

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// restoreDefaultLogger restores slog's default and the log package's output,
// which slog.SetDefault redirects and does not restore for the built-in handler.
func restoreDefaultLogger(t *testing.T) {
	t.Helper()
	prev, w, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(prev)
		log.SetOutput(w)
		log.SetFlags(flags)
	})
}

// localExporterConfig writes a configuration with the local exporter enabled and
// returns its path and the directory the exporter writes to.
func localExporterConfig(t *testing.T) (cfgPath, exportDir string) {
	t.Helper()
	dir := t.TempDir()
	// Nothing in the caller's environment may redirect the database, and a set
	// GitHub token keeps Load from shelling out to gh.
	t.Setenv("KARAKURI_DATABASE_DRIVER", "")
	t.Setenv("KARAKURI_DATABASE_DSN", "")
	t.Setenv("GITHUB_TOKEN", "preexisting-token")
	t.Setenv("KARAKURI_TEST_ADMIN_PASSWORD", "log-export-test-password")

	exportDir = filepath.Join(dir, "export")
	yaml := fmt.Sprintf(`database:
  driver: sqlite
  dsn: %q
git:
  repo_path: %q
auth:
  jwt:
    keys:
      - id: test
        algorithm: HS256
        active: true
        secret: %q
  bootstrap:
    password_env: KARAKURI_TEST_ADMIN_PASSWORD
reconcile:
  enabled: false
observability:
  exporters:
    - name: local
      enabled: true
      path: %q
`, filepath.Join(dir, "karakuri.db"), dir, strings.Repeat("integration-test-signing-key", 2), exportDir)

	cfgPath = filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(yaml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return cfgPath, exportDir
}

// bootAndLog starts the server and then runs emit, within a time limit.
func bootAndLog(t *testing.T, cfgPath string, emit func()) {
	t.Helper()
	type result struct {
		boot *Bootstrap
		err  error
	}
	done := make(chan result, 1)
	go func() {
		boot, err := BootstrapServer(cfgPath)
		if err == nil {
			emit()
		}
		done <- result{boot, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("BootstrapServer: %v", r.err)
		}
		t.Cleanup(r.boot.Close)
	case <-time.After(30 * time.Second):
		// A panic, not t.Fatal: the cleanup would block on the held lock.
		panic("BootstrapServer and logging did not return within 30s: the default logger deadlocked")
	}
}

func exportedLogs(t *testing.T, exportDir string) []observability.LogRecord {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(exportDir, "logs", "*", "logs-*.ndjson"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	var out []observability.LogRecord
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		s := bufio.NewScanner(f)
		s.Buffer(nil, 1<<20)
		for s.Scan() {
			var r observability.LogRecord
			// A line still being written does not parse yet; the next poll reads it.
			if json.Unmarshal(s.Bytes(), &r) == nil {
				out = append(out, r)
			}
		}
		_ = f.Close()
	}
	return out
}

// waitExported polls until the server's flush tick (10s) has written message.
func waitExported(t *testing.T, exportDir, message string) []observability.LogRecord {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		logs := exportedLogs(t, exportDir)
		for _, r := range logs {
			if r.Message == message {
				return logs
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("log %q did not reach the local exporter within 15s; exported: %+v", message, logs)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// cmd/server sets a text handler and then calls BootstrapServer.
func TestBootstrapServerExportsWarnLogs(t *testing.T) {
	cfgPath, exportDir := localExporterConfig(t)
	restoreDefaultLogger(t)
	out := &lockedBuffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(out, nil)))

	bootAndLog(t, cfgPath, func() {
		slog.Info("eb006 info marker")
		slog.Warn("eb006 warn marker", "instance", "github")
	})

	for _, want := range []string{"eb006 info marker", "eb006 warn marker"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the server's own handler did not receive %q", want)
		}
	}
	for _, r := range waitExported(t, exportDir, "eb006 warn marker") {
		if r.Message == "eb006 info marker" {
			t.Errorf("an INFO record was exported: %+v", r)
		}
		if r.Message == "eb006 warn marker" && r.Labels["instance"] != "github" {
			t.Errorf("warn labels = %v, want instance=github", r.Labels)
		}
	}
}

// With no default logger set, the current handler is slog's built-in one, which
// writes through the log package. Wrapping it and passing the result to
// slog.SetDefault routes the log package back into the wrapper, which deadlocks.
func TestBootstrapServerWithBuiltinDefaultLoggerDoesNotDeadlock(t *testing.T) {
	cfgPath, exportDir := localExporterConfig(t)
	restoreDefaultLogger(t)
	slog.SetDefault(builtinLogger)
	log.SetOutput(&lockedBuffer{})

	bootAndLog(t, cfgPath, func() {
		slog.Info("eb006 builtin info")
		log.Printf("eb006 builtin log.Printf")
		slog.Warn("eb006 builtin warn")
	})

	waitExported(t, exportDir, "eb006 builtin warn")
}
