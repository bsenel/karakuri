package command

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Adding a twin that is already in the project, or removing one that is not,
// still sends the request but does not report a change.
func TestTwinShareSaysWhenNothingChanged(t *testing.T) {
	const in, out = `{"scopes":["org:o_1","project:p_1"]}`, `{"scopes":["org:o_1","team:t_9"]}`
	cases := map[string]struct {
		verb, membership, want string
	}{
		"add again":  {"add-twin", in, "twin t_1 was already shared into project launch; nothing changed\n"},
		"remove not": {"remove-twin", out, "twin t_1 was not shared into project launch; nothing changed\n"},
		"add":        {"add-twin", out, "twin t_1 is now shared into project launch\n"},
		"remove":     {"remove-twin", in, "twin t_1 is no longer shared into project launch\n"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			writes := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method != http.MethodGet:
					writes++
					_, _ = io.WriteString(w, `{"scopes":[]}`)
				case strings.HasSuffix(r.URL.Path, "/containers/resources"):
					_, _ = io.WriteString(w, tc.membership)
				default:
					_, _ = io.WriteString(w, `[{"id":"p_1"}]`)
				}
			}))
			t.Cleanup(srv.Close)
			apiURL := loggedInTo(t, srv.URL)

			_, stderr, err := runKrkStreams(t, "--api-url", apiURL, "--output", "pretty",
				"project", tc.verb, "--project", "launch", "--twin", "t_1")

			if err != nil || stderr != tc.want {
				t.Errorf("err %v, stderr %q, want %q", err, stderr, tc.want)
			}
			if writes != 1 {
				t.Errorf("sent %d writes, want 1", writes)
			}
		})
	}
}
