package config

// HealthDetails are the sections of the health response that report
// configuration.
func (c *Config) HealthDetails() map[string]any {
	return map[string]any{"git": map[string]any{"repo_path": c.Git.RepoPath}}
}
