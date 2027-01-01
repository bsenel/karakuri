package versioncontrol

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// listedRun is one check run as the fake forge reports it.
type listedRun struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
}

// listedCheckState reads the check state and failing check names of the one pull
// request a fake forge lists, whose head carries runs in the order given.
func listedCheckState(t *testing.T, runs []listedRun) (string, []string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/commits/c2/check-runs") {
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": len(runs), "check_runs": runs})
			return
		}
		_, _ = w.Write([]byte(`[{"number":7,"head":{"ref":"karakuri/ux","sha":"c2"},"user":{"login":"x"}}]`))
	}))
	defer srv.Close()
	g := NewGitHub("t", "acme/api")
	g.client = &http.Client{Transport: toServer{srv}}

	prs, err := g.ListPRs(context.Background(), "", time.Time{})
	if err != nil || len(prs) != 1 {
		t.Fatalf("prs %v, err %v", prs, err)
	}
	return prs[0].CheckState, prs[0].FailingChecks
}

// A check is what its newest run says, the one with the highest ID, wherever the
// forge puts it in the list (EB-022). Each case is tried in both list orders.
func TestListPRsCheckStateReadsTheNewestRunOfEachCheck(t *testing.T) {
	done := func(id int64, name, conclusion string) listedRun {
		return listedRun{ID: id, Name: name, Status: "completed", Conclusion: conclusion}
	}
	for _, tc := range []struct {
		name    string
		runs    []listedRun
		state   string
		failing []string
	}{
		{"a cancelled run replaced by a successful one",
			[]listedRun{done(2, "PR title", "success"), done(1, "PR title", "cancelled")},
			"success", nil},
		{"a successful run replaced by a failed one",
			[]listedRun{done(2, "build", "failure"), done(1, "build", "success")},
			"failure", []string{"build"}},
		{"a cancelled run with no later one",
			[]listedRun{done(1, "PR title", "cancelled")},
			"failure", []string{"PR title"}},
		{"two different checks do not hide each other",
			[]listedRun{done(2, "test", "success"), done(1, "build", "failure")},
			"failure", []string{"build"}},
		{"a failing check wins over a pending one",
			[]listedRun{{ID: 2, Name: "test", Status: "in_progress"}, done(1, "build", "failure")},
			"failure", []string{"build"}},
		{"a failed run replaced by one still running",
			[]listedRun{{ID: 2, Name: "build", Status: "in_progress"}, done(1, "build", "failure")},
			"pending", nil},
		{"a cancelled run replaced by one still running",
			[]listedRun{{ID: 2, Name: "PR title", Status: "in_progress"}, done(1, "PR title", "cancelled")},
			"pending", nil},
	} {
		reversed := slices.Clone(tc.runs)
		slices.Reverse(reversed)
		for order, runs := range map[string][]listedRun{"as listed": tc.runs, "reversed": reversed} {
			t.Run(tc.name+"/"+order, func(t *testing.T) {
				state, failing := listedCheckState(t, runs)
				if state != tc.state || !slices.Equal(failing, tc.failing) {
					t.Errorf("state %q failing %q, want %q %q", state, failing, tc.state, tc.failing)
				}
			})
		}
	}
}
