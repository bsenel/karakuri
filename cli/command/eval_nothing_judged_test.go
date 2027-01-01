package command

import (
	"net/http"
	"strings"
	"testing"
)

func TestEvalCalibrateSaysWhenNothingWasJudged(t *testing.T) {
	const said = "No resolved checkpoint was judged"
	for _, tc := range []struct {
		name  string
		reply string
		args  []string
		want  []string
	}{
		{"default window", `{"N":0}`, nil, []string{said, "longer --since", "--since 0"}},
		{"one twin", `{"N":0}`, []string{"--twin", "t1"}, []string{said, "longer --since", "no --twin"}},
		{"all history of one twin", `{"N":0}`, []string{"--since", "0", "--twin", "t1"}, []string{said, "Try no --twin."}},
		{"nothing to widen", `{"N":0}`, []string{"--since", "0"}, []string{said, "krk checkpoint list"}},
		{"judged", `{"N":1,"Agreed":1}`, nil, nil},
		{"markdown", `{"N":0}`, []string{"--markdown"}, nil},
		{"json", `{"N":0}`, []string{"--output", "json"}, nil},
		{"quiet", `{"N":0}`, []string{"--output", "quiet"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, apiURL := startLoopStopServer(t, http.StatusOK, tc.reply)
			stdout, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL, "eval", "calibrate"}, tc.args...)...)
			if err != nil {
				t.Fatalf("calibrate: %v", err)
			}
			if tc.want == nil && stderr != "" {
				t.Errorf("stderr = %q, want nothing", stderr)
			}
			for _, want := range tc.want {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr = %q, want %q", stderr, want)
				}
			}
			if strings.Contains(stdout, said) {
				t.Errorf("stdout = %q, want the line on stderr only", stdout)
			}
		})
	}
}
