package config

import "testing"

func TestLoad_DefaultMaxParallelActionsIsOne(t *testing.T) {
	cfg, err := Load("default.yaml")
	if err != nil {
		t.Fatalf("Load default.yaml: %v", err)
	}
	if cfg.Loop.MaxParallelActions != 1 {
		t.Errorf("default.yaml loop.max_parallel_actions = %d, want 1", cfg.Loop.MaxParallelActions)
	}
}

func TestLoad_MaxParallelActionsParsed(t *testing.T) {
	if got := loadYAML(t, "loop:\n  max_parallel_actions: 3\n").Loop.MaxParallelActions; got != 3 {
		t.Errorf("MaxParallelActions = %d, want 3", got)
	}
}
