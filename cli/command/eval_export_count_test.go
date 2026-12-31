package command

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvalCalibrateSaysHowManyEntriesItExported(t *testing.T) {
	for _, tc := range []struct{ name, reply, want string }{
		{"none", `{"N":0}`, "wrote 0 entries to "},
		{"one", `{"N":1,"Items":[{"CheckpointID":"cp-1","Choice":"approve","Reply":"PASS"}]}`, "wrote 1 entry to "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			export := filepath.Join(t.TempDir(), "golden.json")
			_, apiURL := startLoopStopServer(t, http.StatusOK, tc.reply)

			_, stderr, err := runKrkSplit("--api-url", apiURL, "eval", "calibrate", "--export", export)
			if err != nil {
				t.Fatalf("calibrate: %v", err)
			}
			if want := tc.want + export + "\n"; !strings.Contains(stderr, want) {
				t.Errorf("stderr = %q, want %q", stderr, want)
			}
		})
	}
}
