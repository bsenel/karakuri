package procenv

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A process of the run that is still writing into the run's HOME while the
// cleanup removes it must not leave the HOME behind: the cleanup retries until
// the directory is gone.
func TestRunHomeCleanupRemovesTheHomeWhileAChildStillWrites(t *testing.T) {
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	home := env["HOME"]
	dir := filepath.Join(home, ".config", "go", "telemetry")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	stop := time.Now().Add(300 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; time.Now().Before(stop); i++ {
			// Writes into the existing directory only, like a late log line.
			_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d", i)), []byte("x"), 0o600)
		}
	}()
	cleanup()
	<-done
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("the run's HOME %q still exists once cleanup returned (stat error %v)", home, err)
		_ = filepath.WalkDir(home, func(p string, _ os.DirEntry, _ error) error {
			t.Logf("left: %s", p)
			return nil
		})
		_ = os.RemoveAll(home)
	}
}

// The Go command's telemetry is off in the run's home, so no process of the
// run writes there after the home is removed.
func TestRunHomeSwitchesGoTelemetryOff(t *testing.T) {
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	mode, err := os.ReadFile(filepath.Join(env["HOME"], ".config", "go", "telemetry", "mode"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(mode), "off ") {
		t.Errorf("go telemetry mode file = %q, want \"off <date>\"", mode)
	}
}

// A removal that fails is reported, not swallowed.
func TestRunHomeCleanupReportsARemovalThatFailed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes read-only directories")
	}
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	home := env["HOME"]
	locked := filepath.Join(home, "locked")
	if err := os.MkdirAll(locked, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(locked, 0o750)
		_ = os.RemoveAll(home)
	})
	cleanup()
	if !strings.Contains(logs.String(), "run home") || !strings.Contains(logs.String(), home) {
		t.Errorf("a failed removal of %q was not reported; log: %q", home, logs.String())
	}
}
