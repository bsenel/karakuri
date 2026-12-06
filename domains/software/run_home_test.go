//go:build unix

package software

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// docs/roadmap.md, Phase 47 step 8: a process the pack starts gets a HOME of
// its own, created for the run and removed after it, so the `krk` session in
// the server user's home is not picked up by default.
//
// Every launcher below is given the same probe: a shell script that records the
// child's HOME and KARAKURI_CREDENTIALS and runs the real `krk checkpoint list`
// against a test server. The server's HOME holds a valid-looking session for
// that test server, so a child that resolves the operator's session sends an
// authenticated request, which the test server records.

var (
	krkOnce sync.Once
	krkDir  string
	krkErr  error
)

// krkBinaryDir builds the real krk once for the package and returns the
// directory holding it. It is built under the real HOME, so call it before a
// test points HOME elsewhere.
func krkBinaryDir(t *testing.T) string {
	t.Helper()
	krkOnce.Do(func() {
		dir, err := os.MkdirTemp("", "krk-step8-")
		if err != nil {
			krkErr = err
			return
		}
		out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "krk"), "github.com/bsenel/karakuri/cmd/krk").CombinedOutput() // #nosec G204 -- fixed arguments
		if err != nil {
			krkErr = &buildError{err: err, out: string(out)}
			return
		}
		krkDir = dir
	})
	if krkErr != nil {
		t.Fatalf("build krk: %v", krkErr)
	}
	return krkDir
}

type buildError struct {
	err error
	out string
}

func (e *buildError) Error() string { return e.err.Error() + "\n" + e.out }

// runHomeProbe is one launcher's fixture: what the child wrote, and what the
// test server saw.
type runHomeProbe struct {
	serverHome string
	out        string // directory the probe writes into, outside every HOME
	script     string // the probe script's path
	seen       *authedRequests
}

type authedRequests struct {
	mu   sync.Mutex
	list []string
}

func (a *authedRequests) add(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.list = append(a.list, s)
}

func (a *authedRequests) all() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.list...)
}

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

// newRunHomeProbe puts a session for a test server in a fake server HOME,
// points this process at it, and writes the probe script. krk is built first.
func newRunHomeProbe(t *testing.T) *runHomeProbe {
	t.Helper()
	bin := krkBinaryDir(t)
	pinGoEnv(t)

	seen := &authedRequests{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			seen.add(r.Method + " " + r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	}))
	t.Cleanup(srv.Close)
	apiURL := srv.URL + "/api/v1"

	serverHome := t.TempDir()
	creds := filepath.Join(serverHome, ".config", "karakuri", "credentials.json")
	if err := os.MkdirAll(filepath.Dir(creds), 0o750); err != nil {
		t.Fatal(err)
	}
	session, err := json.Marshal(map[string]any{"sessions": map[string]any{apiURL: map[string]any{
		"access_token":  "step8-operator-access",
		"refresh_token": "step8-operator-refresh",
		"expires_at":    time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(creds, session, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", serverHome)
	t.Setenv("XDG_CONFIG_HOME", "")
	if err := os.Unsetenv("XDG_CONFIG_HOME"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KARAKURI_CREDENTIALS", creds)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := t.TempDir()
	script := filepath.Join(t.TempDir(), "probe.sh")
	body := "printf '%s' \"$HOME\" > " + filepath.Join(out, "home") + "\n" +
		"printf '%s' \"$KARAKURI_CREDENTIALS\" > " + filepath.Join(out, "creds") + "\n" +
		"krk --api-url " + apiURL + " checkpoint list > " + filepath.Join(out, "output") + " 2>&1; true\n"
	if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return &runHomeProbe{serverHome: serverHome, out: out, script: script, seen: seen}
}

func (p *runHomeProbe) read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(p.out, name)) // #nosec G304 -- a file the probe wrote into this test's temp dir
	if err != nil {
		t.Fatalf("the probe did not run: %v", err)
	}
	return string(b)
}

// wantNoOperatorSession is the acceptance of step 8 for one launcher.
func (p *runHomeProbe) wantNoOperatorSession(t *testing.T, launcher string) {
	t.Helper()
	home := p.read(t, "home")
	creds := p.read(t, "creds")
	if home == "" || home == p.serverHome {
		t.Errorf("%s: the child's HOME is %q, the server's own", launcher, home)
	}
	if rel, err := filepath.Rel(home, creds); home == "" || err != nil || strings.HasPrefix(rel, "..") || creds == "" {
		t.Errorf("%s: KARAKURI_CREDENTIALS = %q, want a path inside the child's HOME %q", launcher, creds, home)
	}
	if output := p.read(t, "output"); !strings.Contains(output, "not logged in") {
		t.Errorf("%s: krk checkpoint list said %q, want \"not logged in\"", launcher, output)
	}
	if got := p.seen.all(); len(got) != 0 {
		t.Errorf("%s: the test server recorded authenticated requests %q: the child used the operator's session", launcher, got)
	}
	if home != "" && home != p.serverHome {
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Errorf("%s: the run's HOME %q still exists after the run (stat error %v)", launcher, home, err)
		}
	}
}

// goProbeModule is a module whose one test runs the probe script, for the
// launchers that run `go test`.
func goProbeModule(t *testing.T, p *runHomeProbe) string {
	t.Helper()
	dir := t.TempDir()
	writeFixtureFile(t, dir, "go.mod", "module step8fixture\n\ngo 1.22\n")
	writeFixtureFile(t, dir, "f.go", "package step8fixture\n\nfunc One() int { return 1 }\n")
	writeFixtureFile(t, dir, "f_test.go", `package step8fixture

import (
	"os/exec"
	"testing"
)

func TestOne(t *testing.T) {
	if One() != 1 {
		t.Fatal("one")
	}
	_ = exec.Command("sh", "`+p.script+`").Run()
}
`)
	return dir
}

func shellAction(params map[string]any) environment.Action {
	return environment.Action{CapabilityID: capability.CapabilityID("software.act.shell_exec"), Params: params}
}

func TestRunHomeShellActionHasNoOperatorSession(t *testing.T) {
	p := newRunHomeProbe(t)
	res, _ := newTestShellEnv(t).run(t.Context(), shellAction(map[string]any{"cmd": "sh " + p.script}))
	if !res.Success {
		t.Fatalf("the probe failed: %s", res.Error)
	}
	p.wantNoOperatorSession(t, "shell action")
}

func TestRunHomeCoverageVerifierHasNoOperatorSession(t *testing.T) {
	p := newRunHomeProbe(t)
	dir := goProbeModule(t, p)
	res := actCoverage(t, sentinelVerifyEnv(), map[string]any{"packages": "./...", "workdir": dir})
	if !res.Success {
		t.Fatalf("the verifier failed: %s", res.Error)
	}
	p.wantNoOperatorSession(t, "coverage verifier")
}

func TestRunHomeFlakyVerifierHasNoOperatorSession(t *testing.T) {
	p := newRunHomeProbe(t)
	dir := goProbeModule(t, p)
	res := actFlaky(t, sentinelVerifyEnv(), map[string]any{"packages": "./...", "workdir": dir, "runs": 2})
	if !res.Success {
		t.Fatalf("the verifier failed: %s", res.Error)
	}
	p.wantNoOperatorSession(t, "flaky-test verifier")
}

func TestRunHomeCLIStartupVerifierHasNoOperatorSession(t *testing.T) {
	p := newRunHomeProbe(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "cli")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nsh "+p.script+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bin, 0o700); err != nil { // #nosec G302 -- the script must be executable
		t.Fatal(err)
	}
	res := actCLIStartup(t, map[string]any{"binary": "cli", "workdir": dir})
	if !res.Success {
		t.Fatalf("the verifier failed: %s", res.Error)
	}
	p.wantNoOperatorSession(t, "CLI startup verifier")
}

// A git alias starting with '!' runs a shell as git's child, so it runs the
// probe with the environment the launcher gave git.
func TestRunHomeSalvageGitHasNoOperatorSession(t *testing.T) {
	p := newRunHomeProbe(t)
	if _, err := gitOutput(t.Context(), t.TempDir(), nil, "-c", "alias.probe=!sh "+p.script, "probe"); err != nil {
		t.Fatal(err)
	}
	p.wantNoOperatorSession(t, "salvage git")
}

// Workspaces.git returns the output only on failure, hence the exit 1, which
// also makes this the failing-child case of the HOME's removal.
func TestRunHomeWorkspaceGitHasNoOperatorSessionAndIsRemovedAfterAFailure(t *testing.T) {
	p := newRunHomeProbe(t)
	err := (&Workspaces{repoRoot: t.TempDir()}).git(t.Context(), "-c", "alias.probe=!sh "+p.script+"; exit 1", "probe")
	if err == nil {
		t.Fatal("the alias exits 1")
	}
	p.wantNoOperatorSession(t, "workspace git")
}

// The run's HOME is removed after the run even when the child fails.
func TestRunHomeIsRemovedWhenTheShellCommandFails(t *testing.T) {
	p := newRunHomeProbe(t)
	res, _ := newTestShellEnv(t).run(t.Context(), shellAction(map[string]any{"cmd": "sh " + p.script + "; exit 3"}))
	if res.Success {
		t.Fatal("the command exits 3")
	}
	p.wantNoOperatorSession(t, "failing shell action")
}

// The Go cache variables are given explicit values, so a build does not land
// in the run's throw-away HOME.
func TestRunHomeGoCacheVariablesAreExplicit(t *testing.T) {
	p := newRunHomeProbe(t)
	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	// What go resolves from the server's own environment.
	want, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE", "GOPATH").Output()
	if err != nil {
		t.Fatal(err)
	}
	cmd := "printf '%s' \"$HOME\" > " + filepath.Join(p.out, "home") + "; go env GOCACHE GOMODCACHE GOPATH > " + filepath.Join(p.out, "goenv")
	res, _ := newTestShellEnv(t).run(t.Context(), shellAction(map[string]any{"cmd": cmd}))
	if !res.Success {
		t.Fatalf("the command failed: %s", res.Error)
	}
	home := p.read(t, "home")
	got := p.read(t, "goenv")
	if got != string(want) {
		t.Errorf("go env in the child = %q, want the server's %q", got, want)
	}
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		if home != "" && strings.HasPrefix(line, home) {
			t.Errorf("%q lies in the run's HOME %q: a build would land in a directory removed after the run", line, home)
		}
	}
}
