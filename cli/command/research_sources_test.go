package command

import (
	"net/http"
	"testing"
)

// --sources is sent as names: without the spaces around each and without the
// empty entries a stray comma leaves.
func TestResearchTrimsSources(t *testing.T) {
	for value, want := range map[string]string{
		"a, b":     `["a","b"]`,
		" a ,,b, ": `["a","b"]`,
		" , ":      `null`,
	} {
		t.Run(value, func(t *testing.T) {
			srv, apiURL := startCreateServer(t, http.StatusCreated, `{"id":"a_1"}`)

			if _, stderr, err := runKrkSplit("--api-url", apiURL, "--output", "quiet",
				"research", "OAuth 2.1 changes", "--sources", value); err != nil {
				t.Fatalf("krk research --sources %q: %v\n%s", value, err, stderr)
			}
			if got := string(srv.body["sources"]); got != want {
				t.Errorf("--sources %q sent %s, want %s", value, got, want)
			}
		})
	}
}
