package software

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// pinGoEnv gives the test process the Go cache variables the real go command
// would use, so a Go build in a child works whatever HOME the test sets.
func pinGoEnv(t *testing.T) {
	t.Helper()
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE", "GOPATH").Output()
	if err != nil {
		t.Fatalf("go env: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 3 {
		t.Fatalf("go env printed %q", out)
	}
	for i, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		t.Setenv(name, lines[i])
	}
}

// unsetGoEnv leaves the Go cache variables unset, as they are in CI, until the
// test ends.
func unsetGoEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		t.Setenv(name, "") // so that the variable is restored
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
}

// A run's HOME asks `go env` for the cache variables the server does not have
// set. That call is not one of the review's runs, so the recording go shims
// must not log it.
func TestPostReviewGoShimsRecordOnlyTheRuns(t *testing.T) {
	t.Run("recordGo", func(t *testing.T) {
		unsetGoEnv(t)
		p := newRunsPR(t, libChange)
		p.posted(t, p.post(t, ""))
		runs := p.goRuns(t)
		if len(runs) == 0 {
			t.Fatal("no go command was recorded")
		}
		for _, args := range runs {
			if strings.HasPrefix(args, "env") {
				t.Errorf("recorded go %s, which is not a run of the review", args)
			}
		}
	})
	t.Run("recordGoWhere", func(t *testing.T) {
		unsetGoEnv(t)
		p := newReviewPack(t)
		p.mustReview(t, passCall("obj-review", 1, "post-review"), nil)
		runs := p.runs(t)
		if len(runs) == 0 {
			t.Fatal("no go command was recorded")
		}
		for _, r := range runs {
			if strings.HasPrefix(r.args, "env") {
				t.Errorf("recorded go %s, which is not a run of the review", r.args)
			}
		}
	})
}
