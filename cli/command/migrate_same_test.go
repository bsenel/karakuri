package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Copying a database onto itself is refused before anything is opened.
func TestMigrateRefusesSameDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("real.db", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.db", "link.db"); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(dir, "real.db")
	const pg = "postgres:postgres://u:hunter2@127.0.0.1:1/k"
	missing := "sqlite:" + filepath.Join("nope", "k.db")
	for name, dsns := range map[string][2]string{
		"same sqlite":   {missing, missing},
		"two spellings": {"sqlite:./k.db", "sqlite:k.db"},
		"same postgres": {pg, pg},

		"relative and absolute":   {"sqlite:real.db", "sqlite:" + abs},
		"symlink":                 {"sqlite:link.db", "sqlite:real.db"},
		"file: form":              {"sqlite:file:real.db", "sqlite:real.db"},
		"file: form with a query": {"sqlite:real.db", "sqlite:file:real.db?_pragma=busy_timeout(5000)"},
		"file: URI and a symlink": {"sqlite:file://" + abs, "sqlite:link.db"},
		"file: of a missing file": {"sqlite:file:k.db?cache=shared", "sqlite:k.db"},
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

// Only one file behind two names is refused: two files are not, and stripping
// file: or a query adds no refusal for an in-memory database.
func TestSameDatabaseKeepsDistinctOnesApart(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"a.db", "b.db"} {
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, dsns := range map[string][2]string{
		"two files":           {"a.db", "file:b.db?cache=shared"},
		"one file missing":    {"a.db", "c.db"},
		"memory as a file:":   {":memory:", "file::memory:"},
		"memory with queries": {"file::memory:?cache=shared", "file::memory:"},
		"mode=memory":         {"file:a.db?mode=memory", "a.db"},
	} {
		if sameDatabase("sqlite", dsns[0], "sqlite", dsns[1]) {
			t.Errorf("%s: %q and %q are refused as one database", name, dsns[0], dsns[1])
		}
	}
	if sameDatabase("postgres", "postgres://h/k?sslmode=disable", "postgres", "postgres://h/k") {
		t.Error("postgres DSNs are not compared as written")
	}
}
