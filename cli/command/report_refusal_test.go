package command

import (
	"net/http"
	"strings"
	"testing"
)

// A digest that could not be delivered must not look like a success.
func TestRefusedReportSendIsAnError(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusBadGateway, "deliver digest: channel_not_found\n")
	stdout, err := runKrkCapturingStdout(t, "--api-url", apiURL, "report", "send", "rep_1")
	if err == nil {
		t.Fatalf("krk report send: no error, stdout %q", stdout)
	}
	t.Log(err)
	for _, want := range []string{"send report rep_1", "deliver digest: channel_not_found", "HTTP 502",
		"channel and target", "krk report list"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err %q does not contain %q", err, want)
		}
	}
	if strings.Contains(stdout, "null") {
		t.Errorf("stdout = %q, want no null", stdout)
	}
}

func TestReportSendStillPrintsOn200(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusOK, `{"status":"sent"}`)
	stdout, err := runKrkCapturingStdout(t, "--api-url", apiURL, "report", "send", "rep_1")
	if err != nil || !strings.Contains(stdout, `"sent"`) {
		t.Errorf("stdout %q, err %v; want the sent status", stdout, err)
	}
}
