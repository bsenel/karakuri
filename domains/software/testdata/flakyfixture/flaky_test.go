// Package flakyfixture is the module the flaky-test verifier's test runs over
// and over: one test fails exactly one run in three, the other always passes.
//
// The flaky test is deterministic. It counts its runs in a file in TMPDIR,
// which the outer test sets with t.Setenv to its own t.TempDir(), and fails on
// the second of every three. TMPDIR because a verifier's child gets only an
// allow-list of the server's variables (Phase 47 step 4), and TMPDIR is on it.
package flakyfixture

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestFailsOneRunInThree(t *testing.T) {
	path := filepath.Join(os.TempDir(), "karakuri-flakyfixture-counter")
	n := 0
	b, err := os.ReadFile(path) // #nosec G304 -- a fixed name in the TMPDIR the outer test chose
	switch {
	case err == nil:
		n, err = strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			t.Fatalf("counter file %s holds %q, not a run count", path, b)
		}
	case !errors.Is(err, fs.ErrNotExist):
		t.Fatalf("read counter file: %v", err)
	}
	n++
	if err := os.WriteFile(path, []byte(strconv.Itoa(n)), 0o600); err != nil {
		t.Fatalf("write counter file: %v", err)
	}
	if n%3 == 2 {
		t.Fatalf("run %d: the second of every three runs fails", n)
	}
}

func TestAlwaysPasses(t *testing.T) {}
