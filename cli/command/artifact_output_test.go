package command

import (
	"io"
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

// Artifact text must not drive the terminal; pipes and files get it as stored.
func TestArtifactOutputEscapesControlCharacters(t *testing.T) {
	text := "a\x1b[2Jb\r\tc\n"
	diffBody := `{"diff":"-\u001b[2J\n+x"}`
	// Valid JSON may hold DEL and C1 characters raw.
	jsonBody := "{\"k\":\"\x7f\u009b\"}"
	saved := isTerminal
	t.Cleanup(func() { isTerminal = saved })
	for _, tc := range []struct {
		name, body          string
		args                []string
		onTerminal, inAPipe string
	}{
		{"content", text, []string{"get", "a"}, "a\\x1b[2Jb\\x0d\tc\n", text},
		{"diff", diffBody, []string{"diff", "a", "b"}, "-\\x1b[2J\n+x\n", "-\x1b[2J\n+x\n"},
		{"json content", jsonBody, []string{"get", "a"},
			"{\n  \"k\": \"\\x7f\\u009b\"\n}\n", "{\n  \"k\": \"\x7f\u009b\"\n}\n"},
	} {
		apiURL := startStatusServer(t, http.StatusOK, tc.body)
		for _, terminal := range []bool{true, false} {
			isTerminal = func(io.Writer) bool { return terminal }
			want := tc.inAPipe
			if terminal {
				want = tc.onTerminal
			}
			stdout, _, err := runKrkStreams(t, append([]string{"--api-url", apiURL, "--output", "pretty", "artifact"}, tc.args...)...)
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if stdout != want {
				t.Errorf("%s, terminal %v: stdout %q, want %q", tc.name, terminal, stdout, want)
			}
		}
	}
}

func TestEscapeControls(t *testing.T) {
	for in, want := range map[string]string{
		"plain é \ufffd\n\t": "plain é \ufffd\n\t",
		"\x00\x07\r\x1b\x7f": `\x00\x07\x0d\x1b\x7f`,
		"\u0080\u009b\u009f": `\u0080\u009b\u009f`,
		"a\x9b2J\xff\xc3":    `a\x9b2J\xff\xc3`,
	} {
		if got := escapeControls([]byte(in)); got != want {
			t.Errorf("escapeControls(%q) = %q, want %q", in, got, want)
		}
	}
}
