package procenv

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A process of the run that is still writing into the run's HOME while the
// cleanup removes it must not leave the HOME behind: the cleanup retries until
// the directory is gone.
func TestRunHomeCleanupRemovesTheHomeWhileAChildStillWrites(t *testing.T) {
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	home := env["HOME"]
	dir := filepath.Join(home, ".config", "go", "telemetry")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	stop := time.Now().Add(300 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; time.Now().Before(stop); i++ {
			// Writes into the existing directory only, like a late log line.
			_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d", i)), []byte("x"), 0o600)
		}
	}()
	cleanup()
	<-done
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("the run's HOME %q still exists once cleanup returned (stat error %v)", home, err)
		_ = filepath.WalkDir(home, func(p string, _ os.DirEntry, _ error) error {
			t.Logf("left: %s", p)
			return nil
		})
		_ = os.RemoveAll(home)
	}
}

// The Go command's telemetry is off in the run's home, so no process of the
// run writes there after the home is removed.
func TestRunHomeSwitchesGoTelemetryOff(t *testing.T) {
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	mode, err := os.ReadFile(filepath.Join(env["HOME"], ".config", "go", "telemetry", "mode"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(mode), "off ") {
		t.Errorf("go telemetry mode file = %q, want \"off <date>\"", mode)
	}
}

// A removal that fails is reported, not swallowed.
func TestRunHomeCleanupReportsARemovalThatFailed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes read-only directories")
	}
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	home := env["HOME"]
	locked := filepath.Join(home, "locked")
	if err := os.MkdirAll(locked, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(locked, 0o750)
		_ = os.RemoveAll(home)
	})
	cleanup()
	if !strings.Contains(logs.String(), "run home") || !strings.Contains(logs.String(), home) {
		t.Errorf("a failed removal of %q was not reported; log: %q", home, logs.String())
	}
}

// pinGoCaches sets the Go cache variables, so RunHome runs no `go env` while
// HOME is a test's temporary directory: a `go` started there writes Go
// telemetry under $HOME/.config/go/telemetry from a child that can outlive
// the call, and t.TempDir's cleanup then fails with "directory not empty"
// (seen in CI on TestRunHomeKeepsTheServersClaudeAndGhLogins and
// TestRunHomeExplicitLoginDirectoriesWin).
func pinGoCaches(t *testing.T) {
	t.Helper()
	cache := t.TempDir()
	for _, name := range goEnvNames {
		t.Setenv(name, filepath.Join(cache, name))
	}
}

// serverHomeWithLogins makes a server HOME that holds Claude Code's and gh's
// configuration directories, and clears the variables that would name them.
func serverHomeWithLogins(t *testing.T) string {
	t.Helper()
	serverHome := t.TempDir()
	for _, dir := range []string{".claude", filepath.Join(".config", "gh")} {
		if err := os.MkdirAll(filepath.Join(serverHome, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", serverHome)
	unsetLoginVars(t)
	pinGoCaches(t)
	return serverHome
}

// unsetLoginVars removes the variables that name a login directory; t.Setenv
// registers the restore, os.Unsetenv makes them truly unset.
func unsetLoginVars(t *testing.T) {
	t.Helper()
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "GH_CONFIG_DIR", "GIT_CONFIG_GLOBAL", "XDG_CONFIG_HOME"} {
		t.Setenv(name, "")
		_ = os.Unsetenv(name)
	}
}

// A deployment whose logins live in the operator's home sets neither
// CLAUDE_CONFIG_DIR nor GH_CONFIG_DIR; the run still gets them, from the
// server's home, while its own HOME is a new directory.
func TestRunHomeKeepsTheServersClaudeAndGhLogins(t *testing.T) {
	serverHome := serverHomeWithLogins(t)
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	if got, want := env["CLAUDE_CONFIG_DIR"], filepath.Join(serverHome, ".claude"); got != want {
		t.Errorf("CLAUDE_CONFIG_DIR = %q, want %q", got, want)
	}
	if got, want := env["GH_CONFIG_DIR"], filepath.Join(serverHome, ".config", "gh"); got != want {
		t.Errorf("GH_CONFIG_DIR = %q, want %q", got, want)
	}
	if env["HOME"] == serverHome || env["HOME"] == "" {
		t.Errorf("HOME = %q, want the run's own directory, not the server's %q", env["HOME"], serverHome)
	}
}

func TestRunHomeGhLoginFollowsXDGConfigHome(t *testing.T) {
	serverHomeWithLogins(t)
	xdg := t.TempDir()
	if err := os.MkdirAll(filepath.Join(xdg, "gh"), 0o750); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", xdg)
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	if got, want := env["GH_CONFIG_DIR"], filepath.Join(xdg, "gh"); got != want {
		t.Errorf("GH_CONFIG_DIR = %q, want %q", got, want)
	}
}

// A directory that does not exist is not passed: the variable would point gh
// and Claude Code at nothing.
func TestRunHomeSkipsLoginDirectoriesThatDoNotExist(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	unsetLoginVars(t)
	pinGoCaches(t)
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "GH_CONFIG_DIR"} {
		if v, ok := env[name]; ok {
			t.Errorf("%s = %q passed although the directory does not exist", name, v)
		}
	}
}

// gh without a keyring logs in through GH_TOKEN: the run gets it by name, from
// GITHUB_TOKEN when the server has no GH_TOKEN, and GH_TOKEN wins when both are set.
func TestRunHomeNamesGHTokenForTheRun(t *testing.T) {
	cases := []struct {
		name, ghToken, githubToken, want string
		wantSet                          bool
	}{
		{"from GITHUB_TOKEN", "", "from-github-token", "from-github-token", true},
		{"GH_TOKEN wins", "from-gh-token", "from-github-token", "from-gh-token", true},
		{"neither set", "", "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			serverHomeWithLogins(t)
			t.Setenv("GH_TOKEN", c.ghToken)
			t.Setenv("GITHUB_TOKEN", c.githubToken)
			if c.ghToken == "" {
				_ = os.Unsetenv("GH_TOKEN")
			}
			if c.githubToken == "" {
				_ = os.Unsetenv("GITHUB_TOKEN")
			}
			env, cleanup, err := RunHome(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(cleanup)
			got, ok := env["GH_TOKEN"]
			if ok != c.wantSet || got != c.want {
				t.Errorf("GH_TOKEN passed = %v, matches expectation = %v (value not printed)", ok, got == c.want)
			}
		})
	}
}

// A value the server sets explicitly wins over the default from its home.
func TestRunHomeExplicitLoginDirectoriesWin(t *testing.T) {
	serverHomeWithLogins(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "/explicit/claude")
	t.Setenv("GH_CONFIG_DIR", "/explicit/gh")
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	if env["CLAUDE_CONFIG_DIR"] != "/explicit/claude" || env["GH_CONFIG_DIR"] != "/explicit/gh" {
		t.Errorf("explicit values lost: CLAUDE_CONFIG_DIR=%q GH_CONFIG_DIR=%q", env["CLAUDE_CONFIG_DIR"], env["GH_CONFIG_DIR"])
	}
}

// gitConfigHome makes a server HOME holding the git configuration files named
// in files (relative paths), with the variables that would name them cleared
// and the Go caches pinned.
func gitConfigHome(t *testing.T, files ...string) string {
	t.Helper()
	serverHome := t.TempDir()
	for _, file := range files {
		path := filepath.Join(serverHome, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("[user]\n\tname = example\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", serverHome)
	unsetLoginVars(t)
	pinGoCaches(t)
	return serverHome
}

// A deployment that sets no GIT_CONFIG_GLOBAL still gives the run the server's
// global git file, so `git push` keeps the server's credential helper while
// the run's HOME is a new directory.
func TestRunHomeGitGlobalConfigDefaultsToTheServersFile(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		want  string // relative to the server's HOME; "" means not passed
	}{
		{"home gitconfig", []string{".gitconfig"}, ".gitconfig"},
		{"xdg config only", []string{filepath.Join(".config", "git", "config")}, filepath.Join(".config", "git", "config")},
		{"both, home gitconfig wins", []string{".gitconfig", filepath.Join(".config", "git", "config")}, ".gitconfig"},
		{"neither", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			serverHome := gitConfigHome(t, c.files...)
			env, cleanup, err := RunHome(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(cleanup)
			got, ok := env["GIT_CONFIG_GLOBAL"]
			if c.want == "" {
				if ok {
					t.Errorf("GIT_CONFIG_GLOBAL = %q passed although no global git file exists", got)
				}
				return
			}
			if want := filepath.Join(serverHome, c.want); got != want {
				t.Errorf("GIT_CONFIG_GLOBAL = %q, want %q", got, want)
			}
		})
	}
}

func TestRunHomeGitGlobalConfigFollowsXDGConfigHome(t *testing.T) {
	gitConfigHome(t)
	xdg := t.TempDir()
	file := filepath.Join(xdg, "git", "config")
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", xdg)
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	if got := env["GIT_CONFIG_GLOBAL"]; got != file {
		t.Errorf("GIT_CONFIG_GLOBAL = %q, want %q", got, file)
	}
}

// A directory where git expects a file is not passed: git would fail to read it.
func TestRunHomeGitGlobalConfigSkipsADirectory(t *testing.T) {
	serverHome := gitConfigHome(t)
	if err := os.Mkdir(filepath.Join(serverHome, ".gitconfig"), 0o750); err != nil {
		t.Fatal(err)
	}
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	if got, ok := env["GIT_CONFIG_GLOBAL"]; ok {
		t.Errorf("GIT_CONFIG_GLOBAL = %q passed for a directory", got)
	}
}

// A GIT_CONFIG_GLOBAL the server sets wins over the default from its home.
func TestRunHomeExplicitGitGlobalConfigWins(t *testing.T) {
	gitConfigHome(t, ".gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", "/explicit/gitconfig")
	env, cleanup, err := RunHome(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	if got := env["GIT_CONFIG_GLOBAL"]; got != "/explicit/gitconfig" {
		t.Errorf("GIT_CONFIG_GLOBAL = %q, want the explicit /explicit/gitconfig", got)
	}
}
