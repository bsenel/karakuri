package software

// The earliest filing of an entry is read however many pull requests were
// updated after it (review of #403). The forge is the real GitHub adapter
// against pages answered the way GitHub answers them.

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// githubWith is the GitHub adapter over pulls, which are all merged, newest
// first by both creation and update, with roadmap at every ref.
func githubWith(t *testing.T, pulls []map[string]any, roadmap string) versioncontrol.VersionControlAdapter {
	t.Helper()
	answer := func(u *url.URL) any {
		switch {
		case strings.Contains(u.Path, "/check-runs"):
			return map[string]any{"check_runs": []any{}}
		case strings.Contains(u.Path, "/contents/"):
			return map[string]any{"type": "file", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(roadmap))}
		}
		q := u.Query()
		listed := pulls
		if q.Get("state") == "open" {
			listed = nil
		}
		size, _ := strconv.Atoi(q.Get("per_page"))
		page, _ := strconv.Atoi(q.Get("page"))
		from := min((max(page, 1)-1)*size, len(listed))
		return slices.Concat([]map[string]any{}, listed[from:min(from+size, len(listed))])
	}
	// The adapter's client has no transport of its own, so it uses this one.
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		body, err := json.Marshal(answer(r.URL))
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})
	return versioncontrol.NewGitHub("t", "acme/api", "bot")
}

func mergedPull(number int, branch, body string) map[string]any {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(number) * time.Hour)
	return map[string]any{
		"number": number, "body": body, "created_at": at, "updated_at": at, "merged_at": at,
		"head": map[string]any{"ref": branch}, "user": map[string]any{"login": "bot"},
	}
}

func TestAnEntrysFirstFilingIsReadPastTheNewestPage(t *testing.T) {
	done := backlogRoadmap("EB-030", "Completed")
	const branch = "karakuri/tech-backlog-2026-11-01"
	first := mergedPull(1, branch, entryMarker("verify_failed", verifyEvidence, "EB-030"))
	var newer []map[string]any
	for n := 101; n > 1; n-- {
		newer = append(newer, mergedPull(n, "karakuri/ux-2026-11-02", ""))
	}
	later := mergedPull(102, branch, entryMarker("verify_failed", verifyEvidence.Add(time.Hour), "EB-030"))

	for name, pulls := range map[string][]map[string]any{
		"only the first filing":            slices.Concat(newer, []map[string]any{first}),
		"a later filing of the same entry": slices.Concat([]map[string]any{later}, newer, []map[string]any{first}),
	} {
		t.Run(name, func(t *testing.T) {
			obs := observeBuilt(t, handedStates(), githubWith(t, pulls, done), builtCommit)
			wantResolved(t, obs, map[string]time.Time{"verify_failed": verifyEvidence})
		})
	}
}
