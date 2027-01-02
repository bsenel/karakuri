package command

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/bsenel/karakuri/cli/client"
)

const callsBody = `{"kinds":[
 {"kind":"judge","calls":3,"failed":0,"system_bytes":301,"user_bytes":302,
  "input_tokens":{"sum":303,"unknown_calls":0},"cache_read_tokens":{"sum":0,"unknown_calls":0},
  "cache_write_tokens":{"sum":null,"unknown_calls":3},"output_tokens":{"sum":304,"unknown_calls":2}},
 {"kind":"plan","calls":4,"failed":1,"system_bytes":401,"user_bytes":402,
  "input_tokens":{"sum":403,"unknown_calls":0},"cache_read_tokens":{"sum":404,"unknown_calls":0},
  "cache_write_tokens":{"sum":405,"unknown_calls":0},"output_tokens":{"sum":406,"unknown_calls":0}}],
 "total":{"calls":7,"failed":1,"system_bytes":702,"user_bytes":704,
  "input_tokens":{"sum":706,"unknown_calls":0},"cache_read_tokens":{"sum":404,"unknown_calls":0},
  "cache_write_tokens":{"sum":405,"unknown_calls":3},"output_tokens":{"sum":710,"unknown_calls":2}}}`

const noCallsBody = `{"kinds":[],"total":{"calls":0,"failed":0,"system_bytes":0,"user_bytes":0,
 "input_tokens":{"sum":null,"unknown_calls":0},"cache_read_tokens":{"sum":null,"unknown_calls":0},
 "cache_write_tokens":{"sum":null,"unknown_calls":0},"output_tokens":{"sum":null,"unknown_calls":0}}}`

// callsServer answers every request with status and body, and keeps the last
// URL asked for.
func callsServer(t *testing.T, status int, body string) (string, *url.URL) {
	t.Helper()
	asked := &url.URL{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = *r.URL
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	apiURL := srv.URL + "/api/v1"
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(apiURL, client.Session{AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	t.Cleanup(func() { api = nil })
	return apiURL, asked
}

// callsOutput runs the command and returns what a terminal would show: the
// pretty printer writes to the process's stdout in places, so that is read too.
func callsOutput(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	r, w, perr := os.Pipe()
	if perr != nil {
		t.Fatalf("pipe: %v", perr)
	}
	old := os.Stdout
	os.Stdout = w
	piped := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		piped <- string(b)
	}()
	stdout, stderr, err = runKrkSplit(args...)
	os.Stdout = old
	_ = w.Close()
	return stdout + <-piped, stderr, err
}

func costCallsCommand(t *testing.T) *cobra.Command {
	t.Helper()
	for _, c := range costCmd().Commands() {
		if c.Name() == "calls" {
			return c
		}
	}
	t.Fatal("there is no `krk cost calls`")
	return nil
}

func TestCostModelCallsSendsEachFlag(t *testing.T) {
	apiURL, asked := callsServer(t, http.StatusOK, callsBody)
	before := time.Now().Add(-24*time.Hour - time.Minute)
	_, _, err := callsOutput(t, "--api-url", apiURL, "cost", "calls",
		"--since", "24h", "--until", "2026-12-20T00:00:00+02:00", "--objective", "obj&1")
	if err != nil {
		t.Fatalf("krk cost calls: %v", err)
	}
	if asked.Path != "/api/v1/cost/calls" {
		t.Errorf("asked %q, want /api/v1/cost/calls", asked.Path)
	}
	q := asked.Query()
	since, err := time.Parse(time.RFC3339, q.Get("since"))
	if err != nil || since.Before(before) || since.After(time.Now().Add(-24*time.Hour+time.Minute)) {
		t.Errorf("since = %q, want 24h ago in RFC 3339", q.Get("since"))
	}
	if got := q.Get("until"); got != "2026-12-20T00:00:00+02:00" {
		t.Errorf("until = %q", got)
	}
	if got := q.Get("objective"); got != "obj&1" {
		t.Errorf("objective = %q", got)
	}
	if len(q) != 3 {
		t.Errorf("query = %v, want only the three filters", q)
	}
}

// lineStarting is the first line of out whose first word is word.
func lineStarting(out, word string) []string {
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) > 0 && strings.EqualFold(strings.Trim(f[0], ":|"), word) {
			return f
		}
	}
	return nil
}

func TestCostModelCallsPrintsRowsTotalAndUnknown(t *testing.T) {
	apiURL, _ := callsServer(t, http.StatusOK, callsBody)
	out, _, err := callsOutput(t, "--api-url", apiURL, "cost", "calls")
	if err != nil {
		t.Fatalf("krk cost calls: %v", err)
	}
	// Each row is one line that starts with its kind, or with "total".
	for row, want := range map[string][]string{
		"judge": {"3", "301", "302", "303", "0", "unknown", "304", "2"},
		"plan":  {"4", "1", "401", "402", "403", "404", "405", "406"},
		"total": {"7", "1", "702", "704", "706", "404", "405", "710", "3", "2"},
	} {
		line := strings.Join(lineStarting(out, row), " ")
		if line == "" {
			t.Errorf("no line starting %q in:\n%s", row, out)
			continue
		}
		// Whole numbers, so that the 3 of 303 does not stand for a count of 3.
		numbers := map[string]bool{}
		for _, w := range strings.FieldsFunc(line, func(r rune) bool {
			return (r < '0' || r > '9') && (r < 'a' || r > 'z')
		}) {
			numbers[w] = true
		}
		for _, w := range want {
			if !numbers[w] {
				t.Errorf("%s row %q does not show %s", row, line, w)
			}
		}
	}
	for _, header := range []string{"input", "cache", "output", "failed"} {
		if !strings.Contains(strings.ToLower(out), header) {
			t.Errorf("output does not name %q:\n%s", header, out)
		}
	}
	// The idle share is over all calls, so no row of one kind carries a share.
	for _, row := range []string{"judge", "plan", "total"} {
		if line := strings.Join(lineStarting(out, row), " "); strings.Contains(line, "%") {
			t.Errorf("%s row %q prints a share", row, line)
		}
	}
}

func TestCostModelCallsSaysWhenThereAreNone(t *testing.T) {
	apiURL, _ := callsServer(t, http.StatusOK, noCallsBody)
	_, stderr, err := callsOutput(t, "--api-url", apiURL, "cost", "calls")
	if err != nil {
		t.Fatalf("krk cost calls: %v", err)
	}
	if !strings.Contains(stderr, "No model calls") || !strings.Contains(stderr, "--since") {
		t.Errorf("stderr = %q, want it to say there are no model calls and what to try", stderr)
	}
}

func TestCostModelCallsJSONIsTheServersAnswer(t *testing.T) {
	for _, body := range []string{callsBody, noCallsBody} {
		apiURL, _ := callsServer(t, http.StatusOK, body)
		out, stderr, err := callsOutput(t, "--api-url", apiURL, "--output", "json", "cost", "calls")
		if err != nil {
			t.Fatalf("krk --output json cost calls: %v", err)
		}
		var got, want any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, out)
		}
		if err := json.Unmarshal([]byte(body), &want); err != nil {
			t.Fatalf("test body: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("stdout = %s, want the server's answer", out)
		}
		if stderr != "" {
			t.Errorf("--output json wrote %q to stderr", stderr)
		}
	}
}

func TestCostModelCallsReportsARefusal(t *testing.T) {
	apiURL, _ := callsServer(t, http.StatusBadRequest, `{"error":"bad_request","message":"until: cannot parse"}`)
	_, _, err := callsOutput(t, "--api-url", apiURL, "cost", "calls", "--until", "yesterday")
	if err == nil || !strings.Contains(err.Error(), "until: cannot parse") {
		t.Errorf("error = %v, want the server's message", err)
	}
}

// A body with no reason and no message leaves nothing to add after the code.
func TestCostModelCallsRefusalWithoutADetailHasNoTrailingColon(t *testing.T) {
	apiURL, _ := callsServer(t, http.StatusInternalServerError, "database is closed\n")
	_, _, err := callsOutput(t, "--api-url", apiURL, "cost", "calls")
	if err == nil || !strings.HasSuffix(err.Error(), "database is closed") {
		t.Errorf("error = %q, want it to end with the server's text", err)
	}
}

func TestCostModelCallsRefusesANegativeSince(t *testing.T) {
	apiURL, asked := callsServer(t, http.StatusOK, callsBody)
	_, _, err := callsOutput(t, "--api-url", apiURL, "cost", "calls", "--since", "-24h")
	if err == nil || !strings.Contains(err.Error(), "--since takes a positive duration") ||
		!strings.Contains(err.Error(), "--since 24h") {
		t.Errorf("--since -24h gave %v, want it to ask for a positive duration with an example", err)
	}
	if asked.Path != "" {
		t.Errorf("--since -24h asked %q, want no request", asked)
	}
}

func TestCostModelCallsSinceZeroSumsEveryRecord(t *testing.T) {
	apiURL, asked := callsServer(t, http.StatusOK, callsBody)
	if _, _, err := callsOutput(t, "--api-url", apiURL, "cost", "calls", "--since", "0"); err != nil {
		t.Fatalf("krk cost calls --since 0: %v", err)
	}
	if asked.Path != "/api/v1/cost/calls" || asked.Query().Has("since") {
		t.Errorf("asked %q, want /api/v1/cost/calls with no since", asked)
	}
}

func TestCostModelCallsHelp(t *testing.T) {
	cmd := costCallsCommand(t)
	requireExample(t, cmd)
	if !strings.Contains(cmd.Example, "krk cost calls") {
		t.Errorf("example %q does not show krk cost calls", cmd.Example)
	}
	for _, want := range []string{"kind", "failed", "bytes", "input", "cache", "output", "unknown", "total"} {
		if !strings.Contains(strings.ToLower(cmd.Long), want) {
			t.Errorf("help does not say it prints %q:\n%s", want, cmd.Long)
		}
	}
	for flag, wants := range map[string][]string{
		"since":     {"24h", "no day unit", "720h"},
		"until":     {"RFC3339"},
		"objective": {"krk objective list"},
	} {
		f := cmd.Flags().Lookup(flag)
		if f == nil {
			t.Errorf("there is no --%s", flag)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(f.Usage, want) {
				t.Errorf("--%s usage %q does not mention %q", flag, f.Usage, want)
			}
		}
	}

	_, _, err := runKrkSplit("cost", "calls", "--since", "30d")
	if err == nil || !strings.Contains(err.Error(), "krk cost calls --since 720h") {
		t.Errorf("--since 30d gave %v, want the hint with `krk cost calls --since 720h`", err)
	}
}
