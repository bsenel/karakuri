package command

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/db/schema"
)

// A target that already has a row of the source makes the copy fail, so the
// help and the failure both ask for an empty target.
func TestMigrateAsksForAnEmptyTarget(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.db"), filepath.Join(dir, "b.db")
	g, err := db.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunMigrations(g, src); err != nil {
		t.Fatal(err)
	}
	if err := g.Create(&schema.TwinModel{ID: "t1", Name: "one"}).Error; err != nil {
		t.Fatal(err)
	}
	args := []string{"migrate", "--from", "sqlite:" + src, "--to", "sqlite:" + dst}
	if _, err := runKrkCapturingStdout(t, args...); err != nil {
		t.Fatalf("first copy: %v", err)
	}

	_, err = runKrkCapturingStdout(t, args...)
	if err == nil || !strings.Contains(err.Error(), "start again with an empty target") {
		t.Errorf("second copy error = %v, want advice to start with an empty target", err)
	}
	if err == nil || !strings.Contains(err.Error(), "do not empty the source") {
		t.Errorf("second copy error = %v, want a warning to keep the source", err)
	}
	long := migrateCmd().Long
	if !strings.Contains(long, "should be an empty database") || strings.Contains(long, "not preserved") {
		t.Errorf("help does not ask for an empty target:\n%s", long)
	}
}
