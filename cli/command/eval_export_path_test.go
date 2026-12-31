package command

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/cli/client"
)

func TestEvalCalibrateRefusesAnExportItCannotWriteBeforeJudging(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "plain")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ export, want string }{
		"missing directory":   {filepath.Join(dir, "nodir", "golden.json"), "does not exist"},
		"parent is a file":    {filepath.Join(file, "golden.json"), "is not a directory"},
		"path is a directory": {dir, "is a directory"},
	} {
		t.Run(name, func(t *testing.T) {
			s, apiURL := startEvalServer(t)
			_, _, err := runKrkSplit("--api-url", apiURL, "eval", "calibrate", "--export", tc.export)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want one saying %q", err, tc.want)
			}
			if s.path != "" {
				t.Errorf("sent %s %s, want no request", s.method, s.path)
			}
		})
	}
}

func TestEvalCalibrateLeavesAnExistingExportWhenTheServerRefuses(t *testing.T) {
	export := filepath.Join(t.TempDir(), "golden.json")
	if err := os.WriteFile(export, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "judge unavailable", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	apiURL := srv.URL + "/api/v1"
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(apiURL, client.Session{AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { api = nil })

	if _, _, err := runKrkSplit("--api-url", apiURL, "eval", "calibrate", "--export", export); err == nil {
		t.Fatal("want the server's refusal")
	}
	if got, err := os.ReadFile(export); err != nil || string(got) != "kept" {
		t.Errorf("export = %q, %v; want it unchanged", got, err)
	}
}
