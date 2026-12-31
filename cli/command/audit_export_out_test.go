package command

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An --out that cannot be written for want of a directory is refused before the
// server produces the export.
func TestAuditExportRefusesAMissingOutDirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write %s: %v", file, err)
	}
	cases := map[string]string{
		"missing":   filepath.Join(t.TempDir(), "none", "export.json"),
		"not a dir": filepath.Join(file, "export.json"),
	}
	for name, out := range cases {
		t.Run(name, func(t *testing.T) {
			srv, apiURL := startExportServer(t, http.StatusOK)

			_, _, err := runKrkSplit("--api-url", apiURL, "audit", "export",
				"--from", exportFrom, "--to", exportTo, "--out", out)
			if err == nil || !strings.Contains(err.Error(), "--out") {
				t.Errorf("error = %v, want one naming --out", err)
			}
			if srv.requests != 0 {
				t.Errorf("server saw %d requests, want none", srv.requests)
			}
		})
	}
}
