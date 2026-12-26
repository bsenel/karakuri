package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad_DefaultQuotaReserveSettings(t *testing.T) {
	cfg, err := Load("default.yaml")
	if err != nil {
		t.Fatalf("Load default.yaml: %v", err)
	}
	r := cfg.Reconcile
	if r.QuotaReservePriority != 0 {
		t.Errorf("default.yaml reconcile.quota_reserve_priority = %d, want 0 (off)", r.QuotaReservePriority)
	}
	if r.QuotaProjectionMargin != 0.05 {
		t.Errorf("default.yaml reconcile.quota_projection_margin = %v, want 0.05", r.QuotaProjectionMargin)
	}
	if r.QuotaShortWindowMaxShare != 0.9 {
		t.Errorf("default.yaml reconcile.quota_short_window_max_share = %v, want 0.9", r.QuotaShortWindowMaxShare)
	}
}

func TestLoad_QuotaReserveSettingsParsed(t *testing.T) {
	r := loadYAML(t, "reconcile:\n  quota_reserve_priority: 30\n  quota_projection_margin: 0.2\n  quota_short_window_max_share: 0.8\n").Reconcile
	if r.QuotaReservePriority != 30 || r.QuotaProjectionMargin != 0.2 || r.QuotaShortWindowMaxShare != 0.8 {
		t.Errorf("parsed %d, %v, %v; want 30, 0.2, 0.8",
			r.QuotaReservePriority, r.QuotaProjectionMargin, r.QuotaShortWindowMaxShare)
	}
}

// The ends of each range are inside it, but for a margin of 1.
func TestLoad_QuotaReserveSettingsAtTheEndsOfTheirRanges(t *testing.T) {
	for _, body := range []string{
		"quota_projection_margin: 0", "quota_projection_margin: 0.99",
		"quota_short_window_max_share: 0", "quota_short_window_max_share: 1",
	} {
		loadYAML(t, "reconcile:\n  "+body+"\n")
	}
}

func TestLoad_QuotaReserveSettingsOutOfRangeAreRefused(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"quota_projection_margin", "-0.1"},
		{"quota_projection_margin", "1"},
		{"quota_projection_margin", "5"},
		{"quota_short_window_max_share", "-0.1"},
		{"quota_short_window_max_share", "1.1"},
		{"quota_short_window_max_share", "90"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv("GITHUB_TOKEN", "preexisting-token")
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte("reconcile:\n  "+tc.key+": "+tc.value+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			if err == nil {
				t.Fatalf("Load accepted reconcile.%s: %s", tc.key, tc.value)
			}
			if !strings.Contains(err.Error(), tc.key) {
				t.Errorf("error %q does not name %s", err, tc.key)
			}
		})
	}
}
