package command

import (
	"os"
	"strings"
	"testing"
)

// A machine without Node is told to install it, not only that npm was not found.
func TestWebWithoutNpmSaysToInstallNode(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("web", 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("web/package.json", []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())

	err := run("npm", "run", "dev")
	if err == nil {
		t.Fatal("run without npm succeeded, want an error")
	}
	for _, want := range []string{"npm", "Install Node 20.19+", "krk web --install"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}
