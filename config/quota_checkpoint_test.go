package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad_DefaultQuotaCheckpointAfterIsADay(t *testing.T) {
	cfg, err := Load("default.yaml")
	if err != nil {
		t.Fatalf("Load default.yaml: %v", err)
	}
	got := cfg.Reconcile.QuotaCheckpointAfter
	if d, err := time.ParseDuration(got); err != nil || d != 24*time.Hour {
		t.Errorf("default.yaml reconcile.quota_checkpoint_after = %q, want 24h", got)
	}
}

func TestLoad_NegativeQuotaCheckpointAfterIsRefused(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "preexisting-token")
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("reconcile:\n  quota_checkpoint_after: -1h\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("Load accepted reconcile.quota_checkpoint_after: -1h")
	}
	if !strings.Contains(err.Error(), "quota_checkpoint_after") {
		t.Errorf("error %q does not name quota_checkpoint_after", err)
	}
}
