package command

import (
	"net/http"
	"strings"
	"testing"
)

func TestResearchHelpSaysWhatIsSavedAndHowToReadIt(t *testing.T) {
	stdout, _, err := runKrkSplit("research", "--help")
	if err != nil {
		t.Fatalf("research --help: %v", err)
	}
	for _, want := range []string{"software.reason.research", "placeholder that fetches nothing", "--depth", "--sources", "krk artifact get <sha>", "krk artifact list --objective"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help does not say %q:\n%s", want, stdout)
		}
	}
}

func TestResearchSaysHowToReadTheFindings(t *testing.T) {
	for _, tc := range []struct{ name, reply, format, want string }{
		{"with a SHA", `{"ArtifactSHA":"abc123"}`, "pretty", "Read the findings with: krk artifact get abc123\n"},
		{"without a SHA", `{}`, "pretty", "Find the saved findings with: krk artifact list\n"},
		{"json", `{"ArtifactSHA":"abc123"}`, "json", ""},
		{"quiet", `{"ArtifactSHA":"abc123"}`, "quiet", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, apiURL := startLoopStopServer(t, http.StatusOK, tc.reply)
			_, stderr, err := runKrkSplit("--api-url", apiURL, "--output", tc.format, "research", "oauth")
			if err != nil {
				t.Fatalf("research: %v", err)
			}
			if stderr != tc.want {
				t.Errorf("stderr = %q, want %q", stderr, tc.want)
			}
		})
	}
}
