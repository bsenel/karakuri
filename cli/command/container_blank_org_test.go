package command

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// startTreeServer resolves every name to one container, accepts every write
// and counts the requests.
func startTreeServer(t *testing.T) (*int, string) {
	t.Helper()
	calls := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`[{"id":"c_1"}]`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"c_1"}`))
	}))
	t.Cleanup(srv.Close)
	return calls, loggedInTo(t, srv.URL)
}

// --org "$UNSET" must not widen a lookup to every organisation, or turn a
// subsidiary into a top-level organisation.
func TestContainerRefusesABlankOrg(t *testing.T) {
	const leave = "--org is empty; name the organisation, as shown by 'krk org list', or leave --org out"
	commands := map[string]struct {
		args []string
		want string
	}{
		"team delete": {[]string{"team", "delete", "eng"}, leave},
		"team rename": {[]string{"team", "rename", "eng", "--to", "ops"}, leave},
		"team move":   {[]string{"team", "move", "eng", "--to-org", "globex"}, leave},
		"team list":   {[]string{"team", "list"}, leave},
		"org create":  {[]string{"org", "create", "--name", "sub"}, leave},
		"team create": {[]string{"team", "create", "--name", "eng"}, "--org is empty; name the organisation, as shown by 'krk org list'"},
	}
	for name, tc := range commands {
		for _, blank := range []string{"", "  "} {
			t.Run(name+" "+blank, func(t *testing.T) {
				calls, apiURL := startTreeServer(t)
				args := append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)

				_, _, err := runKrkSplit(append(args, "--org", blank)...)

				if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
					t.Errorf("err = %v, want %q", err, tc.want)
				}
				if name == "team create" && err != nil && strings.Contains(err.Error(), "leave") {
					t.Errorf("--org is required, yet err says to leave it out: %v", err)
				}
				if *calls != 0 {
					t.Errorf("sent %d requests, want none", *calls)
				}
			})
		}
		t.Run(name+" real org", func(t *testing.T) {
			_, apiURL := startTreeServer(t)
			args := append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)
			if _, stderr, err := runKrkSplit(append(args, "--org", "acme")...); err != nil {
				t.Errorf("%v\n%s", err, stderr)
			}
		})
		if name == "team create" {
			continue
		}
		t.Run(name+" no org", func(t *testing.T) {
			_, apiURL := startTreeServer(t)
			args := append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)
			if _, stderr, err := runKrkSplit(args...); err != nil {
				t.Errorf("%v\n%s", err, stderr)
			}
		})
	}
}
