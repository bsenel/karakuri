package command

import (
	"strings"
	"testing"
)

// A blank name, as an unset variable gives, is refused without a request and
// says what to give.
func TestContainerRefusesABlankNameToLookUp(t *testing.T) {
	cases := map[string]struct {
		args []string
		kind string
	}{
		"org rename":     {[]string{"org", "rename", "", "--to", "new"}, "org"},
		"team rename":    {[]string{"team", "rename", "  ", "--to", "new"}, "team"},
		"project rename": {[]string{"project", "rename", "", "--to", "new"}, "project"},
		"org delete":     {[]string{"org", "delete", "  "}, "org"},
		"team delete":    {[]string{"team", "delete", "", "--org", "acme"}, "team"},
		"project delete": {[]string{"project", "delete", ""}, "project"},
		"team move":      {[]string{"team", "move", " ", "--to-org", "globex"}, "team"},
		"move to-org":    {[]string{"team", "move", "eng", "--to-org", "  "}, "org"},
		"add-twin":       {[]string{"project", "add-twin", "--project", " ", "--twin", "t_1"}, "project"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			calls, apiURL := startTreeServer(t)

			_, _, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)...)

			want := "the " + containerNoun(tc.kind) + " name is empty; give the name, as shown by 'krk " + tc.kind + " list'"
			if name == "move to-org" {
				want = "--to-org is empty; name the organisation, as shown by 'krk org list'"
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("err = %v, want %q", err, want)
			}
			if *calls != 0 {
				t.Errorf("sent %d requests, want none", *calls)
			}
		})
	}
}
