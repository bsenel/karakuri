package command

import (
	"net/http"
	"testing"
)

// get and diff print text a person can read; json and JSON content are as before.
func TestArtifactGetAndDiffOutput(t *testing.T) {
	diffBody := `{"diff":"one\ntwo\n---\nthree"}`
	for _, tc := range []struct {
		name, format, body     string
		args                   []string
		wantStdout, wantStderr string
	}{
		{"text", "pretty", "# Design\n\nUse a queue.\n", []string{"get", "a"}, "# Design\n\nUse a queue.\n", ""},
		{"text quiet", "quiet", "# Design\n", []string{"get", "a"}, "", ""},
		{"json content", "pretty", `{"k":1}`, []string{"get", "a"}, "{\n  \"k\": 1\n}\n", ""},
		{"diff", "pretty", diffBody, []string{"diff", "a", "b"}, "one\ntwo\n---\nthree\n", ""},
		{"empty diff", "pretty", `{"diff":""}`, []string{"diff", "a", "b"}, "", "The two artifacts do not differ.\n"},
		{"diff json", "json", diffBody, []string{"diff", "a", "b"}, diffBody + "\n", ""},
		{"empty diff json", "json", `{"diff":""}`, []string{"diff", "a", "b"}, `{"diff":""}` + "\n", ""},
	} {
		apiURL := startStatusServer(t, http.StatusOK, tc.body)
		stdout, stderr, err := runKrkStreams(t, append([]string{"--api-url", apiURL, "--output", tc.format, "artifact"}, tc.args...)...)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if stdout != tc.wantStdout || stderr != tc.wantStderr {
			t.Errorf("%s: stdout %q stderr %q, want %q and %q", tc.name, stdout, stderr, tc.wantStdout, tc.wantStderr)
		}
	}
}
