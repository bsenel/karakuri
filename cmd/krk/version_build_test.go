package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A build stamped with -ldflags -X reports that value, and an unstamped one says dev.
func TestBuildStampsTheVersion(t *testing.T) {
	dir := t.TempDir()
	stamped := filepath.Join(dir, "krk-stamped")
	plain := filepath.Join(dir, "krk-plain")
	const pkg = "github.com/bsenel/karakuri/internal/version.Version"

	build := func(out string, flags ...string) {
		t.Helper()
		args := append([]string{"build"}, flags...)
		args = append(args, "-o", out, "github.com/bsenel/karakuri/cmd/krk")
		if b, err := exec.Command("go", args...).CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, b)
		}
	}
	build(stamped, "-ldflags", "-X "+pkg+"=v9.9.9-test")
	build(plain)

	run := func(bin string) string {
		t.Helper()
		cmd := exec.Command(bin, "--api-url", "http://127.0.0.1:1/api/v1", "version")
		cmd.Env = append(os.Environ(), "KARAKURI_CREDENTIALS="+filepath.Join(dir, "none.json"))
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s version: %v\n%s", bin, err, b)
		}
		return string(b)
	}
	if out := run(stamped); !strings.Contains(out, "v9.9.9-test") {
		t.Errorf("stamped build prints %q, want it to contain v9.9.9-test", out)
	}
	if out := run(plain); !strings.Contains(out, "dev") {
		t.Errorf("unstamped build prints %q, want it to contain dev", out)
	}
}
