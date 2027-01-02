package command

import (
	"path/filepath"
	"strings"
	"testing"
)

// Copying a database onto itself is refused before anything is opened.
func TestMigrateRefusesSameDatabase(t *testing.T) {
	t.Chdir(t.TempDir())
	const pg = "postgres:postgres://u:hunter2@127.0.0.1:1/k"
	missing := "sqlite:" + filepath.Join("nope", "k.db")
	for name, dsns := range map[string][2]string{
		"same sqlite":   {missing, missing},
		"two spellings": {"sqlite:./k.db", "sqlite:k.db"},
		"same postgres": {pg, pg},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := runKrkCapturingStdout(t, "migrate", "--from", dsns[0], "--to", dsns[1])
			if err == nil || !strings.Contains(err.Error(), "--from and --to are the same database") {
				t.Fatalf("error = %v, want a refusal of the same database", err)
			}
			if strings.Contains(err.Error(), "hunter2") {
				t.Errorf("error %q holds the password", err)
			}
		})
	}
}
