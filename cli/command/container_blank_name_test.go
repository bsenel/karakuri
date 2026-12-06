package command

import (
	"net/http"
	"strings"
	"testing"
)

// A blank --name on create, or a blank --to on rename, passes
// MarkFlagRequired; each command refuses it before any request reaches the
// API and shows the command for that kind.
func TestContainerRefusesABlankName(t *testing.T) {
	cases := map[string]struct {
		args []string
		want string
	}{
		"org create":     {[]string{"org", "create", "--name", ""}, "--name is empty; give the org a name, e.g. `krk org create --name acme`"},
		"team create":    {[]string{"team", "create", "--name", "  ", "--org", "acme"}, "--name is empty; give the team a name, e.g. `krk team create --name eng --org acme`"},
		"project create": {[]string{"project", "create", "--name", " "}, "--name is empty; give the project a name, e.g. `krk project create --name launch`"},
		"org rename":     {[]string{"org", "rename", "acme", "--to", ""}, "--to is empty; give the org its new name, e.g. `krk org rename acme --to new-name`"},
		"team rename":    {[]string{"team", "rename", "eng", "--to", "  "}, "--to is empty; give the team its new name, e.g. `krk team rename eng --to new-name --org acme`"},
		"project rename": {[]string{"project", "rename", "launch", "--to", " "}, "--to is empty; give the project its new name, e.g. `krk project rename launch --to new-name`"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv, apiURL := startCreateServer(t, http.StatusCreated, `{"id":"c_1"}`)

			stdout, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)...)

			if err == nil {
				t.Fatalf("krk %v exited zero; stdout %q", tc.args, stdout)
			}
			if seen := err.Error() + stderr; !strings.Contains(seen, tc.want) {
				t.Errorf("the user saw %q, want %q", seen, tc.want)
			}
			if srv.calls != 0 {
				t.Errorf("krk %v sent %d requests, want none", tc.args, srv.calls)
			}
		})
	}
}

// A named project still sends one create request carrying the name.
func TestProjectCreateSendsANamedProject(t *testing.T) {
	srv, apiURL := startCreateServer(t, http.StatusCreated, `{"id":"c_1"}`)

	if _, stderr, err := runKrkSplit("--api-url", apiURL, "--output", "quiet",
		"project", "create", "--name", "launch"); err != nil {
		t.Fatalf("krk project create: %v\n%s", err, stderr)
	}
	if srv.calls != 1 || srv.path != "/api/v1/containers" {
		t.Fatalf("server got %d requests, last %s; want one POST /api/v1/containers", srv.calls, srv.path)
	}
	if got := string(srv.body["name"]); got != `"launch"` {
		t.Errorf("name sent = %s, want \"launch\"", got)
	}
}
