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

// A window the server refuses is an error, and the error says how to write
// one.
func TestRefusedReportReadsAreErrors(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusBadRequest, "window must be a positive duration\n")
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"report", "preview", "--twin", "t1", "--window", "168h"},
			[]string{"preview report: HTTP 400: window must be a positive duration", "no day unit", "--window 168h"}},
		{[]string{"report", "oversight", "--twin", "t1", "--window", "168h"},
			[]string{"read oversight: HTTP 400: window must be a positive duration", "no day unit", "--window 168h"}},
		{[]string{"--output", "json", "report", "oversight", "--twin", "t1", "--window", "168h"},
			[]string{"window must be a positive duration", "no day unit"}},
	} {
		stdout, err := runKrkCapturingStdout(t, append([]string{"--api-url", apiURL}, tc.args...)...)
		if err == nil {
			t.Errorf("krk %v: no error, stdout %q", tc.args, stdout)
			continue
		}
		t.Log(err)
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("krk %v: err %q does not contain %q", tc.args, err, want)
			}
		}
		if strings.Contains(stdout, "null") {
			t.Errorf("krk %v: stdout = %q, want no null", tc.args, stdout)
		}
	}
}

func TestRefusedReportListIsAnError(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusInternalServerError, "database is locked\n")
	stdout, err := runKrkCapturingStdout(t, "--api-url", apiURL, "report", "list")
	if err == nil {
		t.Fatalf("krk report list: no error, stdout %q", stdout)
	}
	t.Log(err)
	if want := "list reports: HTTP 500: database is locked"; !strings.Contains(err.Error(), want) {
		t.Errorf("err %q does not contain %q", err, want)
	}
	if strings.Contains(err.Error(), "day unit") || strings.Contains(stdout, "null") {
		t.Errorf("err %q, stdout %q; want no window hint and no null", err, stdout)
	}
}

func TestReportPreviewStillPrintsOn200(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusOK, `{"twin_id":"t1"}`)
	stdout, err := runKrkCapturingStdout(t, "--api-url", apiURL, "report", "preview", "--twin", "t1")
	if err != nil || !strings.Contains(stdout, `"twin_id": "t1"`) {
		t.Errorf("preview: stdout %q, err %v; want the digest", stdout, err)
	}
}

func TestReportWindowHelpSaysThereIsNoDayUnit(t *testing.T) {
	for _, sub := range []string{"create", "preview", "oversight"} {
		stdout, err := runKrkCapturingStdout(t, "report", sub, "--help")
		if err != nil || !strings.Contains(stdout, "no day unit") || !strings.Contains(stdout, "168h") {
			t.Errorf("krk report %s --help: err %v, output:\n%s", sub, err, stdout)
		}
	}
}

// The digest lists every standing objective whatever the window, so an empty
// list means the twin has none.
func TestReportOversightEmptySaysTheTwinHasNoStandingObjectives(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusOK, `{"twin_id":"t1","objectives":[]}`)
	stdout, err := runKrkCapturingStdout(t, "--api-url", apiURL, "report", "oversight", "--twin", "t1")
	if err != nil {
		t.Fatalf("krk report oversight: %v", err)
	}
	t.Log(stdout)
	want := "This twin has no standing objectives.\nDeclare one with `krk objective standing <id>`.\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestReportSendStillPrintsOn200(t *testing.T) {
	apiURL := startStatusServer(t, http.StatusOK, `{"status":"sent"}`)
	stdout, err := runKrkCapturingStdout(t, "--api-url", apiURL, "report", "send", "rep_1")
	if err != nil || !strings.Contains(stdout, `"sent"`) {
		t.Errorf("stdout %q, err %v; want the sent status", stdout, err)
	}
}
