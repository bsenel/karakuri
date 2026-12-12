package config

import "testing"

func TestLoad_DefaultClaudeModel(t *testing.T) {
	t.Setenv("KARAKURI_PROVIDERS_CLAUDE_MODEL", "")
	cfg, err := Load("default.yaml")
	if err != nil {
		t.Fatalf("Load default.yaml: %v", err)
	}
	if cfg.Providers.ClaudeModel != "claude-sonnet-4-6" {
		t.Errorf("default.yaml providers.claude_model = %q, want claude-sonnet-4-6", cfg.Providers.ClaudeModel)
	}
}

func TestLoad_ClaudeModelEnvOverride(t *testing.T) {
	t.Setenv("KARAKURI_PROVIDERS_CLAUDE_MODEL", "claude-next")
	cfg, err := Load("default.yaml")
	if err != nil {
		t.Fatalf("Load default.yaml: %v", err)
	}
	if cfg.Providers.ClaudeModel != "claude-next" {
		t.Errorf("ClaudeModel = %q, want claude-next from the environment", cfg.Providers.ClaudeModel)
	}
}
