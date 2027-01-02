package command

import "testing"

func TestEvalCalibrateGivenBlank(t *testing.T) {
	for _, tc := range []struct{ flag, want string }{
		{"--twin", "krk twin list"},
		{"--export", "leave --export out"},
	} {
		checkGivenBlank(t, tc.flag, tc.want, "eval", "calibrate")
	}
}
