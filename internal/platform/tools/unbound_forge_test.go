package tools

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/config"
)

// captureWarnings swaps the default logger for one the test can read until the
// test ends. warnings returns the WARN lines, all returns everything logged.
func captureWarnings(t *testing.T) (warnings func() []string, all func() string) {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	warnings = func() []string {
		t.Helper()
		var out []string
		for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			if line == "" {
				continue
			}
			var rec struct {
				Level string `json:"level"`
			}
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				t.Fatalf("log line %q: %v", line, err)
			}
			if rec.Level == slog.LevelWarn.String() {
				out = append(out, line)
			}
		}
		return out
	}
	return warnings, buf.String
}

// A start that cannot reach the forge says so, naming the instance and never a
// token (EB-011). The instance is built either way. The options are what config
// hands the registry: a `*_env` reference is resolved into the bare key at load
// time, so an unset variable leaves the bare key empty or absent.
func TestGitHubInstanceWithoutATokenWarns(t *testing.T) {
	const secret = "ghp_secret_value_never_logged"
	cases := []struct {
		name    string
		options map[string]any
		warns   int
	}{
		{"empty token", map[string]any{"token": "", "repo": "acme/api"}, 1},
		{"no token option", map[string]any{"repo": "acme/api"}, 1},
		{"token_env that resolved to nothing", map[string]any{"token_env": "UNSET_GITHUB_TOKEN", "repo": "acme/api"}, 1},
		{"token set", map[string]any{"token": secret, "repo": "acme/api"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			warnings, all := captureWarnings(t)
			r := NewRegistryFromConfig(config.ToolsConfig{VersionControl: config.SlotConfig{
				Default: "acme-forge",
				Instances: map[string]config.InstanceConfig{
					"acme-forge": {Type: "github", Options: c.options},
				},
			}})

			if a, ok := r.VC.Resolve("acme-forge"); !ok || a.Name() != "github" {
				t.Errorf("the github instance was not built: ok=%t adapter=%v", ok, a)
			}
			got := warnings()
			if len(got) != c.warns {
				t.Fatalf("logged %d WARN lines, want %d: %q", len(got), c.warns, got)
			}
			if c.warns == 1 && !strings.Contains(got[0], "acme-forge") {
				t.Errorf("WARN %q does not name the instance", got[0])
			}
			if strings.Contains(all(), secret) {
				t.Errorf("a token value was logged: %q", all())
			}
		})
	}
}

// With several instances, only the one without a token is warned about, and the
// other's token stays out of the log.
func TestOnlyTheTokenlessGitHubInstanceIsWarnedAbout(t *testing.T) {
	const secret = "ghp_secret_value_never_logged"
	warnings, all := captureWarnings(t)
	NewRegistryFromConfig(config.ToolsConfig{VersionControl: config.SlotConfig{
		Default: "tokened-forge",
		Instances: map[string]config.InstanceConfig{
			"tokened-forge":   {Type: "github", Options: map[string]any{"token": secret, "repo": "acme/api"}},
			"tokenless-forge": {Type: "github", Options: map[string]any{"token": "", "repo": "acme/web"}},
		},
	}})

	got := warnings()
	if len(got) != 1 {
		t.Fatalf("logged %d WARN lines, want 1: %q", len(got), got)
	}
	if !strings.Contains(got[0], "tokenless-forge") || strings.Contains(got[0], "tokened-forge") {
		t.Errorf("WARN %q does not name the tokenless instance alone", got[0])
	}
	if strings.Contains(all(), secret) {
		t.Errorf("a token value was logged: %q", all())
	}
}

// An instance may take its tokens only from `tenants:`. A tenant's calls reach
// the forge through it, so the WARN says the instance has no token of its own
// and does not say the forge cannot be reached (EB-011).
func TestGitHubInstanceWithOnlyTenantTokensWarnsAboutItsOwn(t *testing.T) {
	const secret = "ghp_tenant_secret_never_logged"
	warnings, all := captureWarnings(t)
	NewRegistryFromConfig(config.ToolsConfig{VersionControl: config.SlotConfig{
		Default: "acme-forge",
		Instances: map[string]config.InstanceConfig{
			"acme-forge": {Type: "github", Options: map[string]any{
				"repo":    "acme/api",
				"tenants": map[string]any{"acme": map[string]any{"token": secret}},
			}},
		},
	}})

	got := warnings()
	if len(got) != 1 {
		t.Fatalf("logged %d WARN lines, want 1: %q", len(got), got)
	}
	if !strings.Contains(got[0], "acme-forge") {
		t.Errorf("WARN %q does not name the instance", got[0])
	}
	if !strings.Contains(got[0], "no token of its own") {
		t.Errorf("WARN %q does not say the instance has no token of its own", got[0])
	}
	if strings.Contains(got[0], "cannot be reached") {
		t.Errorf("WARN %q says the forge cannot be reached, but a tenant's call can", got[0])
	}
	if strings.Contains(all(), secret) {
		t.Errorf("a token value was logged: %q", all())
	}
}
