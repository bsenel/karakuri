package software

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// roundTrip is a function as an http.RoundTripper.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// sendGitHubTo sends the real GitHub adapter's requests to srv for the length
// of the test. The adapter's client names no transport, so it uses the default.
func sendGitHubTo(t *testing.T, srv *httptest.Server) {
	t.Helper()
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		if r.URL.Host == "api.github.com" {
			r.URL.Scheme, r.URL.Host = target.Scheme, target.Host
		}
		return original.RoundTrip(r)
	})
}

// EB-022: mark_ready compares ci_green with what the forge adapter itself says,
// so both must read only the newest run of each check. #189's cancelled "PR
// title" run was replaced by a green one; a pull request that changes the
// verifier is still marked ready. The forge here is the real adapter, so its
// check state is computed rather than given.
func TestMarkReadyAcceptsAVerifierChangeWhenACancelledRunWasReplaced(t *testing.T) {
	pull := func(number int, ref, sha string, draft bool) map[string]any {
		return map[string]any{"number": number, "node_id": "PR_" + sha, "draft": draft, "body": groupBody,
			"head": map[string]any{"ref": ref, "sha": sha}, "base": map[string]any{"ref": "main"}}
	}
	// Newest first, so reading the list's last run of a check is not enough.
	runs := map[string][]map[string]any{}
	for _, c := range recordedChecks() {
		runs[c.HeadSHA] = append([]map[string]any{{"id": c.ID, "name": c.Name, "head_sha": c.HeadSHA,
			"status": c.Status, "conclusion": c.Conclusion}}, runs[c.HeadSHA]...)
	}
	var markedReady int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reply any = map[string]any{}
		path := r.URL.Path
		switch {
		case r.Method == http.MethodPost && path == "/graphql":
			markedReady++
		case r.Method == http.MethodPatch && path == "/repos/acme/widgets/pulls/201":
		case path == "/repos/acme/widgets/pulls" && r.URL.Query().Get("state") == "open":
			reply = []any{pull(201, streamBranch, "c2", true), pull(189, "karakuri/phase-41-step-09", "h189", false)}
		case path == "/repos/acme/widgets/pulls":
			merged := pull(187, "karakuri/phase-41", "h187", false)
			merged["merged_at"] = "2026-10-16T09:00:00Z"
			reply = []any{merged}
		case path == "/repos/acme/widgets/pulls/201":
			reply = pull(201, streamBranch, "c2", true)
		case path == "/repos/acme/widgets/pulls/201/files":
			reply = []any{map[string]any{"filename": verifierFile}}
		case strings.HasSuffix(path, "/check-runs"):
			sha := strings.TrimSuffix(strings.TrimPrefix(path, "/repos/acme/widgets/commits/"), "/check-runs")
			reply = map[string]any{"total_count": len(runs[sha]), "check_runs": runs[sha]}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
		_ = json.NewEncoder(w).Encode(reply)
	}))
	t.Cleanup(srv.Close)
	sendGitHubTo(t, srv)

	env := &gitEnv{id: EnvGit, vc: versioncontrol.NewGitHub("t", "acme/widgets"), verifiers: forgeVerifiers}
	res, err := env.Act(context.Background(), environment.Action{CapabilityID: capMarkReady,
		Params: map[string]any{"branch": streamBranch, "repo": "acme/widgets"}})
	if err != nil {
		t.Fatalf("act %s: %v", capMarkReady, err)
	}
	if !res.Success {
		t.Errorf("Success = false (error %q), want the pull request marked ready", res.Error)
	}
	if markedReady != 1 {
		t.Errorf("the forge was asked to mark ready %d times, want once", markedReady)
	}
}
