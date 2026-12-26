package config

import (
	"testing"
	"time"
)

func TestLoad_ReasonTimeoutParsed(t *testing.T) {
	cfg := loadYAML(t, "loop:\n  reason_timeout_seconds: 90\n")
	if got := cfg.Loop.ReasonTimeout(); got != 90*time.Second {
		t.Errorf("ReasonTimeout = %s, want 1m30s", got)
	}
}

func TestLoad_ReasonTimeoutDefaultsToHalfAnHour(t *testing.T) {
	for name, body := range map[string]string{
		"absent":   "server:\n  addr: \":8080\"\n",
		"zero":     "loop:\n  reason_timeout_seconds: 0\n",
		"negative": "loop:\n  reason_timeout_seconds: -5\n",
	} {
		t.Run(name, func(t *testing.T) {
			cfg := loadYAML(t, body)
			if cfg.Loop.ReasonTimeoutSeconds != 1800 {
				t.Errorf("ReasonTimeoutSeconds = %d, want 1800", cfg.Loop.ReasonTimeoutSeconds)
			}
			if got := cfg.Loop.ReasonTimeout(); got != 30*time.Minute {
				t.Errorf("ReasonTimeout = %s, want 30m", got)
			}
		})
	}
}

func TestLoopConfig_UnsetReasonTimeoutIsTheDefault(t *testing.T) {
	if got := (LoopConfig{}).ReasonTimeout(); got != 30*time.Minute {
		t.Errorf("ReasonTimeout of a zero config = %s, want 30m", got)
	}
}

func TestLoad_DefaultYAMLReasonTimeoutIsHalfAnHour(t *testing.T) {
	cfg, err := Load("default.yaml")
	if err != nil {
		t.Fatalf("Load default.yaml: %v", err)
	}
	if cfg.Loop.ReasonTimeoutSeconds != 1800 {
		t.Errorf("default.yaml loop.reason_timeout_seconds = %d, want 1800", cfg.Loop.ReasonTimeoutSeconds)
	}
}
