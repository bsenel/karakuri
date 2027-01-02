package command

import "testing"

func TestCostReportGivenBlank(t *testing.T) {
	for _, tc := range []struct{ flag, want string }{
		{"--twin", "krk twin list"},
		{"--provider", "--group-by provider"},
		{"--org", "krk org list"},
		{"--team", "krk team list"},
		{"--project", "krk project list"},
		{"--group-by", "day, subject, resource, provider, model, label"},
	} {
		checkGivenBlank(t, tc.flag, tc.want, "cost", "report")
	}
}
