package command

import "testing"

func TestListsGivenBlankFilter(t *testing.T) {
	for _, tc := range []struct {
		flag, want string
		args       []string
	}{
		{"--twin", "krk twin list", []string{"checkpoint", "list"}},
		{"--twin", "krk twin list", []string{"quota", "requests", "list"}},
		{"--status", "pending, approved or rejected", []string{"quota", "requests", "list"}},
		{"--domain", "krk domain list", []string{"verifier", "list"}},
	} {
		checkGivenBlank(t, tc.flag, tc.want, tc.args...)
	}
}
