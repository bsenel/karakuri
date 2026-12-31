package command

import (
	"net/http"
	"strings"
	"testing"
)

// A blank ID argument is refused before any request: joined into the path it
// would ask for something else.
func TestCommandsRefuseABlankIDArgument(t *testing.T) {
	cases := []struct {
		args []string
		list string
	}{
		{[]string{"twin", "get", ""}, "krk twin list"},
		{[]string{"twin", "bindings", " "}, "krk twin list"},
		{[]string{"objective", "get", ""}, "krk objective list"},
		{[]string{"objective", "criteria", ""}, "krk objective list"},
		{[]string{"objective", "standing", ""}, "krk objective list"},
		{[]string{"objective", "unstanding", ""}, "krk objective list"},
		{[]string{"objective", "reconcile", ""}, "krk objective list"},
		{[]string{"objective", "reconcile-status", ""}, "krk objective list"},
		{[]string{"objective", "pause", "\t"}, "krk objective list"},
		{[]string{"objective", "resume", ""}, "krk objective list"},
		{[]string{"artifact", "get", ""}, "krk artifact list"},
		{[]string{"artifact", "diff", "", "abc"}, "krk artifact list"},
		{[]string{"artifact", "diff", "abc", " "}, "krk artifact list"},
		{[]string{"report", "send", ""}, "krk report list"},
		{[]string{"report", "delete", ""}, "krk report list"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, "_"), func(t *testing.T) {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

			_, _, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)

			if err == nil || !strings.Contains(err.Error(), "is empty") || !strings.Contains(err.Error(), tc.list) {
				t.Errorf("error %v does not say the ID is empty and name %q", err, tc.list)
			}
			if srv.requests != 0 {
				t.Errorf("sent %d requests, want none", srv.requests)
			}
		})
	}
}

func TestACommandStillSendsAGivenID(t *testing.T) {
	srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

	if _, _, err := runKrkSplit("--api-url", apiURL, "--output", "quiet", "twin", "get", "t_7f2a"); err != nil {
		t.Fatal(err)
	}
	if srv.requests != 1 {
		t.Errorf("sent %d requests, want 1", srv.requests)
	}
}
