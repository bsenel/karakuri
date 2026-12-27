package command

import (
	"net/http"
	"strings"
	"testing"
)

// The server answers 500, not 404, for a diff of a SHA it does not have, and a
// 404 on reconcile-status can mean that the objective is not standing.
func TestRefusedReadNamesTheNextStep(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		args   []string
		want   string
	}{
		{http.StatusInternalServerError, "no such blob\n", []string{"artifact", "diff", "a1", "b2"}, "`krk artifact list`"},
		{http.StatusNotFound, "objective is not standing\n", []string{"objective", "reconcile-status", "o1"}, "`krk objective standing o1`"},
	} {
		apiURL := startStatusServer(t, tc.status, tc.body)
		_, _, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)
		if err == nil || !strings.Contains(err.Error(), strings.TrimSpace(tc.body)) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("krk %v: err %v, want the server's text and %s", tc.args, err, tc.want)
			continue
		}
		t.Logf("krk %v: %v", tc.args, err)
	}
}
