package integration_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/app"
)

// Phase 47 step 2: /metrics needs a scrape token. Both tests go through
// BootstrapServer with a configuration file, so they pin what the shipped
// server does and not how it wires the check.

const (
	scrapeTokenVar = "KARAKURI_TEST_SCRAPE_TOKEN"
	scrapeToken    = "integration-test-scrape-token"
)

// bootstrapWithPrometheus starts the server from a configuration that enables
// the Prometheus exporter. scrapeSetting is the exporter's scrape_token_env
// line, or empty to leave the setting out.
func bootstrapWithPrometheus(t *testing.T, scrapeSetting string) (*app.Bootstrap, error) {
	t.Helper()
	dir := t.TempDir()
	// Nothing in the caller's environment may redirect the database, and a set
	// GitHub token keeps Load from shelling out to gh.
	t.Setenv("KARAKURI_DATABASE_DRIVER", "")
	t.Setenv("KARAKURI_DATABASE_DSN", "")
	t.Setenv("GITHUB_TOKEN", "preexisting-token")
	t.Setenv("KARAKURI_TEST_ADMIN_PASSWORD", testAdminPassword)

	yaml := fmt.Sprintf(`database:
  driver: sqlite
  dsn: %q
git:
  repo_path: %q
auth:
  jwt:
    keys:
      - id: test
        algorithm: HS256
        active: true
        secret: %q
  bootstrap:
    password_env: KARAKURI_TEST_ADMIN_PASSWORD
reconcile:
  enabled: false
observability:
  exporters:
    - name: prometheus
      enabled: true
%s
`, filepath.Join(dir, "karakuri.db"), dir, strings.Repeat("integration-test-signing-key", 2), scrapeSetting)

	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	b, err := app.BootstrapServer(path)
	if err == nil {
		t.Cleanup(b.Close)
	}
	return b, err
}

func TestMetricsRequiresTheScrapeToken(t *testing.T) {
	t.Setenv(scrapeTokenVar, scrapeToken)
	b, err := bootstrapWithPrometheus(t, "      scrape_token_env: "+scrapeTokenVar)
	if err != nil {
		t.Fatalf("BootstrapServer: %v", err)
	}
	srv := httptest.NewServer(b.App.Router)
	t.Cleanup(srv.Close)

	for _, tt := range []struct {
		name          string
		authorization string
		want          int
	}{
		{"no token", "", http.StatusUnauthorized},
		{"wrong token", "Bearer wrong", http.StatusUnauthorized},
		{"correct token", "Bearer " + scrapeToken, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, srv.URL+"/metrics", nil)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			if tt.authorization != "" {
				req.Header.Set("Authorization", tt.authorization)
			}
			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Fatalf("GET /metrics: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tt.want {
				t.Errorf("GET /metrics = %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}

// A public scrape endpoint is not a default: without a token the server refuses
// to start, as it does without a signing key, and names the setting.
func TestBootstrapRefusesPrometheusWithoutAScrapeToken(t *testing.T) {
	for _, tt := range []struct {
		name    string
		setting string
	}{
		{"setting absent", ""},
		{"named variable is empty", "      scrape_token_env: " + scrapeTokenVar},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(scrapeTokenVar, "")
			_, err := bootstrapWithPrometheus(t, tt.setting)
			if err == nil {
				t.Fatal("BootstrapServer started with the Prometheus exporter enabled and no scrape token")
			}
			if !strings.Contains(err.Error(), "scrape_token_env") {
				t.Errorf("error does not name scrape_token_env: %v", err)
			}
		})
	}
}
