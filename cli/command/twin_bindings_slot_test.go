package command

import (
	"net/http"
	"strings"
	"testing"
)

func TestTwinBindingsRefusesASlotGivenTwice(t *testing.T) {
	for _, set := range [][]string{
		{"--set", "email=a", "--set", "email=b"},
		{"--set", "email=a,email=b"},
	} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)

		_, _, err := runKrkSplit(append([]string{"--api-url", apiURL, "twin", "bindings", "t_7f2a"}, set...)...)

		want := `slot "email" is given twice; give it once`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v does not contain %q", err, want)
		}
		if srv.requests != 0 {
			t.Errorf("%v sent %d requests, want none", set, srv.requests)
		}
	}
}
