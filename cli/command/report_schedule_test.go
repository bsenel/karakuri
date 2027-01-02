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

// A blank schedule flag beside a valid one is a script with an unset variable:
// it is refused by name, not dropped in favour of the other schedule.
func TestReportCreateRefusesBlankScheduleFlag(t *testing.T) {
	valid := map[string]string{"every": "24h", "cron": "0 8 * * *", "daily-at": "08:00"}
	for _, blank := range []string{"every", "cron", "daily-at"} {
		for other, value := range valid {
			if other == blank {
				continue
			}
			for _, empty := range []string{"", "  "} {
				srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
				_, _, err := runKrkSplit("--api-url", apiURL, "report", "create", "--twin", "t1", "--target", "#x",
					"--"+blank, empty, "--"+other, value)
				if err == nil || !strings.Contains(err.Error(), "--"+blank+" is empty") {
					t.Errorf("--%s %q with --%s: error %v", blank, empty, other, err)
				}
				if srv.requests != 0 {
					t.Errorf("--%s %q with --%s sent %d requests, want none", blank, empty, other, srv.requests)
				}
			}
		}
	}
}

// One valid schedule alone still sends its request.
func TestReportCreateSendsOneSchedule(t *testing.T) {
	for _, extra := range [][]string{
		{"--every", "24h"},
		{"--cron", "0 8 * * *"},
		{"--daily-at", "08:00"},
	} {
		srv, apiURL := startLoopStopServer(t, http.StatusOK, `{}`)
		args := []string{"--api-url", apiURL, "report", "create", "--twin", "t1", "--target", "#x"}
		if _, _, err := runKrkSplit(append(args, extra...)...); err != nil {
			t.Errorf("%q: error %v", extra, err)
		}
		if srv.requests != 1 {
			t.Errorf("%q sent %d requests, want 1", extra, srv.requests)
		}
	}
}
