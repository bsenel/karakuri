package versioncontrol

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// pagedPulls serves count pull requests, newest first, a page at a time. The
// branch of each is what branch returns for its number. The page numbered fail
// answers 500. A read of check runs is counted.
type pagedPulls struct {
	count  int
	branch func(n int) string
	fail   int
	checks int
	query  string
}

func (p *pagedPulls) start(t *testing.T) *GitHub {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/check-runs") {
			p.checks++
			_, _ = w.Write([]byte(`{"check_runs":[]}`))
			return
		}
		q := r.URL.Query()
		p.query = r.URL.RawQuery
		page, _ := strconv.Atoi(q.Get("page"))
		page = max(page, 1)
		if page == p.fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"boom"}`))
			return
		}
		size, _ := strconv.Atoi(q.Get("per_page"))
		var rows []string
		for i := (page - 1) * size; i < min(page*size, p.count); i++ {
			n := p.count - i
			rows = append(rows, fmt.Sprintf(`{"number":%d,"body":"b%d","updated_at":"2026-11-20T10:00:00Z","head":{"ref":%q,"sha":"h%d"},"user":{"login":"bot"}}`, n, n, p.branch(n), n))
		}
		_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))
	}))
	t.Cleanup(srv.Close)
	g := NewGitHub("t", "acme/api", "bot")
	g.client = &http.Client{Transport: toServer{srv}}
	return g
}

func numbersOf(prs []PRSummary) []int {
	var out []int
	for _, pr := range prs {
		out = append(out, pr.Number)
	}
	return out
}

// The oldest match is on the last page of a history longer than a page; other
// branches are left out, and no check run is read.
func TestListPRsFromReadsEveryPageAndNoCheckRuns(t *testing.T) {
	p := &pagedPulls{count: 250, branch: func(n int) string {
		switch n {
		case 1, 240:
			return "karakuri/tech-backlog-x"
		case 2:
			return "not/karakuri/tech-backlog-x"
		}
		return "karakuri/ux-x"
	}}
	got, err := p.start(t).ListPRsFrom(t.Context(), "", "karakuri/tech-backlog-")
	if err != nil {
		t.Fatalf("ListPRsFrom: %v", err)
	}
	if want := []int{240, 1}; !slices.Equal(numbersOf(got), want) {
		t.Fatalf("pull requests = %v, want %v", numbersOf(got), want)
	}
	if pr := got[1]; pr.Body != "b1" || !pr.OwnAuthor || pr.HeadSHA != "h1" || pr.CheckState != "" {
		t.Errorf("pull request 1 = %+v", pr)
	}
	if p.checks != 0 {
		t.Errorf("%d check-run requests, want none", p.checks)
	}
	for _, want := range []string{"state=all", "sort=created", "direction=desc", "per_page=100"} {
		if !strings.Contains(p.query, want) {
			t.Errorf("query %q does not hold %q", p.query, want)
		}
	}
}

// A page that cannot be read, or a list with no end inside the bound, is an
// error and never a cut list.
func TestAPullRequestListIsNeverCut(t *testing.T) {
	other := func(int) string { return "b" }
	for name, p := range map[string]*pagedPulls{
		"the second page fails": {count: 150, branch: other, fail: 2},
		"past the page limit":   {count: pullsMaxPages * 100, branch: other},
	} {
		t.Run(name, func(t *testing.T) {
			g := p.start(t)
			if got, err := g.ListPRsFrom(t.Context(), "", ""); err == nil {
				t.Errorf("ListPRsFrom returned %d pull requests and no error", len(got))
			}
			if got, err := g.ListPRs(t.Context(), "", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); err == nil {
				t.Errorf("ListPRs returned %d pull requests and no error", len(got))
			}
		})
	}
}

// An open pull request past the first page is still listed, and since still
// leaves out what was last updated before it.
func TestListPRsReadsEveryOpenPage(t *testing.T) {
	p := &pagedPulls{count: 120, branch: func(int) string { return "b" }}
	g := p.start(t)
	got, err := g.ListPRs(t.Context(), "", time.Time{})
	if err != nil || len(got) != 120 || got[119].Number != 1 {
		t.Fatalf("%d pull requests, err %v; want all 120", len(got), err)
	}
	if !strings.Contains(p.query, "state=open") {
		t.Errorf("query %q does not ask for open pull requests", p.query)
	}
	got, err = g.ListPRs(t.Context(), "", time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC))
	if err != nil || len(got) != 0 {
		t.Errorf("since after every update: %v, err %v", numbersOf(got), err)
	}
}

func TestNoOpListPRsFromIsUnsupported(t *testing.T) {
	if _, err := NewNoOp().ListPRsFrom(t.Context(), "", "b"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
}
