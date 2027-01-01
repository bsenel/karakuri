package command

import (
	"net/http"
	"strings"
	"testing"
)

// An argument a command does not take is refused before any request, and the
// same command without it is still sent.
func TestRefusesAnArgumentACommandDoesNotTake(t *testing.T) {
	for _, tc := range []struct {
		command []string
		extra   string
	}{
		{[]string{"objective", "list"}, "active"},
		{[]string{"twin", "list"}, "person"},
		{[]string{"report", "list"}, "weekly"},
	} {
		name := "krk " + strings.Join(tc.command, " ")
		t.Run(name, func(t *testing.T) {
			srv, apiURL := startLoopStopServer(t, http.StatusOK, `[]`)
			args := append([]string{"--api-url", apiURL, "--output", "quiet"}, tc.command...)

			_, _, err := runKrkSplit(append(args, tc.extra)...)

			if err == nil {
				t.Fatalf("%s %s was accepted", name, tc.extra)
			}
			for _, want := range []string{`unexpected argument "` + tc.extra + `"`, "Usage: " + name, "Run '" + name + " --help'"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
			if srv.requests != 0 {
				t.Errorf("sent %d requests, want none", srv.requests)
			}

			if _, _, err := runKrkSplit(args...); err != nil {
				t.Fatal(err)
			}
			if srv.requests != 1 {
				t.Errorf("without the argument sent %d requests, want 1", srv.requests)
			}
		})
	}
}
