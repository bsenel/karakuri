package procenv

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// removeBound is how long removeHome keeps trying while something still writes
// into the directory; removePoll is the pause between tries.
const (
	removeBound = 2 * time.Second
	removePoll  = 20 * time.Millisecond
)

// removeHome removes the run's home, trying again until it is gone or
// removeBound is up: a process the run left behind can create a file while the
// tree is being walked, which makes one RemoveAll fail with "directory not
// empty". A removal that still fails is logged, never dropped silently.
func removeHome(home string) {
	deadline := time.Now().Add(removeBound)
	for {
		err := os.RemoveAll(home)
		if _, statErr := os.Stat(home); err == nil && os.IsNotExist(statErr) {
			return
		}
		if !time.Now().Before(deadline) {
			slog.Warn("run home not removed", "home", home, "error", err)
			return
		}
		time.Sleep(removePoll)
	}
}

// namedFromOperator are the variables a run needs from the operator's home and
// gets by name, each only when set on the server (Phase 47 step 8): where gh
// finds its login, where git finds its credential helper, and where Claude Code
// keeps its own login. Each has a default from the server's home
// (loginDirVars) for a deployment that names none of them. The Go cache
// variables are not here; RunHome resolves them.
var namedFromOperator = []string{"GH_CONFIG_DIR", "GIT_CONFIG_GLOBAL", "CLAUDE_CONFIG_DIR"}

// goEnvNames are the variables a Go build keeps its caches in, in the order
// `go env` prints them.
var goEnvNames = []string{"GOCACHE", "GOMODCACHE", "GOPATH"}

// RunHome makes the HOME of one run: a directory under the temp area, never
// inside a worktree, that the returned cleanup removes. It returns extra with
// what the run is given on top of the allow-list: HOME replacing the server's,
// KARAKURI_CREDENTIALS pointing inside it so that a `krk` the run starts finds
// no session, the operator's gh, git and Claude Code configuration by name, and
// explicit GOCACHE, GOMODCACHE and GOPATH so that builds do not land in the
// directory removed after the run. A value the caller put in extra for a named
// variable wins; HOME and KARAKURI_CREDENTIALS are always the run's own.
//
// Pass the result to Allow (or a launcher's childEnv) and call cleanup when the
// process has ended, on error too.
func RunHome(ctx context.Context, extra map[string]string) (env map[string]string, cleanup func(), err error) {
	home, err := os.MkdirTemp("", "karakuri-run-home-") // 0o700, tighter than the 0o750 the rule allows
	if err != nil {
		return nil, nil, fmt.Errorf("create the run's home: %w", err)
	}
	cleanup = func() { removeHome(home) }
	if err := switchGoTelemetryOff(home); err != nil {
		cleanup()
		return nil, nil, err
	}

	env = loginDirVars()
	for _, name := range namedFromOperator {
		if v, ok := os.LookupEnv(name); ok {
			env[name] = v
		}
	}
	// gh reads no keyring in a run whose HOME is new and has no session bus, so
	// it logs in through GH_TOKEN, named for the run; the server holds the
	// token as GITHUB_TOKEN when config filled it from `gh auth token`.
	if _, ok := env["GH_TOKEN"]; !ok {
		if v, ok := os.LookupEnv("GH_TOKEN"); ok && v != "" {
			env["GH_TOKEN"] = v
		} else if v := os.Getenv("GITHUB_TOKEN"); v != "" {
			env["GH_TOKEN"] = v
		}
	}
	for name, value := range goCacheVars(ctx) {
		env[name] = value
	}
	for name, value := range extra {
		env[name] = value
	}
	env["HOME"] = home
	env["KARAKURI_CREDENTIALS"] = filepath.Join(home, ".config", "karakuri", "credentials.json")
	return env, cleanup, nil
}

// switchGoTelemetryOff writes the Go command's telemetry mode file into the
// run's home. A `go` the run starts hands its counters to a child that outlives
// the run's process group and writes under $HOME/.config/go/telemetry after
// the home was removed, which brought the directory back (observed on Phase 47
// step 8, TestRunHomeCodingAgentHasNoOperatorSession). In mode "off" nothing is
// written. The file is "<mode> <date>", as golang.org/x/telemetry writes it.
func switchGoTelemetryOff(home string) error {
	dir := filepath.Join(home, ".config", "go", "telemetry")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create the run's go telemetry directory: %w", err)
	}
	mode := "off " + time.Now().UTC().Format("2006-01-02")
	if err := os.WriteFile(filepath.Join(dir, "mode"), []byte(mode), 0o600); err != nil {
		return fmt.Errorf("switch the run's go telemetry off: %w", err)
	}
	return nil
}

// loginDirVars gives CLAUDE_CONFIG_DIR, GH_CONFIG_DIR and GIT_CONFIG_GLOBAL
// what the server's own claude, gh and git read their logins and credential
// helper from, for a deployment that sets none of them: ~/.claude,
// $XDG_CONFIG_HOME/gh or ~/.config/gh, and git's global file. It runs before
// HOME is replaced, and passes only a path that exists as the kind it must be.
// A variable the server sets is passed by namedFromOperator and wins over these
// defaults.
func loginDirVars() map[string]string {
	out := map[string]string{}
	home, err := os.UserHomeDir()
	if err != nil {
		return out
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	for name, dir := range map[string]string{
		"CLAUDE_CONFIG_DIR": filepath.Join(home, ".claude"),
		"GH_CONFIG_DIR":     filepath.Join(xdg, "gh"),
	} {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			out[name] = dir
		}
	}
	if file := gitGlobalConfig(home, xdg); file != "" {
		out["GIT_CONFIG_GLOBAL"] = file
	}
	return out
}

// gitGlobalConfig is the file git reads as its global configuration in a HOME
// that is not the run's: ~/.gitconfig, or $XDG_CONFIG_HOME/git/config when that
// is the only one. Git reads both when both exist, but GIT_CONFIG_GLOBAL names
// one file; ~/.gitconfig is the one git reads last, so its values are the ones
// that win, and it is where `git config --global` writes. It returns "" when
// neither is a regular file.
func gitGlobalConfig(home, xdg string) string {
	for _, file := range []string{filepath.Join(home, ".gitconfig"), filepath.Join(xdg, "git", "config")} {
		if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() { // #nosec G703 -- the server's own HOME and XDG_CONFIG_HOME, set by the operator; only stat'd, never opened
			return file
		}
	}
	return ""
}

// goCacheVars gives GOCACHE, GOMODCACHE and GOPATH the values the server's own
// go command resolves: the variable where it is set, `go env` otherwise. It
// returns what it could resolve; a server without a go binary has no build to
// protect.
func goCacheVars(ctx context.Context) map[string]string {
	out := map[string]string{}
	missing := false
	for _, name := range goEnvNames {
		if v, ok := os.LookupEnv(name); ok {
			out[name] = v
		} else {
			missing = true
		}
	}
	if !missing {
		return out
	}
	printed, err := exec.CommandContext(ctx, "go", append([]string{"env"}, goEnvNames...)...).Output() // #nosec G204 -- fixed arguments, no shell
	if err != nil {
		return out
	}
	lines := strings.Split(strings.TrimRight(string(printed), "\n"), "\n")
	if len(lines) != len(goEnvNames) {
		return out
	}
	for i, name := range goEnvNames {
		if _, set := out[name]; !set && lines[i] != "" {
			out[name] = lines[i]
		}
	}
	return out
}
