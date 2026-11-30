package config

import (
	"testing"
	"time"
)

func TestLoad_GatewayCallTimeoutParsed(t *testing.T) {
	cfg := loadYAML(t, "gateway:\n  call_timeout_seconds: 7200\n")
	if got := cfg.Gateway.CallTimeout(); got != 2*time.Hour {
		t.Errorf("CallTimeout = %s, want 2h", got)
	}
}

func TestLoad_GatewayCallTimeoutDefaultsToAnHour(t *testing.T) {
	for name, body := range map[string]string{
		"absent":   "server:\n  addr: \":8080\"\n",
		"zero":     "gateway:\n  call_timeout_seconds: 0\n",
		"negative": "gateway:\n  call_timeout_seconds: -5\n",
	} {
		t.Run(name, func(t *testing.T) {
			cfg := loadYAML(t, body)
			if cfg.Gateway.CallTimeoutSeconds != 3600 {
				t.Errorf("CallTimeoutSeconds = %d, want 3600", cfg.Gateway.CallTimeoutSeconds)
			}
			if got := cfg.Gateway.CallTimeout(); got != time.Hour {
				t.Errorf("CallTimeout = %s, want 1h", got)
			}
		})
	}
}

func TestGatewayConfig_UnsetCallTimeoutIsTheDefault(t *testing.T) {
	if got := (GatewayConfig{}).CallTimeout(); got != time.Hour {
		t.Errorf("CallTimeout of a zero config = %s, want 1h", got)
	}
}

func TestLoad_DefaultYAMLGatewayCallTimeoutIsAnHour(t *testing.T) {
	cfg, err := Load("default.yaml")
	if err != nil {
		t.Fatalf("Load default.yaml: %v", err)
	}
	if cfg.Gateway.CallTimeoutSeconds != 3600 {
		t.Errorf("default.yaml gateway.call_timeout_seconds = %d, want 3600", cfg.Gateway.CallTimeoutSeconds)
	}
}
