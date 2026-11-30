package gateway

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Phase 39 step 4, slice S3: git.WorktreeManager leaves the core's wiring.
// The acceptance reads "no package under cmd, internal/api, internal/core or
// internal/feature imports the worktree manager". The worktree manager is the
// only thing those trees take from internal/platform/git (server.go and
// handler/health.go, both for git.WorktreeManager), so the check is on the
// import itself: a later need for something else in that package would bring
// the worktree manager back within reach, and is a decision to make in the
// open, not by a quiet import.

var noWorktreeImportTrees = []string{"cmd", "internal/api", "internal/core", "internal/feature"}

const worktreeManagerPkg = "github.com/bsenel/karakuri/internal/platform/git"

func TestTheCoreImportsNoWorktreeManager(t *testing.T) {
	root := moduleRoot(t)
	fset := token.NewFileSet()
	for _, tree := range noWorktreeImportTrees {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			for _, imp := range f.Imports {
				if p, _ := strconv.Unquote(imp.Path.Value); p == worktreeManagerPkg {
					t.Errorf("%s:%d imports %s; the core's wiring holds no worktree manager, the software pack keeps its own worktrees",
						rel, fset.Position(imp.Pos()).Line, worktreeManagerPkg)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", tree, err)
		}
	}
}
