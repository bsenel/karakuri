package command

import (
	"net/http"
	"strings"
	"testing"
)

// A digest schedule takes exactly one of --every, --cron and --daily-at: the
// server accepts none and sends hourly.
func TestReportCreateWantsExactlyOneSchedule(t *testing.T) {
	for _, extra := range [][]string{
		nil,
		{"--timezone", "UTC"},
		{"--every", "24h", "--daily-at", "08:00"},
		{"--cron", "0 8 * * *", "--daily-at", "08:00"},
	} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		args := []string{"--api-url", apiURL, "report", "create", "--twin", "t1", "--target", "#x"}
		_, _, err := runKrkSplit(append(args, extra...)...)
		if err == nil || !strings.Contains(err.Error(), "exactly one of --every, --cron and --daily-at, e.g. --daily-at 08:00") {
			t.Errorf("%q: error %v", extra, err)
		}
		if srv.requests != 0 {
			t.Errorf("%q sent %d requests, want none", extra, srv.requests)
		}
	}
}
