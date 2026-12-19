//go:build unix

package cliagent

import (
	"context"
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
)

// docs/roadmap.md, Phase 47 step 8: the coding agent's process gets a HOME of
// its own, created for the run and removed after it. What the agent legitimately
// needs from the operator's home is passed by name: GH_CONFIG_DIR,
// GIT_CONFIG_GLOBAL, CLAUDE_CONFIG_DIR and the Go cache variables, the last with
// explicit values.
//
// What was read about which variable each tool honours is in the pull request.

var (
	krkOnce sync.Once
	krkDir  string
	krkErr  string
)

// krkBinaryDir builds the real krk once for the package. It is built under the
// real HOME, so call it before a test points HOME elsewhere.
func krkBinaryDir(t *testing.T) string {
	t.Helper()
	krkOnce.Do(func() {
		dir, err := os.MkdirTemp("", "krk-step8-")
		if err != nil {
			krkErr = err.Error()
			return
		}
		out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "krk"), "github.com/bsenel/karakuri/cmd/krk").CombinedOutput() // #nosec G204 -- fixed arguments
		if err != nil {
			krkErr = err.Error() + "\n" + string(out)
			return
		}
		krkDir = dir
	})
	if krkErr != "" {
		t.Fatalf("build krk: %s", krkErr)
	}
	return krkDir
}

// unset removes name from this process's environment for the test.
func unset(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

func goEnv(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE", "GOPATH").Output()
	if err != nil {
		t.Fatalf("go env: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 3 {
		t.Fatalf("go env printed %q", out)
	}
	return lines
}

type runHome struct {
	serverHome string
	out        string // outside every HOME; what the stub agent wrote
	seen       func() []string
	worktree   string
	agent      string // path of the stub CLI
}

func (r *runHome) read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.out, name)) // #nosec G304 -- a file the stub wrote into this test's temp dir
	if err != nil {
		t.Fatalf("the stub agent did not write %s: %v", name, err)
	}
	return string(b)
}

func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o700); err != nil { // #nosec G302 -- the script must be executable
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newRunHome builds the fixtures of step 8's acceptance and points this
// process at them: a server HOME holding a session for a test server that
// records authenticated requests, a gh stub that succeeds only where it can
// read $GH_CONFIG_DIR/hosts.yml, a bare repository reachable only through a
// rewrite in the GIT_CONFIG_GLOBAL file, and a stub agent that probes all of it.
func newRunHome(t *testing.T) *runHome {
	t.Helper()
	bin := krkBinaryDir(t)

	var mu sync.Mutex
	var authed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			mu.Lock()
			authed = append(authed, r.Method+" "+r.URL.Path)
			mu.Unlock()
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
	writeFile(t, creds, string(session))

	// The operator's gh login and git configuration live outside HOME, as they
	// do when GH_CONFIG_DIR and GIT_CONFIG_GLOBAL are set on the server.
	fixtures := t.TempDir()
	ghDir := filepath.Join(fixtures, "gh")
	if err := os.MkdirAll(ghDir, 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(ghDir, "hosts.yml"), "github.com:\n  user: step8\n")
	stubs := filepath.Join(fixtures, "stubs")
	if err := os.MkdirAll(stubs, 0o750); err != nil {
		t.Fatal(err)
	}
	writeScript(t, filepath.Join(stubs, "gh"),
		"[ -r \"$GH_CONFIG_DIR/hosts.yml\" ] || { echo 'You are not logged into any GitHub hosts' >&2; exit 1; }\necho 'Logged in to github.com'\n")

	remote := filepath.Join(fixtures, "remote.git")
	repo := filepath.Join(fixtures, "repo")
	gitConfig := filepath.Join(fixtures, "gitconfig")
	// The remote's URL is a name only this file rewrites, so a git that does not
	// read it cannot reach the remote; the helper line is the credential helper.
	writeFile(t, gitConfig, "[url \""+remote+"\"]\n\tinsteadOf = step8-origin:repo\n[credential]\n\thelper = !echo username=step8\n")

	t.Setenv("HOME", serverHome)
	unset(t, "XDG_CONFIG_HOME")
	t.Setenv("KARAKURI_CREDENTIALS", creds)
	t.Setenv("GH_CONFIG_DIR", ghDir)
	t.Setenv("GIT_CONFIG_GLOBAL", gitConfig)
	t.Setenv("PATH", stubs+string(os.PathListSeparator)+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// The server leaves the Go variables unset, as it does when go resolves
	// them from its own HOME.
	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		unset(t, name)
	}

	for _, args := range [][]string{
		{"init", "-q", "--bare", remote},
		{"init", "-q", "-b", "main", repo},
		{"-C", repo, "-c", "user.name=s", "-c", "user.email=s@example.invalid", "commit", "-q", "--allow-empty", "-m", "first"},
		{"-C", repo, "remote", "add", "origin", "step8-origin:repo"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil { // #nosec G204 -- fixed arguments
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	out := t.TempDir()
	probe := filepath.Join(fixtures, "probe.sh")
	writeFile(t, probe, strings.Join([]string{
		"printf '%s' \"$HOME\" > " + filepath.Join(out, "home"),
		"printf '%s' \"$KARAKURI_CREDENTIALS\" > " + filepath.Join(out, "creds"),
		"krk --api-url " + apiURL + " checkpoint list > " + filepath.Join(out, "output") + " 2>&1",
		"env > " + filepath.Join(out, "env"),
		"gh auth status > " + filepath.Join(out, "gh") + " 2>&1; echo $? > " + filepath.Join(out, "gh.code"),
		"git push --dry-run origin main > " + filepath.Join(out, "push") + " 2>&1; echo $? > " + filepath.Join(out, "push.code"),
		"go env GOCACHE GOMODCACHE GOPATH > " + filepath.Join(out, "goenv"),
		"",
	}, "\n"))
	agent := filepath.Join(fixtures, "agent")
	writeScript(t, agent, "sh "+probe+"\n")

	return &runHome{
		serverHome: serverHome, out: out, worktree: repo, agent: agent,
		seen: func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), authed...) },
	}
}

func (r *runHome) delegate(t *testing.T, newAdapter func(bin string) CLIAgentAdapter, extra map[string]string) {
	t.Helper()
	if _, err := newAdapter(r.agent).Delegate(context.Background(), DelegateInput{Prompt: "p", WorktreePath: r.worktree, Env: extra}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
}

var allAdapters = map[string]func(string) CLIAgentAdapter{
	"claude_code": func(b string) CLIAgentAdapter { return NewClaudeCode(b) },
	"cursor":      func(b string) CLIAgentAdapter { return NewCursorCLI(b) },
	"gemini":      func(b string) CLIAgentAdapter { return NewGeminiCLI(b) },
	"copilot":     func(b string) CLIAgentAdapter { return NewCopilotCLI(b) },
}

func envLine(env, name string) (string, bool) {
	for _, line := range strings.Split(env, "\n") {
		if v, ok := strings.CutPrefix(line, name+"="); ok {
			return v, true
		}
	}
	return "", false
}

func TestRunHomeCodingAgentHasNoOperatorSession(t *testing.T) {
	for name, newAdapter := range allAdapters {
		t.Run(name, func(t *testing.T) {
			r := newRunHome(t)
			r.delegate(t, newAdapter, nil)
			home, creds := r.read(t, "home"), r.read(t, "creds")
			if home == "" || home == r.serverHome {
				t.Errorf("the agent's HOME is %q, the server's own", home)
			}
			if rel, err := filepath.Rel(home, creds); home == "" || creds == "" || err != nil || strings.HasPrefix(rel, "..") {
				t.Errorf("KARAKURI_CREDENTIALS = %q, want a path inside the agent's HOME %q", creds, home)
			}
			if output := r.read(t, "output"); !strings.Contains(output, "not logged in") {
				t.Errorf("krk checkpoint list said %q, want \"not logged in\"", output)
			}
			if got := r.seen(); len(got) != 0 {
				t.Errorf("the test server recorded authenticated requests %q: the agent used the operator's session", got)
			}
			if home != "" && home != r.serverHome {
				if _, err := os.Stat(home); !os.IsNotExist(err) {
					t.Errorf("the run's HOME %q still exists after the run (stat error %v); left: %s", home, err, leftover(home))
				}
			}
		})
	}
}

// leftover lists what is still under dir, for a failure message.
func leftover(dir string) string {
	var paths []string
	_ = filepath.WalkDir(dir, func(p string, _ os.DirEntry, _ error) error {
		paths = append(paths, p)
		return nil
	})
	return strings.Join(paths, " ")
}

// The run's HOME is removed after the run even when the agent fails.
func TestRunHomeIsRemovedWhenTheCodingAgentFails(t *testing.T) {
	r := newRunHome(t)
	writeScript(t, r.agent, "sh "+filepath.Join(filepath.Dir(r.agent), "probe.sh")+"\nexit 1\n")
	out, err := NewClaudeCode(r.agent).Delegate(context.Background(), DelegateInput{Prompt: "p", WorktreePath: r.worktree})
	if err == nil && out.ExitCode == 0 {
		t.Fatal("the agent exits 1")
	}
	home := r.read(t, "home")
	if home == "" || home == r.serverHome {
		t.Fatalf("the agent's HOME is %q, the server's own", home)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("the run's HOME %q still exists after a failed run (stat error %v)", home, err)
	}
}

// GH_CONFIG_DIR and GIT_CONFIG_GLOBAL reach the agent by name, so gh keeps its
// login and git keeps its configuration without the operator's HOME.
func TestRunHomeCodingAgentKeepsGhLoginAndGitPush(t *testing.T) {
	for name, newAdapter := range allAdapters {
		t.Run(name, func(t *testing.T) {
			r := newRunHome(t)
			wantGh, wantGit := os.Getenv("GH_CONFIG_DIR"), os.Getenv("GIT_CONFIG_GLOBAL")
			r.delegate(t, newAdapter, nil)
			env := r.read(t, "env")
			if v, _ := envLine(env, "GH_CONFIG_DIR"); v != wantGh {
				t.Errorf("GH_CONFIG_DIR in the agent = %q, want %q", v, wantGh)
			}
			if v, _ := envLine(env, "GIT_CONFIG_GLOBAL"); v != wantGit {
				t.Errorf("GIT_CONFIG_GLOBAL in the agent = %q, want %q", v, wantGit)
			}
			if code := strings.TrimSpace(r.read(t, "gh.code")); code != "0" {
				t.Errorf("gh auth status exited %s: %s", code, r.read(t, "gh"))
			}
			if code := strings.TrimSpace(r.read(t, "push.code")); code != "0" {
				t.Errorf("git push --dry-run exited %s: %s", code, r.read(t, "push"))
			}
		})
	}
}

// Claude Code keeps its own login under CLAUDE_CONFIG_DIR, which the agent's
// new HOME no longer holds.
func TestRunHomeClaudeConfigDirReachesTheClaudeAgent(t *testing.T) {
	r := newRunHome(t)
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	r.delegate(t, allAdapters["claude_code"], nil)
	if v, _ := envLine(r.read(t, "env"), "CLAUDE_CONFIG_DIR"); v != dir {
		t.Errorf("CLAUDE_CONFIG_DIR in the agent = %q, want %q", v, dir)
	}
}

// Without a keyring and without a token in hosts.yml, gh logs in only through
// GH_TOKEN. The server holds the token as GITHUB_TOKEN (config fills it from
// `gh auth token` at startup), so the run is given GH_TOKEN by name, through the
// Claude Code launcher too. The value is never printed here.
func TestRunHomeClaudeAgentGhWorksThroughGHTokenWithoutKeyring(t *testing.T) {
	r := newRunHome(t)
	t.Setenv("GITHUB_TOKEN", "step8-token-value")
	unset(t, "GH_TOKEN")
	ghStub := filepath.Join(filepath.Dir(r.agent), "stubs", "gh")
	writeScript(t, ghStub, "[ -n \"$GH_TOKEN\" ] || { echo 'no token and no keyring' >&2; exit 1; }\necho 'Logged in to github.com'\n")
	r.delegate(t, allAdapters["claude_code"], nil)
	if code := strings.TrimSpace(r.read(t, "gh.code")); code != "0" {
		t.Errorf("gh auth status exited %s without GH_TOKEN reaching the run: %s", code, r.read(t, "gh"))
	}
}

// The Go cache variables are given explicit values, so a build does not land in
// the run's throw-away HOME.
func TestRunHomeGoCacheVariablesAreExplicitForTheCodingAgent(t *testing.T) {
	r := newRunHome(t)
	want := strings.Join(goEnv(t), "\n") + "\n" // what go resolves from the server's own environment
	r.delegate(t, allAdapters["claude_code"], nil)
	got := r.read(t, "goenv")
	if got != want {
		t.Errorf("go env in the agent = %q, want the server's %q", got, want)
	}
	home := r.read(t, "home")
	for _, line := range strings.Split(strings.TrimSpace(got), "\n") {
		if home != "" && strings.HasPrefix(line, home) {
			t.Errorf("%q lies in the run's HOME %q: a build would land in a directory removed after the run", line, home)
		}
	}
	env := r.read(t, "env")
	for _, name := range []string{"GOCACHE", "GOMODCACHE", "GOPATH"} {
		if _, ok := envLine(env, name); !ok {
			t.Errorf("%s is not set in the agent's environment", name)
		}
	}
}
