package command

import (
	"net/http"
	"strings"
	"testing"
)

// A filter that is given but blank is refused before any request: dropped, it
// would list everything as if it had applied.
func TestListCommandsRefuseABlankFilter(t *testing.T) {
	cases := []struct {
		args []string
		flag string
		hint string
	}{
		{[]string{"objective", "list"}, "--twin", "krk twin list"},
		{[]string{"objective", "list"}, "--status", "pending, active"},
		{[]string{"twin", "list"}, "--domain", "krk domain list"},
		{[]string{"artifact", "list"}, "--objective", "krk objective list"},
		{[]string{"artifact", "list"}, "--agent", "krk artifact list --output json"},
		{[]string{"domain", "capabilities"}, "--domain", "krk domain list"},
		{[]string{"report", "list"}, "--twin", "krk twin list"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(append(tc.args, tc.flag), "_"), func(t *testing.T) {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `[]`)
			base := append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)

			for _, blank := range []string{"", " \t"} {
				_, _, err := runKrkSplit(append(base, tc.flag, blank)...)
				if err == nil || !strings.Contains(err.Error(), tc.flag+" is empty") ||
					!strings.Contains(err.Error(), tc.hint) || !strings.Contains(err.Error(), "leave "+tc.flag+" out to list every") {
					t.Errorf("%s %q: error %v does not refuse it and say what to give", tc.flag, blank, err)
				}
			}
			if srv.requests != 0 {
				t.Errorf("sent %d requests, want none", srv.requests)
			}

			if _, _, err := runKrkSplit(base...); err != nil {
				t.Fatal(err)
			}
			if srv.requests != 1 {
				t.Errorf("sent %d requests without %s, want 1", srv.requests, tc.flag)
			}
		})
	}
}
