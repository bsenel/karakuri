package command

import "testing"

func TestQuotaRequestGivenBlank(t *testing.T) {
	for _, tc := range []struct{ flag, want string }{
		{"--until", "2027-02-01T00:00:00Z, or leave --until out for a permanent raise"},
		{"--principal", "leave --principal out"},
		{"--twin", "krk twin list"},
	} {
		checkGivenBlank(t, tc.flag, tc.want,
			"quota", "request", "--tier", "request", "--cap", "600", "--reason", "bulk import")
	}
}
