package command

import (
	"io"
	"os"
	"strings"
	"testing"
)

// Phase 53 step 2: the default output of reconcile-status shows the quota
// windows, and says unknown where the server does.
func TestReconcileStatusPrintsTheQuota(t *testing.T) {
	for _, tc := range []struct {
		name, quota string
		want        []string
	}{
		{"two windows", `{"state":"known","windows":[{"name":"five_hour","used_share":0.83},{"name":"seven_day","used_share":0.59}]}`,
			[]string{"five_hour", "0.83", "seven_day", "0.59"}},
		{"unknown", `{"state":"unknown","reason":"nothing seen"}`, []string{"unknown", "nothing seen"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			apiURL := startListServer(t, `{"state":{},"history":[{"outcome":"sensed"}],"quota":`+tc.quota+`}`)

			// The command prints the answer to the process's stdout.
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			prev := os.Stdout
			os.Stdout = w
			t.Cleanup(func() { os.Stdout = prev })
			direct, _, runErr := runKrkSplit("--api-url", apiURL, "objective", "reconcile-status", "obj_123")
			os.Stdout = prev
			_ = w.Close()
			piped, err := io.ReadAll(r)
			if runErr != nil || err != nil {
				t.Fatalf("krk objective reconcile-status: %v %v", runErr, err)
			}

			got := direct + string(piped)
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("output = %q, want it to hold %q", got, want)
				}
			}
			if tc.name == "unknown" && strings.Contains(got, "used_share") {
				t.Errorf("an unknown quota printed a share: %q", got)
			}
		})
	}
}
