package command

import "testing"

func TestMemoryRecallGivenBlank(t *testing.T) {
	for _, tc := range []struct{ flag, want string }{
		{"--agent", "krk audit --output json"},
		{"--tier", "working, episodic, semantic or procedural"},
	} {
		checkGivenBlank(t, tc.flag, tc.want, "memory", "recall")
	}
}
