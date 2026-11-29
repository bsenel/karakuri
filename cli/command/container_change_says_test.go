package command

import (
	"strings"
	"testing"
)

// Renaming a container says its old and new name, and moving a team says
// which organisation it is in now, on stderr in the pretty format only; stdout
// is the server's body in every format.
func TestContainerRenameAndMoveSayWhatChanged(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"org", "rename", "acme", "--to", "acme-corp"}, "organisation acme renamed to acme-corp\n"},
		{[]string{"team", "rename", "eng", "--org", "acme", "--to", "platform"}, "team eng renamed to platform\n"},
		{[]string{"project", "rename", "delta", "--to", "omega"}, "project delta renamed to omega\n"},
		{[]string{"team", "move", "eng", "--org", "acme", "--to-org", "globex"}, "team eng is now in organisation globex\n"},
		{[]string{"--output", "json", "project", "rename", "delta", "--to", "omega"}, ""},
		{[]string{"--output", "quiet", "team", "move", "eng", "--org", "acme", "--to-org", "globex"}, ""},
	} {
		twoTenants(t)
		stdout, stderr, err := runKrkStreams(t, append([]string{"--api-url", api.BaseURL}, tc.args...)...)
		if err != nil {
			t.Fatalf("krk %v: %v", tc.args, err)
		}
		if stderr != tc.want {
			t.Errorf("krk %v stderr = %q, want %q", tc.args, stderr, tc.want)
		}
		if strings.Contains(stdout, "renamed to") || strings.Contains(stdout, "is now in") {
			t.Errorf("krk %v stdout carries the stderr line: %q", tc.args, stdout)
		}
	}
}
