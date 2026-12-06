package software

import (
	"maps"
	"os"

	"github.com/bsenel/karakuri/internal/platform/procenv"
)

// childEnv builds the environment of a process the pack starts: procenv's
// allow-list read from the server's environment, plus extra, which the launcher
// names (docs/roadmap.md, Phase 47 step 4). Every exec.Command in this package
// takes its Env from here; a test searches for one that does not.
func childEnv(extra map[string]string) []string {
	return procenv.Allow(extra)
}

// gitPassthrough are the server's variables the pack's own git commands also
// get, each only when set, so that they keep committing and pushing.
var gitPassthrough = []string{
	"SSH_AUTH_SOCK",     // a push to an ssh origin authenticates through the agent
	"GIT_SSH_COMMAND",   // the operator's choice of ssh key or options for that push
	"GIT_CONFIG_GLOBAL", // where set, the file holding the credential helper and identity
	"GH_CONFIG_DIR",     // where `gh auth git-credential` finds its login
	"GH_TOKEN",          // that helper's login when it is a token
	"GITHUB_TOKEN",      // the same, under the name the server's config fills from `gh auth token`
	// commit-tree's identity, where the operator set it by environment.
	"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL",
	"GIT_CONFIG_NOSYSTEM", // which config git reads
}

// gitExtras is childEnv's extra for a git command: the gitPassthrough variables
// that are set, then own, the launcher's own.
func gitExtras(own map[string]string) map[string]string {
	extra := map[string]string{}
	for _, name := range gitPassthrough {
		if v, ok := os.LookupEnv(name); ok {
			extra[name] = v
		}
	}
	maps.Copy(extra, own)
	return extra
}
