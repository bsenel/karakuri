package command

import "testing"

// A delete or unset has no body; its confirmation goes to stderr in the pretty
// format, as container delete's does, so stdout stays empty and a script using
// --output json or --output quiet sees nothing it cannot parse.
func TestDeleteConfirmationsGoToStderrInPrettyOnly(t *testing.T) {
	apiURL := startListServer(t, `{}`)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"quota", "unset", "llm-tokens"}, "limit for tier llm-tokens is back to what configuration says\n"},
		{[]string{"report", "delete", "r1"}, "digest schedule r1 deleted\n"},
		{[]string{"objective", "unstanding", "o1"}, "objective o1 is no longer standing\n"},
	} {
		stdout, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL}, tc.args...)...)
		if err != nil || stdout != "" || stderr != tc.want {
			t.Errorf("krk %v: stdout %q stderr %q err %v, want stdout empty and stderr %q", tc.args, stdout, stderr, err, tc.want)
		}
		for _, format := range []string{"json", "quiet"} {
			stdout, stderr, err = runKrkSplit(append([]string{"--api-url", apiURL, "--output", format}, tc.args...)...)
			if err != nil || stdout != "" || stderr != "" {
				t.Errorf("krk --output %s %v: stdout %q stderr %q err %v, want nothing", format, tc.args, stdout, stderr, err)
			}
		}
	}
}
