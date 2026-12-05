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

// An unreadable answer at any of krk auto's three steps names what was already
// created and where to look.
func TestAutoUnreadableAnswerNamesWhatWasCreated(t *testing.T) {
	for _, tc := range []struct {
		broken string
		want   []string
	}{
		{"/api/v1/twins", []string{"parse twin response", "krk twin list"}},
		{"/api/v1/objectives", []string{"parse objective response", "twin tw_1 was created", "krk objective list"}},
		{"/api/v1/loops", []string{"parse loop response", "twin tw_1 and objective obj_1 were created", "krk objective list"}},
	} {
		t.Run(tc.broken, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == tc.broken:
					_, _ = io.WriteString(w, "<html>hello</html>")
				case r.URL.Path == "/api/v1/twins":
					_, _ = io.WriteString(w, `{"id":"tw_1"}`)
				default:
					_, _ = io.WriteString(w, `{"id":"obj_1"}`)
				}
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

			_, err := runKrkCapturingStdout(t, "--api-url", apiURL, "auto")
			if err == nil {
				t.Fatal("krk auto succeeded, want an error")
			}
			for _, want := range append(tc.want, "could not be read", "--api-url") {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}
