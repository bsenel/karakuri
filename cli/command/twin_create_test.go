package command

import (
	"net/http"
	"strings"
	"testing"
)

// --name "" and --name "   " pass MarkFlagRequired; the command refuses
// them before any request reaches the API.
func TestTwinCreateRefusesABlankName(t *testing.T) {
	for name, value := range map[string]string{"empty": "", "spaces": "   "} {
		t.Run(name, func(t *testing.T) {
			srv, apiURL := startCreateServer(t, http.StatusCreated, `{"id":"t_1"}`)

			stdout, stderr, err := runKrkSplit("--api-url", apiURL, "--output", "quiet",
				"twin", "create", "--name", value)

			if err == nil {
				t.Fatalf("--name %q exited zero; stdout %q", value, stdout)
			}
			if seen := err.Error() + stderr; !strings.Contains(seen, "--name is empty") {
				t.Errorf("the user saw %q, which does not say --name is empty", seen)
			}
			if srv.calls != 0 {
				t.Errorf("--name %q sent %d requests, want none", value, srv.calls)
			}
		})
	}
}

// A twin with a name still sends one create request carrying it.
func TestTwinCreateSendsANamedTwin(t *testing.T) {
	srv, apiURL := startCreateServer(t, http.StatusCreated, `{"id":"t_1"}`)

	if _, stderr, err := runKrkSplit("--api-url", apiURL, "--output", "quiet",
		"twin", "create", "--name", "Platform team"); err != nil {
		t.Fatalf("krk twin create: %v\n%s", err, stderr)
	}
	if srv.calls != 1 || srv.method != http.MethodPost || srv.path != "/api/v1/twins" {
		t.Fatalf("server got %d requests, last %s %s; want one POST /api/v1/twins",
			srv.calls, srv.method, srv.path)
	}
	if got := string(srv.body["name"]); got != `"Platform team"` {
		t.Errorf("name sent = %s, want \"Platform team\"", got)
	}
}
