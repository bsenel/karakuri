package procenv

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// namedFromOperator are the variables a run needs from the operator's home and
// gets by name, each only when set on the server (Phase 47 step 8): where gh
// finds its login, where git finds its credential helper, and where Claude Code
// keeps its own login. The Go cache variables are not here; RunHome resolves
// them.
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
	cleanup = func() { _ = os.RemoveAll(home) }

	env = map[string]string{}
	for _, name := range namedFromOperator {
		if v, ok := os.LookupEnv(name); ok {
			env[name] = v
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
