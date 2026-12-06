package software

// childEnv will build the environment of a process the pack starts: an
// allow-list read from the server's environment, plus extra
// (docs/roadmap.md, Phase 47 step 4).
//
// Compile scaffolding only: it returns nil, and no launcher calls it yet.
func childEnv(map[string]string) []string {
	return nil
}
