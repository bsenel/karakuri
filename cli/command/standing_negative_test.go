package command

import (
	"net/http"
	"strings"
	"testing"
)

// A negative ceiling or promotion count is refused before any request, not
// dropped from the declaration.
func TestStandingRefusesANegativeValue(t *testing.T) {
	for flag, value := range map[string]string{
		"--budget-daily": "-5", "--budget-per-reconcile": "-0.5", "--promote-after": "-3",
	} {
		t.Run(flag, func(t *testing.T) {
			srv, apiURL := startCreateServer(t, http.StatusOK, `{}`)

			stdout, stderr, err := runKrkSplit("--api-url", apiURL, "--output", "quiet",
				"objective", "standing", "obj_123", flag, value)

			if err == nil {
				t.Fatalf("%s %s exited zero; stdout %q stderr %q, sent %v", flag, value, stdout, stderr, srv.body)
			}
			if want := flag + " " + value + " is negative; give 0"; !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not contain %q", err, want)
			}
			if srv.calls != 0 {
				t.Errorf("%s %s sent %d requests, want none", flag, value, srv.calls)
			}
		})
	}
}

// An explicit 0 still declares no ceiling and no promotion.
func TestStandingOmitsAnExplicitZero(t *testing.T) {
	srv, apiURL := startCreateServer(t, http.StatusOK, `{}`)

	if _, stderr, err := runKrkSplit("--api-url", apiURL, "--output", "quiet", "objective", "standing", "obj_123",
		"--budget-daily", "0", "--budget-per-reconcile", "0", "--promote-after", "0"); err != nil {
		t.Fatalf("krk objective standing: %v\n%s", err, stderr)
	}
	if srv.calls != 1 || len(srv.body) != 0 {
		t.Errorf("server got %d requests with body %v, want one with an empty body", srv.calls, srv.body)
	}
}
