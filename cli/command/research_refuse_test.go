package command

import (
	"net/http"
	"strings"
	"testing"
)

// A blank topic or a --depth outside quick|standard|deep is refused before
// any request reaches the API.
func TestResearchRefusesABlankTopicOrUnknownDepth(t *testing.T) {
	cases := map[string]struct {
		args []string
		want string
	}{
		"empty topic":  {[]string{"research", ""}, "the topic is empty"},
		"spaces topic": {[]string{"research", "   "}, "the topic is empty"},
		"unknown depth": {[]string{"research", "OAuth 2.1 changes", "--depth", "thorough"},
			`invalid --depth "thorough": use quick, standard or deep`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv, apiURL := startCreateServer(t, http.StatusCreated, `{"id":"a_1"}`)

			stdout, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)...)

			if err == nil {
				t.Fatalf("krk %q exited zero; stdout %q", tc.args, stdout)
			}
			if seen := err.Error() + stderr; !strings.Contains(seen, tc.want) {
				t.Errorf("the user saw %q, want %q", seen, tc.want)
			}
			if srv.calls != 0 {
				t.Errorf("krk %q sent %d requests, want none", tc.args, srv.calls)
			}
		})
	}
}

// Each real depth, and an empty one the server already accepts, still sends
// one request carrying it.
func TestResearchSendsEachDepth(t *testing.T) {
	for _, depth := range []string{"", "quick", "standard", "deep"} {
		t.Run("depth="+depth, func(t *testing.T) {
			srv, apiURL := startCreateServer(t, http.StatusCreated, `{"id":"a_1"}`)

			if _, stderr, err := runKrkSplit("--api-url", apiURL, "--output", "quiet",
				"research", "OAuth 2.1 changes", "--depth", depth); err != nil {
				t.Fatalf("krk research --depth %q: %v\n%s", depth, err, stderr)
			}
			if srv.calls != 1 || srv.path != "/api/v1/research" {
				t.Fatalf("server got %d requests, last %s; want one POST /api/v1/research", srv.calls, srv.path)
			}
			if got := string(srv.body["depth"]); got != `"`+depth+`"` {
				t.Errorf("depth sent = %s, want %q", got, depth)
			}
		})
	}
}
