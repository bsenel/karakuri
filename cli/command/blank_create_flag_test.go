package command

import (
	"net/http"
	"strings"
	"testing"
)

// A blank ID flag on a command that creates or starts something is refused
// before any request: sent, it would belong to nothing.
func TestCreatingCommandsRefuseABlankIDFlag(t *testing.T) {
	cases := []struct {
		args []string
		flag string
		hint string
	}{
		{[]string{"objective", "create", "--title", "x"}, "--twin", "krk twin list"},
		{[]string{"objective", "create", "--title", "x"}, "--template", "krk objective templates"},
		{[]string{"loop", "start", "obj_1"}, "--twin", "krk twin list"},
		{[]string{"research", "a topic"}, "--twin", "krk twin list"},
		{[]string{"research", "a topic"}, "--objective", "krk objective list"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(append(tc.args, tc.flag), "_"), func(t *testing.T) {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
			base := append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.args...)

			for _, blank := range []string{"", " \t"} {
				_, _, err := runKrkSplit(append(base, tc.flag, blank)...)
				if err == nil || !strings.Contains(err.Error(), tc.flag+" is empty") || !strings.Contains(err.Error(), tc.hint) {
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
