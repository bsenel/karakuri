package command

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/cli/client"
)

// The server ignores a --since it cannot parse, so krk refuses it before
// sending: unfiltered rows must not read as filtered ones.
func TestAuditRefusesASinceTheServerWouldIgnore(t *testing.T) {
	var requests int
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		sent = r.URL.Query().Get("since")
		_, _ = io.WriteString(w, `[]`)
	}))
	t.Cleanup(srv.Close)
	apiURL := srv.URL + "/api/v1"
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(apiURL, client.Session{
		AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	t.Cleanup(func() { api = nil })

	for _, bad := range []string{"24h", "2026-10-01", "2026-10-01T00:00:00"} {
		_, _, err := runKrkSplit("--api-url", apiURL, "audit", "--since", bad)
		want := `--since "` + bad + `" is not an RFC3339 timestamp; give a date, a time and a zone`
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "krk audit --since 2026-10-01T00:00:00Z") {
			t.Errorf("--since %s: err %v, want it to contain %q and an example", bad, err, want)
		}
	}
	if requests != 0 {
		t.Errorf("a bad --since reached the server %d times", requests)
	}

	const good = "2026-10-01T00:00:00+03:00"
	if _, _, err := runKrkSplit("--api-url", apiURL, "audit", "--since", good); err != nil {
		t.Fatalf("krk audit --since %s: %v", good, err)
	}
	if sent != good {
		t.Errorf("server got since=%q, want %q", sent, good)
	}
}
