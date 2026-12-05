package command

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// An answer that is not a report usually means --api-url is wrong, and a failed
// export means its directory is; each error says which to check.
func TestEvalCalibrateErrorsSayWhatToCheck(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope", "golden.json")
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
