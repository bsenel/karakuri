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

// Phase 53 step 6: a quota checkpoint carries an expiry whether or not
// checkpoint_ttl is set, so the tick sweeps when either can give one. reflect
// reads the sweeper because the service shows it to nobody.
func TestTheSweeperIsWiredForQuotaCheckpoints(t *testing.T) {
	for _, tc := range []struct {
		name, reconcile string
		wired           bool
	}{
		{"quota checkpoint on, no checkpoint_ttl", "  quota_checkpoint_after: 24h\n", true},
		{"both off", "  quota_checkpoint_after: 0s\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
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
%s`, filepath.Join(dir, "karakuri.db"), dir, strings.Repeat("integration-test-signing-key", 2), tc.reconcile)

			path := filepath.Join(dir, "config.yaml")
			if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
				t.Fatalf("write config: %v", err)
			}
			b, err := app.BootstrapServer(path)
			if err != nil {
				t.Fatalf("BootstrapServer: %v", err)
			}
			t.Cleanup(b.Close)

			sweeper := reflect.ValueOf(b.App.Reconcile).Elem().FieldByName("sweeper")
			if !sweeper.IsValid() {
				t.Fatal("reconcile.Service has no sweeper field")
			}
			if got := !sweeper.IsNil(); got != tc.wired {
				t.Errorf("sweeper wired = %v, want %v", got, tc.wired)
			}
		})
	}
}
