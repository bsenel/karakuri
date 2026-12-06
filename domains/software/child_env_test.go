package software

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// docs/roadmap.md, Phase 47 step 4: what an agent wrote runs without the
// server's secrets.
//
// childEnv passes these, when set: PATH, HOME, TMPDIR, GOPATH, GOCACHE,
// GOMODCACHE, GOFLAGS, GOTOOLCHAIN, CGO_ENABLED. Everything else a child gets
// is named by its launcher in extra.
//
// The git launchers (salvage.go, pack_workspace.go) name these extras:
//   - GIT_TERMINAL_PROMPT=0: salvage's push fails instead of waiting for a
//     password on a terminal nobody watches (already set today).
//   - GIT_INDEX_FILE: salvage builds its commit in a temporary index (already
//     passed today).
//   - SSH_AUTH_SOCK: a push to an ssh origin authenticates through the agent.
//   - GIT_CONFIG_GLOBAL: where it is set, the file holding the credential
//     helper and the committer identity commit-tree needs.
//   - GH_CONFIG_DIR and GH_TOKEN: where the credential helper is
//     `gh auth git-credential`, it finds its login through these.
//   - GIT_AUTHOR_NAME, GIT_AUTHOR_EMAIL, GIT_COMMITTER_NAME,
//     GIT_COMMITTER_EMAIL and GIT_CONFIG_NOSYSTEM: where the operator sets
//     them, they are commit-tree's identity and which config git reads
//     (salvage_test.go's fixtures rely on them).

const (
	step4Sentinel  = "KARAKURI_SENTINEL_STEP4"
	step4JWTSecret = "KARAKURI_AUTH_JWT_SECRET" // #nosec G101 -- a variable name, not a credential
)

var childEnvAllowed = []string{
	"PATH", "HOME", "TMPDIR", "GOPATH", "GOCACHE", "GOMODCACHE", "GOFLAGS", "GOTOOLCHAIN", "CGO_ENABLED",
}

func setSentinels(t *testing.T) {
	t.Helper()
	t.Setenv(step4JWTSecret, "sentinel-step4")
	t.Setenv(step4Sentinel, "leak")
}

// wantNoSentinel never prints env: today it holds the server's real variables.
func wantNoSentinel(t *testing.T, launcher, env string) {
	t.Helper()
	for _, name := range []string{step4JWTSecret, step4Sentinel} {
		if strings.Contains(env, name+"=") {
			t.Errorf("%s: the child sees the server's %s", launcher, name)
		}
	}
}

func TestChildEnvPassesTheAllowListAndTheExtrasOnly(t *testing.T) {
	setSentinels(t)
	var want []string
	for _, name := range childEnvAllowed {
		value := "value-of-" + name
		t.Setenv(name, value)
		want = append(want, name+"="+value)
	}
	want = append(want, "NAMED_EXTRA=yes")
	got := childEnv(map[string]string{"NAMED_EXTRA": "yes"})
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("childEnv = %q, want %q", got, want)
	}
}

func TestChildEnvOmitsUnsetVariables(t *testing.T) {
	for _, name := range childEnvAllowed {
		t.Setenv(name, "x") // restores the variable after the test
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", "/bin")
	// Never nil: exec reads a nil Env as "inherit everything".
	if got := childEnv(nil); !slices.Equal(got, []string{"PATH=/bin"}) {
		t.Errorf("childEnv = %#v, want only PATH=/bin", got)
	}
}

func TestChildEnvExtraReplacesAnAllowedVariable(t *testing.T) {
	t.Setenv("HOME", "/server/home")
	var homes []string
	for _, e := range childEnv(map[string]string{"HOME": "/run/home"}) {
		if strings.HasPrefix(e, "HOME=") {
			homes = append(homes, e)
		}
	}
	if !slices.Equal(homes, []string{"HOME=/run/home"}) {
		t.Errorf("HOME entries = %q, want only the extra's", homes)
	}
}

// A variable a plan's action gives in params.env reaches its command.
func TestShellActionGetsTheEnvItsParamsGive(t *testing.T) {
	res, out := newTestShellEnv(t).run(t.Context(), environment.Action{
		CapabilityID: capability.CapabilityID("software.act.shell_exec"),
		Params:       map[string]any{"cmd": "env", "env": map[string]any{"STEP4_FROM_PARAMS": "yes"}},
	})
	if !res.Success || !strings.Contains(out, "STEP4_FROM_PARAMS=yes") {
		t.Errorf("the command did not get params.env: %s", res.Error)
	}
}

// run, not Act: the result keeps only the head of stdout, which could hide a
// leak.
func TestSentinelShellActionDoesNotSeeIt(t *testing.T) {
	setSentinels(t)
	res, out := newTestShellEnv(t).run(t.Context(), environment.Action{
		CapabilityID: capability.CapabilityID("software.act.shell_exec"),
		Params:       map[string]any{"cmd": "env"},
	})
	if !res.Success {
		t.Fatalf("env failed: %s", res.Error)
	}
	wantNoSentinel(t, "shell action", out)
	if !strings.Contains(out, "PATH=") {
		t.Error("shell action: the child has no PATH")
	}
}

// sentinelModule writes a module whose one test records that it ran, and
// records and fails when it sees a sentinel. Files, not only the exit status: a
// test that fails every run is not flaky, so the flaky verifier would succeed.
func sentinelModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFixtureFile(t, dir, "go.mod", "module step4fixture\n\ngo 1.22\n")
	writeFixtureFile(t, dir, "f.go", "package step4fixture\n\nfunc One() int { return 1 }\n")
	writeFixtureFile(t, dir, "f_test.go", `package step4fixture

import (
	"os"
	"testing"
)

func TestOne(t *testing.T) {
	if err := os.WriteFile("ran", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if One() != 1 {
		t.Fatal("one")
	}
	if os.Getenv("`+step4Sentinel+`") != "" || os.Getenv("`+step4JWTSecret+`") != "" {
		if err := os.WriteFile("leaked", nil, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Fatal("leaked")
	}
}
`)
	return dir
}

func wantRanWithoutSentinel(t *testing.T, launcher, dir string, res environment.ActionResult) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "ran")); err != nil {
		t.Fatalf("%s: the fixture's test did not run: %v (%s)", launcher, err, res.Error)
	}
	if _, err := os.Stat(filepath.Join(dir, "leaked")); err == nil {
		t.Errorf("%s: the child sees a sentinel of the server's", launcher)
	} else if !res.Success {
		t.Errorf("%s: failed: %s", launcher, res.Error)
	}
}

// A run that passes also proves PATH and the Go variables survive.
func TestSentinelShellActionRunsGoTestWithoutIt(t *testing.T) {
	setSentinels(t)
	dir := sentinelModule(t)
	res, _ := newShellEnv("software.env.shell", "", 2*time.Minute).run(t.Context(), environment.Action{
		CapabilityID: capability.CapabilityID("software.act.shell_exec"),
		Params:       map[string]any{"cmd": "go test -count=1 ./...", "workdir": dir},
	})
	wantRanWithoutSentinel(t, "shell go test", dir, res)
}

func sentinelVerifyEnv() *verifyEnv {
	return newVerifyEnv("software.env.verify", newShellEnv("software.env.verify", "", 2*time.Minute), nil)
}

func TestSentinelCoverageVerifierDoesNotSeeIt(t *testing.T) {
	setSentinels(t)
	dir := sentinelModule(t)
	res := actCoverage(t, sentinelVerifyEnv(), map[string]any{"packages": "./...", "workdir": dir})
	wantRanWithoutSentinel(t, "coverage verifier", dir, res)
}

func TestSentinelFlakyVerifierDoesNotSeeIt(t *testing.T) {
	setSentinels(t)
	dir := sentinelModule(t)
	res := actFlaky(t, sentinelVerifyEnv(), map[string]any{"packages": "./...", "workdir": dir, "runs": 2})
	wantRanWithoutSentinel(t, "flaky-test verifier", dir, res)
}

func TestSentinelCLIStartupVerifierDoesNotSeeIt(t *testing.T) {
	setSentinels(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "cli")
	script := "#!/bin/sh\n[ -z \"$" + step4Sentinel + "$" + step4JWTSecret + "\" ] || exit 7\n"
	if err := os.WriteFile(bin, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bin, 0o700); err != nil { // #nosec G302 -- the script must be executable
		t.Fatal(err)
	}
	res := actCLIStartup(t, map[string]any{"binary": "cli", "workdir": dir})
	if !res.Success {
		t.Errorf("CLI startup verifier: the child sees a sentinel (it exits 7 when it does): %s", res.Error)
	}
}

// gitPushExtras sets what a push may need, and returns the names.
func gitPushExtras(t *testing.T) []string {
	t.Helper()
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("SSH_AUTH_SOCK", "/tmp/step4.sock")
	t.Setenv("GH_CONFIG_DIR", "/tmp/step4-gh")
	t.Setenv("GH_TOKEN", "step4-placeholder")
	names := []string{"GIT_CONFIG_GLOBAL", "SSH_AUTH_SOCK", "GH_CONFIG_DIR", "GH_TOKEN"}
	for _, name := range []string{
		"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_CONFIG_NOSYSTEM",
	} {
		t.Setenv(name, "1")
		names = append(names, name)
	}
	return names
}

// A git alias starting with '!' runs a shell as git's child, so it prints the
// environment the launcher gave git.
func TestSentinelSalvageGitDoesNotSeeIt(t *testing.T) {
	setSentinels(t)
	names := gitPushExtras(t)
	out, err := gitOutput(t.Context(), t.TempDir(), []string{"GIT_INDEX_FILE=/tmp/step4-index"},
		"-c", "alias.printenv=!env", "printenv")
	if err != nil {
		t.Fatal(err)
	}
	wantNoSentinel(t, "salvage git", out)
	for _, name := range append(names, "PATH", "GIT_INDEX_FILE", "GIT_TERMINAL_PROMPT") {
		if !strings.Contains(out, name+"=") {
			t.Errorf("salvage git: %s did not reach git", name)
		}
	}
}

func TestSentinelWorkspaceGitDoesNotSeeIt(t *testing.T) {
	setSentinels(t)
	names := gitPushExtras(t)
	// Workspaces.git returns the output only on failure, hence the exit 1.
	err := (&Workspaces{repoRoot: t.TempDir()}).git(t.Context(), "-c", "alias.printenv=!env; exit 1", "printenv")
	if err == nil {
		t.Fatal("the alias exits 1")
	}
	out := err.Error()
	wantNoSentinel(t, "workspace git", out)
	for _, name := range append(names, "PATH") {
		if !strings.Contains(out, name+"=") {
			t.Errorf("workspace git: %s did not reach git", name)
		}
	}
}

// The rule, kept simple on purpose: every exec.Command or exec.CommandContext
// call in a non-test file of domains/software is assigned to a variable
// (`c := exec.Command...`), and the same function assigns `c.Env =
// childEnv(...)`, and assigns c.Env nothing else.
func TestEveryExecCommandUsesChildEnv(t *testing.T) {
	fset := token.NewFileSet()
	found := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		execName := ""
		for _, imp := range file.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p == "os/exec" {
				execName = "exec"
				if imp.Name != nil {
					execName = imp.Name.Name
				}
			}
		}
		if execName == "" {
			return nil
		}
		for _, decl := range file.Decls {
			for _, pos := range execCallsWithoutChildEnv(decl, execName, &found) {
				p := fset.Position(pos)
				t.Errorf("domains/software/%s:%d: the command's Env does not come from childEnv", p.Filename, p.Line)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found == 0 {
		t.Fatal("found no exec.Command call: the search is broken")
	}
}

// execCallsWithoutChildEnv returns the exec calls in decl that break the rule
// above, and counts every exec call it sees into found.
func execCallsWithoutChildEnv(decl ast.Decl, execName string, found *int) []token.Pos {
	var calls []token.Pos
	assignedTo := map[token.Pos]string{}
	fromHelper, other := map[string]bool{}, map[string]bool{}
	isExec := func(e ast.Expr) bool {
		call, ok := e.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || (sel.Sel.Name != "Command" && sel.Sel.Name != "CommandContext") {
			return false
		}
		x, ok := sel.X.(*ast.Ident)
		return ok && x.Name == execName
	}
	isHelper := func(e ast.Expr) bool {
		call, ok := e.(*ast.CallExpr)
		if !ok {
			return false
		}
		fun, ok := call.Fun.(*ast.Ident)
		return ok && fun.Name == "childEnv"
	}
	ast.Inspect(decl, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if isExec(n) {
				calls = append(calls, n.Pos())
				*found++
			}
		case *ast.AssignStmt:
			if len(n.Lhs) != len(n.Rhs) {
				return true
			}
			for i, lhs := range n.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && isExec(n.Rhs[i]) {
					assignedTo[n.Rhs[i].Pos()] = id.Name
				}
				sel, ok := lhs.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Env" {
					continue
				}
				if v, ok := sel.X.(*ast.Ident); ok {
					if isHelper(n.Rhs[i]) {
						fromHelper[v.Name] = true
					} else {
						other[v.Name] = true
					}
				}
			}
		}
		return true
	})
	var bad []token.Pos
	for _, pos := range calls {
		if v := assignedTo[pos]; v == "" || !fromHelper[v] || other[v] {
			bad = append(bad, pos)
		}
	}
	return bad
}
