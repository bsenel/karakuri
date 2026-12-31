package command

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A refused calibration is the server's reason and what to check, not a JSON
// parse error of its plain-text body.
func TestEvalCalibrateRefusalShowsTheReason(t *testing.T) {
	_, apiURL := startLoopStopServer(t, http.StatusInternalServerError, "database is locked")

	_, err := runKrkCapturingStdout(t, "--api-url", apiURL, "eval", "calibrate")
	if err == nil {
		t.Fatal("calibrate on a 500 succeeded, want an error")
	}
	for _, want := range []string{"calibrate:", "database is locked", "HTTP 500", "krk twin list"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "invalid character") {
		t.Errorf("error %q is a JSON parse error, not the server's reason", err)
	}
}

// An answer that is not a report usually means --api-url is wrong, and a failed
// export means its directory is; each error says which to check.
func TestEvalCalibrateErrorsSayWhatToCheck(t *testing.T) {
	// A link into a missing directory passes the check made before judging and
	// still fails at the write.
	dir := t.TempDir()
	missing := filepath.Join(dir, "golden.json")
	if err := os.Symlink(filepath.Join(dir, "nope", "golden.json"), missing); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, reply string
		args, want  []string
	}{
		{"not a report", "<html>hello</html>", nil,
			[]string{"was not a calibration report", "--api-url", "Karakuri server"}},
		{"unwritable export", `{"N":0}`, []string{"--export", missing},
			[]string{"write " + missing, "directory of --export exists and is writable"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, apiURL := startLoopStopServer(t, http.StatusOK, tc.reply)

			_, err := runKrkCapturingStdout(t, append([]string{"--api-url", apiURL, "eval", "calibrate"}, tc.args...)...)
			if err == nil {
				t.Fatal("calibrate succeeded, want an error")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}
