package command

import "testing"

// An empty filtered list says nothing matches, not that nothing exists.
func TestEmptyFilteredListSaysSo(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"twin", "list", "--kind", "person"}, "No twins match these filters. Drop --kind to see every twin.\n"},
		{[]string{"twin", "list", "--kind", ""}, "No twins. Create one with: krk twin create\n"},
		{[]string{"objective", "list", "--twin", "t1", "--status", "active"}, "No objectives match these filters. Drop --status and --twin to see every objective.\n"},
		{[]string{"artifact", "list", "--agent", "a1"}, "No artifacts match these filters. Drop --agent to see every artifact.\n"},
		{[]string{"checkpoint", "list", "--twin", "t1"}, "No pending checkpoints match these filters. Drop --twin to see every pending checkpoint.\n"},
		{[]string{"report", "list", "--twin", "t1"}, "No digest schedules match these filters. Drop --twin to see every digest schedule.\n"},
		{[]string{"report", "list"}, "No digest schedules. Create one with: krk report create\n"},
		{[]string{"quota", "requests", "list", "--mine"}, "No quota requests match these filters. Drop --mine to see every quota request.\n"},
		{[]string{"quota", "requests", "list", "--mine=false"}, "No quota requests. Create one with: krk quota request\n"},
		{[]string{"--output", "json", "twin", "list", "--kind", "person"}, ""},
		{[]string{"--output", "quiet", "twin", "list", "--kind", "person"}, ""},
	} {
		apiURL := startListServer(t, "[]")
		_, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)
		if err != nil {
			t.Fatalf("krk %v: %v", tc.args, err)
		}
		if stderr != tc.want {
			t.Errorf("krk %v wrote %q to stderr, want %q", tc.args, stderr, tc.want)
		}
	}
}
