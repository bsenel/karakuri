package versioncontrol

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A head in another repository, or in one that no longer exists, is a fork's.
func TestListPRsMarksAHeadFromAnotherRepository(t *testing.T) {
	const list = `[
		{"number":1,"head":{"ref":"karakuri/ux-a","repo":{"full_name":"acme/api"}},"base":{"ref":"main","repo":{"full_name":"acme/api"}}},
		{"number":2,"head":{"ref":"main","repo":{"full_name":"stranger/api"}},"base":{"ref":"main","repo":{"full_name":"acme/api"}}},
		{"number":3,"head":{"ref":"main","repo":null},"base":{"ref":"main","repo":{"full_name":"acme/api"}}}
	]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/pulls") {
			_, _ = w.Write([]byte(list))
			return
		}
		_, _ = w.Write([]byte(`{"check_runs":[]}`))
	}))
	defer srv.Close()
	g := NewGitHub("t", "acme/api")
	g.client = &http.Client{Transport: toServer{srv}}

	got, err := g.ListPRs(t.Context(), "", time.Time{})
	if err != nil {
		t.Fatalf("ListPRs: %v", err)
	}
	want := []bool{false, true, true}
	if len(got) != len(want) {
		t.Fatalf("got %d pull requests, want %d", len(got), len(want))
	}
	for i, pr := range got {
		if pr.FromFork != want[i] {
			t.Errorf("#%d FromFork = %v, want %v", pr.Number, pr.FromFork, want[i])
		}
	}
}
