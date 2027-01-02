package reconcile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// EB-029: one item posted several times at one head is one item. A row that
// names nothing cannot be told apart, so each counts (full_pass_test.go and
// head_moved_test.go write such rows).
func TestTheAllowanceCountsDistinctItems(t *testing.T) {
	cases := []struct {
		name  string
		items [queueLimit]string
		spent bool
	}{
		{"one item three times", [queueLimit]string{"a", "a", "a"}, false},
		{"one of two items twice", [queueLimit]string{"a", "a", "b"}, false},
		{"three items", [queueLimit]string{"a", "b", "c"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := newQueue(t, true, Config{})
			q.actedOn = func(_, i int) (string, string) { return tc.items[i], "h1" }
			q.first()

			o := latestOutcome(t, q.f, q.obj.ID)
			if got := o.Ending == endingPassAllowanceSpent; got != tc.spent {
				t.Errorf("ending = %q, want a full pass: %v", o.Ending, tc.spent)
			}
		})
	}
}

// failingAudit is a store whose audit log cannot answer the reads fails picks.
type failingAudit struct {
	storage.StorageAdapter
	fails  func(storage.ToolEventFilter) bool
	failed *atomic.Int32
}

func (s failingAudit) ListToolEvents(ctx context.Context, f storage.ToolEventFilter) ([]storage.ToolEvent, error) {
	if s.fails(f) {
		s.failed.Add(1)
		return nil, errors.New("the audit log cannot be read")
	}
	return s.StorageAdapter.ListToolEvents(ctx, f)
}

// A full pass whose rows cannot be read counts as it did before EB-029.
func TestAPassWhoseAuditRowsCannotBeReadCountsAsAnyOther(t *testing.T) {
	cases := []struct {
		name  string
		fails func(storage.ToolEventFilter) bool
	}{
		// The first read of the pass's own rows; the attempt's read of them
		// asks for the oldest first.
		{"what the pass did", func(f storage.ToolEventFilter) bool {
			return f.CreatedAtSince != nil && !f.OldestFirst
		}},
		{"only what earlier passes did", func(f storage.ToolEventFilter) bool {
			return f.CreatedAtSince == nil && f.CreatedAtBefore != nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := newQueue(t, true, Config{})
			failed := &atomic.Int32{}
			q.f.svc.store = failingAudit{StorageAdapter: q.f.svc.store, fails: tc.fails, failed: failed}
			q.first()

			if failed.Load() == 0 {
				t.Fatal("the read under test was never made")
			}
			if o := latestOutcome(t, q.f, q.obj.ID); o.Ending != "" {
				t.Errorf("ending = %q, want none", o.Ending)
			}
			wantBlockers(t, q.state(), reconcile.Blocker{
				Kind: reconcile.BlockerVerifyFailed, Subject: queueCriterion, Count: 1,
			})
		})
	}
}

// steppingPlanner plans one item and the verifier first, then two more items
// and no verifier.
type steppingPlanner struct {
	remedyPlanner
	calls *atomic.Int32
}

func (p steppingPlanner) plan() string {
	action := func(capID capability.CapabilityID, item, dependsOn string) string {
		return fmt.Sprintf(`{"capability":%q,"env_id":"test.env.queue","params":{"item":%q},"depends_on":%s,"reason":"r"}`,
			capID, item, dependsOn)
	}
	actions := []string{action(queueAct, "a", "[]"), action(queueVerifier, "", "[0]")}
	if p.calls.Add(1) > 1 {
		actions = []string{action(queueAct, "b", "[]"), action(queueAct, "c", "[]")}
	}
	return `{"actions":[` + strings.Join(actions, ",") + `],"confidence":0.95,"reasoning":"r"}`
}

func (p steppingPlanner) Complete(context.Context, llm.CompletionRequest) (llm.CompletionResponse, error) {
	return llm.CompletionResponse{Content: p.plan(), TokensUsed: 10}, nil
}

func (p steppingPlanner) Stream(context.Context, llm.CompletionRequest) (<-chan llm.CompletionChunk, error) {
	ch := make(chan llm.CompletionChunk, 1)
	ch <- llm.CompletionChunk{Content: p.plan(), Done: true}
	close(ch)
	return ch, nil
}

// The verifier of an earlier iteration is not the last one's answer: three
// successes and no moved head, with none planned at the end, is no full pass.
func TestAPassWhoseLastIterationPlansNoVerifierIsNotFull(t *testing.T) {
	f := newFixture(t, Config{})
	f.svc.now = time.Now
	reg := domain.NewRegistry()
	if err := reg.Register(context.Background(), &queuePack{limitsPack{templates: []objective.Template{{
		ID: "test.objective.queue", Title: "queue", Domain: "test",
		PassAllowance: &objective.PassAllowance{
			Verifier: queueVerifier, Capabilities: []capability.CapabilityID{queueAct}, Limit: queueLimit,
		},
	}}}}, domain.Config{}); err != nil {
		t.Fatalf("register pack: %v", err)
	}
	f.svc.domReg = reg
	useRealLoopIn(t, f, steppingPlanner{calls: &atomic.Int32{}}, environment.Factory{
		EnvID: "test.env.queue", Domain: "test",
		Serves: []capability.CapabilityID{queueAct, queueVerifier},
		Build:  func(environment.BuildContext) (environment.Environment, error) { return queueEnv{}, nil },
	})
	f.use(t, map[string]string{"git": "aaa"})
	obj := f.declare(t, objective.Objective{
		TemplateID:      "test.objective.queue",
		Status:          objective.StatusActive,
		Cadence:         &objective.Cadence{Every: "1h"},
		Autonomy:        &objective.Autonomy{Level: objective.AutonomyAct, Ceiling: objective.AutonomyAct},
		MaxIterations:   2,
		SuccessCriteria: []objective.Criterion{{ID: queueCriterion, Verifier: queueVerifier}},
	})

	f.pass(t, obj.ID, reconcile.TriggerManual)

	events, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{ObjectiveID: string(obj.ID)})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	items, verified := 0, 0
	for _, e := range events {
		if e.Kind != storage.ToolEventExecute {
			continue
		}
		switch e.Capability {
		case string(queueAct):
			items++
		case string(queueVerifier):
			verified++
		}
	}
	if items != queueLimit || verified != 1 {
		t.Fatalf("the pass handled %d items and verified %d times, want %d and 1: %+v", items, verified, queueLimit, events)
	}
	o := latestOutcome(t, f, obj.ID)
	if o.Ending == endingPassAllowanceSpent {
		t.Errorf("ending = %q (criteria %+v), want a pass that counts as it did", o.Ending, o.Criteria)
	}
}
