package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	domainsw "github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	featurereport "github.com/bsenel/karakuri/internal/feature/report"
	"github.com/bsenel/karakuri/internal/platform/storage"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

const (
	tickedText = "every item is ticked and every check is green, and it is still a draft"
	refusal    = domainsw.CapMarkReady + ": could not mark pull request 11 ready: the server refused it"
)

// rowsAt stamps every audit row the gateway writes with at, which is all that
// differs from what the running loop stores.
type rowsAt struct {
	storage.StorageAdapter
	at time.Time
}

func (r rowsAt) SaveToolEvent(ctx context.Context, e storage.ToolEvent) error {
	e.CreatedAt = r.at
	return r.StorageAdapter.SaveToolEvent(ctx, e)
}

// markedReady records one mark_ready call through the gateway, as the loop's
// act step does. An empty failure is a success.
func markedReady(t *testing.T, store storage.StorageAdapter, objectiveID, branch string, at time.Time, failure string) {
	t.Helper()
	markedReadyWith(t, store, objectiveID, branch, at, failure, nil)
}

// markedReadyWith is markedReady with what the action reported beside its error.
func markedReadyWith(t *testing.T, store storage.StorageAdapter, objectiveID, branch string, at time.Time, failure string, delta map[string]any) {
	t.Helper()
	markedReadyCall(t, store, objectiveID, map[string]any{"branch": branch}, at, failure, delta)
}

// markedReadyCall is markedReadyWith with the call's params as they came.
func markedReadyCall(t *testing.T, store storage.StorageAdapter, objectiveID string, params map[string]any, at time.Time, failure string, delta map[string]any) {
	t.Helper()
	g := gateway.New(rowsAt{store, at}, karakuriquota.Deps{}, nil)
	_, err := g.Call(context.Background(), gateway.Call{
		Caller: gateway.CallerLoop, TwinID: "twin-1", ObjectiveID: objectiveID,
		Capability: domainsw.CapMarkReady, Unrouted: true,
		Params: params,
	}, func(context.Context) (environment.ActionResult, error) {
		return environment.ActionResult{Success: failure == "", Error: failure, StateDelta: delta}, nil
	})
	if err != nil {
		t.Fatalf("record mark_ready: %v", err)
	}
	rows, err := store.ListToolEvents(context.Background(), storage.ToolEventFilter{ObjectiveID: objectiveID})
	if err != nil || len(rows) == 0 {
		t.Fatalf("the mark_ready row was not written: %v", err)
	}
}

// auditReads counts the reads of the audit log and fails them with err.
type auditReads struct {
	storage.StorageAdapter
	n   *int
	err error
}

func (a auditReads) ListToolEvents(ctx context.Context, f storage.ToolEventFilter) ([]storage.ToolEvent, error) {
	*a.n++
	if a.err != nil {
		return nil, a.err
	}
	return a.StorageAdapter.ListToolEvents(ctx, f)
}

// waitingDraft reads the one draft of waitingForge, its body replaced by body.
func waitingDraft(t *testing.T, store storage.StorageAdapter, pushed time.Time, body string) featurereport.StreamProposal {
	t.Helper()
	f := waitingForge(pushed)
	f.prs[0].Body = body
	got, err := streamPullRequests{store: store, tools: registryWith(f)}.StreamProposals(context.Background(), "twin-1")
	if err != nil {
		t.Fatalf("StreamProposals: %v", err)
	}
	if len(got) != 1 || got[0].WaitingSince.IsZero() {
		t.Fatalf("got %+v, want the one waiting draft", got)
	}
	return got[0]
}

// EB-027: when every item is ticked, what holds the draft is the refusal of
// mark_ready, read from the audit log.
func TestStreamPullRequestsGiveTheRefusalOfMarkReady(t *testing.T) {
	pushed := time.Now().UTC().Add(-48 * time.Hour)
	const branch, obj = "karakuri/ux-copy", "obj-ux"
	type row struct {
		objective, branch string
		at                time.Time
		failure           string
	}
	after, later := pushed.Add(time.Hour), pushed.Add(2*time.Hour)
	for name, tc := range map[string]struct {
		rows []row
		want string
	}{
		"the newest row failed": {[]row{{obj, branch, after, refusal}}, refusal},
		"a failure after a success": {
			[]row{{obj, branch, after, ""}, {obj, branch, later, refusal}}, refusal,
		},
		"the newest of two failures": {
			[]row{{obj, branch, after, "an older refusal"}, {obj, branch, later, refusal}}, refusal,
		},
		"another branch's newer success does not hide it": {
			[]row{{obj, branch, after, refusal}, {obj, "karakuri/ux-other", later, ""}}, refusal,
		},
		"flattened to one line": {
			[]row{{obj, branch, after, "refused:\n\tthe server\r\nsaid   no\n"}}, "refused: the server said no",
		},
		"no row":                       {nil, tickedText},
		"a success after a failure":    {[]row{{obj, branch, after, refusal}, {obj, branch, later, ""}}, tickedText},
		"another branch":               {[]row{{obj, "karakuri/ux-other", after, refusal}}, tickedText},
		"older than the newest commit": {[]row{{obj, branch, pushed.Add(-time.Hour), refusal}}, tickedText},
		"another stream's objective":   {[]row{{"obj-delivery", branch, after, refusal}}, tickedText},
	} {
		t.Run(name, func(t *testing.T) {
			store := seedStreams(t)
			for _, r := range tc.rows {
				markedReady(t, store, r.objective, r.branch, r.at, r.failure)
			}
			if got := waitingDraft(t, store, pushed, "- [x] the web label\n").WaitingReason; got != tc.want {
				t.Errorf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

// A refusal for what the body lacked is out of date once every item is ticked,
// with no new commit. One that got past the checklist still stands.
func TestStreamPullRequestsDropARefusalTheBodyHasAnswered(t *testing.T) {
	pushed := time.Now().UTC().Add(-48 * time.Hour)
	for name, tc := range map[string]struct {
		delta map[string]any
		want  string
	}{
		"unticked items":     {map[string]any{"checklist_items": 1, "unticked": []string{"the web label"}}, tickedText},
		"no checklist":       {map[string]any{"checklist_items": 0, "unticked": []string(nil)}, tickedText},
		"past the checklist": {map[string]any{"checklist_items": 1, "unticked": []string(nil)}, refusal},
	} {
		t.Run(name, func(t *testing.T) {
			store := seedStreams(t)
			markedReadyWith(t, store, "obj-ux", "karakuri/ux-copy", pushed.Add(time.Hour), refusal, tc.delta)
			if got := waitingDraft(t, store, pushed, "- [x] the web label\n").WaitingReason; got != tc.want {
				t.Errorf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

// The refusal is read only for a draft whose checks were just found green, so
// one that names pending or failing checks has been answered. The delta holds
// the keys and types mark_ready writes once it has read the head's checks.
func TestStreamPullRequestsDropARefusalTheChecksHaveAnswered(t *testing.T) {
	pushed := time.Now().UTC().Add(-48 * time.Hour)
	checked := func(green, failing, pending []string) map[string]any {
		return map[string]any{
			"checklist_items": 1, "unticked": []string(nil),
			"green": green, "failing": failing, "pending": pending,
			"not_run": []string(nil), "skipped_or_neutral": []string(nil),
		}
	}
	build := []string{"build"}
	for name, tc := range map[string]struct {
		failure string
		delta   map[string]any
		want    string
	}{
		"pending checks": {domainsw.CapMarkReady + ": still pending at u1: build", checked(nil, nil, build), tickedText},
		"failing checks": {domainsw.CapMarkReady + ": failing at u1: build", checked(nil, build, nil), tickedText},
		"another reason": {refusal, checked(build, nil, nil), refusal},
	} {
		t.Run(name, func(t *testing.T) {
			store := seedStreams(t)
			markedReadyWith(t, store, "obj-ux", "karakuri/ux-copy", pushed.Add(time.Hour), tc.failure, tc.delta)
			if got := waitingDraft(t, store, pushed, "- [x] the web label\n").WaitingReason; got != tc.want {
				t.Errorf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

// A row that names no readable branch is nobody's: it is skipped, and the next
// older row of the draft's own branch decides.
func TestStreamPullRequestsSkipARowWithNoReadableBranch(t *testing.T) {
	pushed := time.Now().UTC().Add(-48 * time.Hour)
	for name, tc := range map[string]struct {
		branch any
		older  string
		want   string
	}{
		"a number, over a refusal":          {7, refusal, refusal},
		"a list, over a refusal":            {[]string{"karakuri/ux-copy"}, refusal, refusal},
		"an object, with no row of its own": {map[string]any{"name": "karakuri/ux-copy"}, "", tickedText},
	} {
		t.Run(name, func(t *testing.T) {
			store := seedStreams(t)
			if tc.older != "" {
				markedReady(t, store, "obj-ux", "karakuri/ux-copy", pushed.Add(time.Hour), tc.older)
			}
			markedReadyCall(t, store, "obj-ux", map[string]any{"branch": tc.branch},
				pushed.Add(2*time.Hour), "an odd call's refusal", nil)
			if got := waitingDraft(t, store, pushed, "- [x] the web label\n").WaitingReason; got != tc.want {
				t.Errorf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

// Blind, not quiet (AGENTS.md rule 10): a row of the draft's own branch whose
// result cannot be decoded says so, and no older row stands in for it.
func TestStreamPullRequestsSayWhenTheBranchsOwnResultCannotBeDecoded(t *testing.T) {
	pushed := time.Now().UTC().Add(-48 * time.Hour)
	store := seedStreams(t)
	markedReady(t, store, "obj-ux", "karakuri/ux-copy", pushed.Add(time.Hour), refusal)
	markedReadyWith(t, store, "obj-ux", "karakuri/ux-copy", pushed.Add(2*time.Hour), refusal,
		map[string]any{"unticked": "not a list"})
	got := waitingDraft(t, store, pushed, "- [x] the web label\n").WaitingReason
	if !strings.Contains(got, "refusal could not be read") {
		t.Errorf("reason = %q, want it to say the refusal could not be read", got)
	}
}

// The refusal is cut to one fixed length, by runes.
func TestStreamPullRequestsCutALongRefusal(t *testing.T) {
	pushed := time.Now().Add(-48 * time.Hour).UTC()
	var lengths []int
	for _, size := range []int{5000, 9000} {
		long := "refused: " + strings.Repeat("é", size)
		store := seedStreams(t)
		markedReady(t, store, "obj-ux", "karakuri/ux-copy", pushed.Add(time.Hour), long)
		got := waitingDraft(t, store, pushed, "- [x] the web label\n").WaitingReason
		n := utf8.RuneCountInString(got)
		if !strings.HasPrefix(long, got) || !utf8.ValidString(got) || n > 1000 {
			t.Fatalf("reason of %d runes = %.80q, want the start of the refusal, at most 1000 runes", n, got)
		}
		lengths = append(lengths, n)
	}
	if lengths[0] != lengths[1] {
		t.Errorf("cut to %d and %d runes, want one fixed length", lengths[0], lengths[1])
	}
}

// Blind, not quiet (AGENTS.md rule 10): an unreadable audit log keeps the draft
// listed and says so.
func TestStreamPullRequestsSayWhenTheRefusalCannotBeRead(t *testing.T) {
	var reads int
	store := auditReads{seedStreams(t), &reads, errors.New("database is locked")}
	got := waitingDraft(t, store, time.Now().Add(-48*time.Hour), "- [x] the web label\n")
	if !strings.Contains(got.WaitingReason, "refusal could not be read") {
		t.Errorf("reason = %q, want it to say the refusal could not be read", got.WaitingReason)
	}
}

// A mark_ready that failed on a read carries the same long GitHub error, and
// its status and message are kept.
func TestStreamPullRequestsKeepTheCauseOfALongRefusal(t *testing.T) {
	pushed := time.Now().Add(-48 * time.Hour).UTC()
	failure := domainsw.CapMarkReady + ": list checks at #11's head " + longHead + ": " + githubFailure
	store := seedStreams(t)
	markedReady(t, store, "obj-ux", "karakuri/ux-copy", pushed.Add(time.Hour), failure)
	if got := waitingDraft(t, store, pushed, "- [x] the web label\n").WaitingReason; !strings.Contains(got, githubCause) {
		t.Errorf("reason = %q, want it to hold %q", got, githubCause)
	}
}

// So is the cause of an audit log that cannot be read.
func TestStreamPullRequestsKeepTheCauseOfAnUnreadableAuditLog(t *testing.T) {
	var reads int
	cause := strings.Repeat("query ", 40) + "database is locked"
	store := auditReads{seedStreams(t), &reads, errors.New(cause)}
	got := waitingDraft(t, store, time.Now().Add(-48*time.Hour), "- [x] the web label\n")
	if !strings.Contains(got.WaitingReason, "database is locked") {
		t.Errorf("reason = %q, want it to keep the cause", got.WaitingReason)
	}
}

// A draft with an unticked item waits for that item: the audit log is not read.
func TestStreamPullRequestsReadNoAuditForAnUntickedDraft(t *testing.T) {
	var reads int
	store := auditReads{StorageAdapter: seedStreams(t), n: &reads}
	got := waitingDraft(t, store, time.Now().Add(-48*time.Hour), "- [x] done\n- [ ] the web label\n")
	if reads != 0 || got.WaitingReason != "the web label" {
		t.Errorf("%d audit reads and reason %q, want 0 and %q", reads, got.WaitingReason, "the web label")
	}
}
