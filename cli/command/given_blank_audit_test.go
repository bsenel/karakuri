package command

import "testing"

func TestAuditGivenBlank(t *testing.T) {
	for _, tc := range []struct{ flag, want string }{
		{"--objective", "krk objective list"},
		{"--agent", "agent_id"},
		{"--kind", "escalation"},
		{"--provider", "drafted the plan"},
		{"--model", "drafted the plan"},
		{"--template", "created from"},
		{"--since", "2026-10-01T00:00:00Z"},
	} {
		checkGivenBlank(t, tc.flag, tc.want, "audit")
	}
}
