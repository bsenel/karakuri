package command

import (
	"path/filepath"
	"strings"
	"testing"
)

// A migration that fails once it runs says which DSNs to check.
func TestMigrateFailureSaysWhatToCheck(t *testing.T) {
	missing := "sqlite:" + filepath.Join(t.TempDir(), "nope", "karakuri.db")

	_, err := runKrkCapturingStdout(t, "migrate", "--from", missing, "--to", missing)
	if err == nil {
		t.Fatal("migrate between unopenable databases succeeded, want an error")
	}
	for _, want := range []string{"migrate:", "--from and --to", "server is stopped"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}
