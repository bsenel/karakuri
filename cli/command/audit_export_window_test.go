package command

import (
	"net/http"
	"strings"
	"testing"
)

// A window the server could only refuse is refused first, naming the flag.
func TestAuditExportRefusesABadWindow(t *testing.T) {
	cases := map[string]struct{ from, to, want string }{
		"from not a time": {"yesterday", exportTo, `--from "yesterday"`},
		"to not a time":   {exportFrom, "2026-02-01", `--to "2026-02-01"`},
		"to before from":  {exportTo, exportFrom, "is not after --from"},
		"to equals from":  {exportFrom, exportFrom, "is not after --from"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv, apiURL := startExportServer(t, http.StatusOK)

			_, _, err := runKrkSplit("--api-url", apiURL, "audit", "export", "--from", tc.from, "--to", tc.to)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to contain %q", err, tc.want)
			}
			if srv.requests != 0 {
				t.Errorf("server saw %d requests, want none", srv.requests)
			}
		})
	}
}
