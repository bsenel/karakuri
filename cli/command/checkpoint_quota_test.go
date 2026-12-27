package command

// Phase 53 step 6: `krk checkpoint resolve` carries the owner's quota decision.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/cli/client"
)

// resolveServer records the body of every request it receives.
type resolveServer struct {
	mu     sync.Mutex
	bodies []map[string]any
}

// startResolveServer answers every request with status and reply.
func startResolveServer(t *testing.T, status int, reply string) (*resolveServer, string) {
	t.Helper()
	rec := &resolveServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		rec.mu.Lock()
		rec.bodies = append(rec.bodies, body)
		rec.mu.Unlock()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	apiURL := srv.URL + "/api/v1"
	t.Setenv("KARAKURI_CREDENTIALS", filepath.Join(t.TempDir(), "credentials.json"))
	if err := client.SaveSession(apiURL, client.Session{
		AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	t.Cleanup(func() { api = nil })
	return rec, apiURL
}

func (r *resolveServer) sent() []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.bodies
}

func resolveArgs(apiURL string, flags ...string) []string {
	return append([]string{"--api-url", apiURL, "--output", "quiet", "checkpoint", "resolve", "cp_1"}, flags...)
}

func TestCheckpointResolveSendsTheQuotaDecision(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags []string
		want  map[string]any
	}{
		{
			"priority alone",
			[]string{"--quota-priority", "20"},
			map[string]any{"quota_reserve_priority": float64(20)},
		},
		{
			"order alone, in the order given",
			[]string{"--quota-first", "obj_b", "--quota-first", "obj_a"},
			map[string]any{"quota_order": []any{"obj_b", "obj_a"}},
		},
		{
			"both",
			[]string{"--quota-priority", "1", "--quota-first", "obj_a"},
			map[string]any{"quota_reserve_priority": float64(1), "quota_order": []any{"obj_a"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, apiURL := startResolveServer(t, http.StatusOK, `{}`)
			flags := append([]string{"--decision", "modify"}, tc.flags...)

			if _, _, err := runKrkSplit(resolveArgs(apiURL, flags...)...); err != nil {
				t.Fatalf("resolve: %v", err)
			}

			sent := rec.sent()
			if len(sent) != 1 {
				t.Fatalf("%d requests sent, want 1", len(sent))
			}
			if got := sent[0]["modifications"]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("modifications = %#v, want %#v", got, tc.want)
			}
		})
	}
}

// A pin: with neither flag the body is the one sent before they existed.
func TestCheckpointResolveWithoutQuotaFlagsSendsNoQuotaKey(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags []string
		want  map[string]any
	}{
		{
			"approve",
			[]string{"--decision", "approve"},
			map[string]any{"decision": "approve", "note": "", "approver": ""},
		},
		{
			"modify with a constraint",
			[]string{"--decision", "modify", "--constraint", "draft only"},
			map[string]any{"decision": "modify", "note": "", "approver": "",
				"modifications": map[string]any{"added_constraints": []any{"draft only"}}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, apiURL := startResolveServer(t, http.StatusOK, `{}`)

			if _, _, err := runKrkSplit(resolveArgs(apiURL, tc.flags...)...); err != nil {
				t.Fatalf("resolve: %v", err)
			}

			sent := rec.sent()
			if len(sent) != 1 || !reflect.DeepEqual(sent[0], tc.want) {
				t.Errorf("sent %#v, want one body %#v", sent, tc.want)
			}
		})
	}
}

func TestCheckpointResolveRefusesAQuotaFlagWithoutModify(t *testing.T) {
	for _, decision := range []string{"approve", "reject"} {
		for _, flag := range [][]string{{"--quota-priority", "20"}, {"--quota-first", "obj_a"}} {
			t.Run(decision+" "+flag[0], func(t *testing.T) {
				rec, apiURL := startResolveServer(t, http.StatusOK, `{}`)
				flags := append([]string{"--decision", decision}, flag...)

				_, _, err := runKrkSplit(resolveArgs(apiURL, flags...)...)

				if err == nil || !strings.Contains(err.Error(), "--decision modify") {
					t.Errorf("error = %v, want it to say %s needs --decision modify", err, flag[0])
				}
				if sent := rec.sent(); len(sent) != 0 {
					t.Errorf("sent %#v, want nothing sent", sent)
				}
			})
		}
	}
}

func TestCheckpointResolveRefusesAQuotaPriorityBelowOne(t *testing.T) {
	for _, value := range []string{"0", "-1"} {
		t.Run(value, func(t *testing.T) {
			rec, apiURL := startResolveServer(t, http.StatusOK, `{}`)

			_, _, err := runKrkSplit(resolveArgs(apiURL, "--decision", "modify", "--quota-priority="+value)...)

			if err == nil || !strings.Contains(err.Error(), "--quota-priority") || strings.Contains(err.Error(), "unknown flag") {
				t.Errorf("error = %v, want --quota-priority %s refused by name", err, value)
			}
			if sent := rec.sent(); len(sent) != 0 {
				t.Errorf("sent %#v, want nothing sent", sent)
			}
		})
	}
}

func TestCheckpointResolveShowsARefusedQuotaDecision(t *testing.T) {
	const why = `quota_order names "obj_x", which is not a standing objective`
	rec, apiURL := startResolveServer(t, http.StatusBadRequest, why)

	_, _, err := runKrkSplit(resolveArgs(apiURL, "--decision", "modify", "--quota-first", "obj_x")...)

	// An error from Execute is what makes krk exit non-zero.
	if err == nil || !strings.Contains(err.Error(), why) {
		t.Errorf("error = %v, want the server's refusal %q", err, why)
	}
	if sent := rec.sent(); len(sent) != 1 {
		t.Errorf("%d requests sent, want 1", len(sent))
	}
}

func TestCheckpointResolveHelpExplainsTheQuotaDecision(t *testing.T) {
	long := checkpointResolveCmd().Long
	var about []string
	for _, paragraph := range strings.Split(long, "\n\n") {
		if strings.Contains(strings.ToLower(paragraph), "quota") {
			about = append(about, paragraph)
		}
	}
	text := strings.Join(about, "\n\n")
	for _, want := range []string{"approve", "modify", "reject", "--quota-priority", "--quota-first"} {
		if !strings.Contains(text, want) {
			t.Errorf("the help on a quota checkpoint does not say %q:\n%s", want, long)
		}
	}
}

// A pin: no loop waits at a quota checkpoint.
func TestLoopResumeHasNoQuotaFlag(t *testing.T) {
	for _, name := range []string{"quota-priority", "quota-first"} {
		if loopResumeCmd().Flags().Lookup(name) != nil {
			t.Errorf("loop resume has --%s, want no quota flag", name)
		}
	}
}
