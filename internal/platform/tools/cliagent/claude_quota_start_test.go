package cliagent

import (
	"fmt"
	"testing"
	"time"
)

// A window's start is its reset less its documented length, and unsaid for a
// name whose length is not documented or a window with no reset.
func TestClaudeCode_WindowStartsOneDocumentedLengthBeforeItsReset(t *testing.T) {
	week := 7 * 24 * time.Hour
	cases := []struct {
		name      string
		length    time.Duration // zero means no start
		saysReset bool
	}{
		{"five_hour", 5 * time.Hour, true},
		{"seven_day", week, true},
		{"seven_day_opus", week, true},
		{"overage", 0, true},
		{"five_hour", 0, false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s reset=%v", tc.name, tc.saysReset), func(t *testing.T) {
			c, clock := clockedClaude()
			reset := clock.at.Add(time.Hour)
			info := fmt.Sprintf(`"utilization":0.5,"rateLimitType":%q`, tc.name)
			if tc.saysReset {
				info += fmt.Sprintf(`,"resetsAt":%d`, reset.Unix())
			}

			runLines(t, c, rateLimitLine(info))

			got := onlyWindow(t, c).StartsAt
			switch {
			case tc.length == 0:
				if got != nil {
					t.Errorf("StartsAt = %v, want nil", got)
				}
			case got == nil:
				t.Errorf("StartsAt is nil, want %v", reset.Add(-tc.length))
			case !got.Equal(reset.Add(-tc.length)):
				t.Errorf("StartsAt = %v, want %v", got, reset.Add(-tc.length))
			}
		})
	}
}
