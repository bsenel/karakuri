package integration_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/app"
)

// Phase 53 step 4: the three quota reserve settings in the config file reach the
// reconcile service BootstrapServer builds. reflect reads them because the
// service shows its configuration to nobody.
func TestBootstrapHandsTheQuotaReserveSettingsToReconcile(t *testing.T) {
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
  quota_reserve_priority: 30
  quota_projection_margin: 0.2
  quota_short_window_max_share: 0.8
`, filepath.Join(dir, "karakuri.db"), dir, strings.Repeat("integration-test-signing-key", 2))

	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	b, err := app.BootstrapServer(path)
	if err != nil {
		t.Fatalf("BootstrapServer: %v", err)
	}
	t.Cleanup(b.Close)

	cfg := reflect.ValueOf(b.App.Reconcile).Elem().FieldByName("cfg")
	if !cfg.IsValid() {
		t.Fatal("reconcile.Service has no cfg field")
	}
	if got := cfg.FieldByName("QuotaReservePriority").Int(); got != 30 {
		t.Errorf("QuotaReservePriority = %d, want 30", got)
	}
	if got := cfg.FieldByName("QuotaProjectionMargin").Float(); got != 0.2 {
		t.Errorf("QuotaProjectionMargin = %v, want 0.2", got)
	}
	if got := cfg.FieldByName("QuotaShortWindowMaxShare").Float(); got != 0.8 {
		t.Errorf("QuotaShortWindowMaxShare = %v, want 0.8", got)
	}
}
