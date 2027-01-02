package command

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// idleShareBody is callsBody with the idle share the server adds to it.
var idleShareBody = strings.TrimSuffix(callsBody, "}") + `,"idle_share":{
  "input_tokens":{"idle_tokens":88,"share":0.125,"unknown_calls":0,"unknown_coding_agent_runs":0},
  "cache_read_tokens":{"idle_tokens":0,"share":0,"unknown_calls":7,"unknown_coding_agent_runs":5},
  "cache_write_tokens":{"idle_tokens":null,"share":null,"unknown_calls":3,"unknown_coding_agent_runs":2,
    "reason":"coding agent usage is unknown"},
  "output_tokens":{"idle_tokens":null,"share":null,"unknown_calls":9,"unknown_coding_agent_runs":0,
    "reason":"no idle call reported it"}}}`

// labelled is the line of out that starts with the token type's name.
func labelled(t *testing.T, out, label string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		l := strings.ToLower(strings.TrimSpace(line))
		if rest, ok := strings.CutPrefix(l, label); ok && rest != "" && (rest[0] == ' ' || rest[0] == ':') {
			return l
		}
	}
	t.Errorf("no line for %q in:\n%s", label, out)
	return ""
}

func TestCostModelCallsPrintsTheIdleShare(t *testing.T) {
	apiURL, _ := callsServer(t, http.StatusOK, idleShareBody)
	out, _, err := callsOutput(t, "--api-url", apiURL, "cost", "calls")
	if err != nil {
		t.Fatalf("krk cost calls: %v", err)
	}
	title := strings.Index(strings.ToLower(out), "idle share")
	if total := strings.Index(out, "\ntotal"); title < 0 || total < 0 || title < total {
		t.Fatalf("no idle share below the table:\n%s", out)
	}
	below := out[title:]
	for label, want := range map[string][]string{
		"input":       {"12.5%", "0 unknown"},
		"cache read":  {"0.0%", "7 unknown", "5 coding agent"},
		"cache write": {"cannot be computed", "coding agent usage is unknown", "3 unknown", "2 coding agent"},
		"output":      {"cannot be computed", "no idle call reported it", "9 unknown"},
	} {
		line := labelled(t, below, label)
		for _, w := range want {
			if !strings.Contains(line, w) {
				t.Errorf("%s line %q does not say %q", label, line, w)
			}
		}
		if want[0] == "cannot be computed" && strings.Contains(line, "%") {
			t.Errorf("%s line %q prints a number it cannot compute", label, line)
		}
	}
}

// --output json is the server's answer; this one holds before the step too.
func TestCostModelCallsJSONKeepsTheIdleShare(t *testing.T) {
	apiURL, _ := callsServer(t, http.StatusOK, idleShareBody)
	out, _, err := callsOutput(t, "--api-url", apiURL, "--output", "json", "cost", "calls")
	if err != nil {
		t.Fatalf("krk --output json cost calls: %v", err)
	}
	var got, want any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}
	if err := json.Unmarshal([]byte(idleShareBody), &want); err != nil {
		t.Fatalf("test body: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("stdout = %s, want the server's answer", out)
	}
}

func TestCostModelCallsHelpNamesTheIdleShare(t *testing.T) {
	long := strings.ToLower(strings.Join(strings.Fields(costCallsCommand(t).Long), " "))
	for _, want := range []string{"idle share", "no action", "nothing filed"} {
		if !strings.Contains(long, want) {
			t.Errorf("help does not say %q:\n%s", want, long)
		}
	}
}
