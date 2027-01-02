package reconcile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// EB-029: an item refused only because its head moved uses one of the pass's
// allowance and is not a failure, as long as the pass also handled one. The new
// head is an item the pass never reached.

// passRows is what one pass's audit log holds beside its criterion.
type passRows struct {
	ok, moved, failed int
	// otherFailed is a failed action of a capability the allowance does not list.
	otherFailed int
}

// How the declared verifier's criterion was settled.
var (
	verifierNotMet = objective.Criterion{
		State: objective.CriterionNotMet, Settlement: objective.SettledVerifierRan,
	}
	// A verifier skipped behind a failed action, or never planned, writes no
	// audit row.
	verifierDidNotRun = objective.Criterion{
		State: objective.CriterionInconclusive, Reason: objective.ReasonNotRun,
		Settlement: objective.SettledVerifierNeverRan,
	}
	verifierCouldNotRead = objective.Criterion{
		State: objective.CriterionInconclusive, Reason: objective.ReasonVerifierError,
		Settlement: objective.SettledVerifierRan,
	}
)

// settles makes the next pass write these rows and settle the verifier's
// criterion as verify.
func (q *queue) settles(rows passRows, verify objective.Criterion, more ...objective.Criterion) {
	verify.ID, verify.Verifier = queueCriterion, queueVerifier
	q.f.loops.onRun = func() {
		save := func(capID capability.CapabilityID, success, moved bool) {
			q.rows++
			if err := q.f.store.SaveToolEvent(context.Background(), storage.ToolEvent{
				ID: fmt.Sprintf("row-%d", q.rows), ObjectiveID: string(q.obj.ID),
				Capability: string(capID), Kind: storage.ToolEventExecute,
				Success: success, HeadMoved: moved, CreatedAt: q.f.clock,
			}); err != nil {
				q.t.Errorf("save audit row: %v", err)
			}
		}
		for range rows.ok {
			save(queueAct, true, false)
		}
		for range rows.moved {
			save(queueActOther, false, true)
		}
		for range rows.failed {
			save(queueAct, false, false)
		}
		for range rows.otherFailed {
			save("test.act.unlisted", false, false)
		}
		if verify.Settlement == objective.SettledVerifierRan {
			save(queueVerifier, verify.State == objective.CriterionMet, false)
		}
		q.f.loops.mu.Lock()
		defer q.f.loops.mu.Unlock()
		q.f.loops.status, q.f.loops.criteriaMet = objective.StatusFailed, 0
		q.f.loops.criteria = append([]objective.Criterion{verify}, more...)
	}
}

func wantProgress(t *testing.T, q *queue, now time.Time) {
	t.Helper()
	o := latestOutcome(t, q.f, q.obj.ID)
	if o.Ending != endingPassAllowanceSpent || o.Inconclusive {
		t.Errorf("ending = %q, inconclusive = %v, want %q and conclusive", o.Ending, o.Inconclusive, endingPassAllowanceSpent)
	}
	wantNoFailedPass(t, q)
	latest := now.Add(q.f.svc.cfg.DefaultMinInterval)
	if due := q.state().NextDueAt; due == nil || due.After(latest) {
		t.Errorf("next due = %v, want no later than %v, not the cadence's slot", due, latest)
	}
}

func TestAReviewRefusedForAMovedHeadUsesTheAllowance(t *testing.T) {
	otherNotMet := objective.Criterion{ID: "something-else", State: objective.CriterionNotMet}
	cases := []struct {
		name     string
		rows     passRows
		verify   objective.Criterion
		more     []objective.Criterion
		progress bool
	}{
		{name: "two done and one moved", rows: passRows{ok: 2, moved: 1}, verify: verifierNotMet, progress: true},
		{name: "one done and two moved", rows: passRows{ok: 1, moved: 2}, verify: verifierNotMet, progress: true},
		{name: "none done and three moved", rows: passRows{moved: 3}, verify: verifierNotMet},
		{name: "one failed for another reason", rows: passRows{ok: 2, moved: 1, failed: 1}, verify: verifierNotMet},
		{name: "one done and one moved under the limit", rows: passRows{ok: 1, moved: 1}, verify: verifierNotMet},

		{name: "not run: two done and one moved", rows: passRows{ok: 2, moved: 1}, verify: verifierDidNotRun, progress: true},
		{name: "not run: none done and three moved", rows: passRows{moved: 3}, verify: verifierDidNotRun},
		{name: "not run: one failed for another reason", rows: passRows{ok: 2, moved: 1, failed: 1}, verify: verifierDidNotRun},
		{name: "not run: another capability failed", rows: passRows{ok: 2, moved: 1, otherFailed: 1}, verify: verifierDidNotRun},
		{name: "not run: under the limit", rows: passRows{ok: 1, moved: 1}, verify: verifierDidNotRun},
		// Nothing proves that anything still waits.
		{name: "not run: nothing moved", rows: passRows{ok: 3}, verify: verifierDidNotRun},
		{name: "not run: another criterion not met", rows: passRows{ok: 2, moved: 1}, verify: verifierDidNotRun, more: []objective.Criterion{otherNotMet}},

		{name: "the verifier could not read", rows: passRows{ok: 2, moved: 1}, verify: verifierCouldNotRead},
		{name: "the verifier could not read a full pass", rows: passRows{ok: 3}, verify: verifierCouldNotRead},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := newQueue(t, true, Config{})
			q.settles(tc.rows, tc.verify, tc.more...)
			q.first()

			if tc.progress {
				wantProgress(t, q, q.f.clock)
				return
			}
			o := latestOutcome(t, q.f, q.obj.ID)
			if o.Ending == endingPassAllowanceSpent {
				t.Errorf("ending = %q, want a pass that counts as it did", o.Ending)
			}
		})
	}
}

// ── one whole pass through the real loop ──────────────────────────────────

// movingPlanner plans three items and the verifier, which waits on dependsOn.
type movingPlanner struct {
	remedyPlanner
	items     []string
	dependsOn string
}

func (p movingPlanner) plan() string {
	var actions []string
	for _, item := range p.items {
		actions = append(actions, fmt.Sprintf(
			`{"capability":%q,"env_id":"test.env.queue","params":{"item":%q},"depends_on":[],"reason":"r"}`, queueAct, item))
	}
	actions = append(actions, fmt.Sprintf(
		`{"capability":%q,"env_id":"test.env.queue","depends_on":%s,"reason":"r"}`, queueVerifier, p.dependsOn))
	return `{"actions":[` + strings.Join(actions, ",") + `],"confidence":0.95,"reasoning":"r"}`
}

func (p movingPlanner) Complete(context.Context, llm.CompletionRequest) (llm.CompletionResponse, error) {
	return llm.CompletionResponse{Content: p.plan(), TokensUsed: 10}, nil
}

func (p movingPlanner) Stream(context.Context, llm.CompletionRequest) (<-chan llm.CompletionChunk, error) {
	ch := make(chan llm.CompletionChunk, 1)
	ch <- llm.CompletionChunk{Content: p.plan(), Done: true}
	close(ch)
	return ch, nil
}

// queuePack is limitsPack with an agent that may act without asking.
type queuePack struct{ limitsPack }

func (*queuePack) AgentDefinitions() []coreagent.Definition {
	return []coreagent.Definition{{
		ID: "test-agent", Domain: "test", ReasoningStrategy: coreagent.ReasoningReAct,
		Authority: coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions},
	}}
}

// queueEnv handles an item as its name says. Its verifier finds that items
// wait, unless unreadable is set.
type queueEnv struct {
	okEnv
	unreadable bool
}

func (queueEnv) ID() environment.EnvironmentID { return "test.env.queue" }

func (e queueEnv) Act(_ context.Context, a environment.Action) (environment.ActionResult, error) {
	if a.CapabilityID == queueVerifier {
		if e.unreadable {
			return environment.ActionResult{}, errors.New("the forge cannot be read")
		}
		return environment.ActionResult{Success: false, Error: "items wait"}, nil
	}
	switch a.Params["item"] {
	case "moved":
		return environment.ActionResult{Success: false, HeadMoved: true, Error: "the head moved"}, nil
	case "failed":
		return environment.ActionResult{Success: false, Error: "the forge refused it"}, nil
	}
	return environment.ActionResult{Success: true}, nil
}

func TestAWholePassWithAMovedHeadThroughTheRealLoop(t *testing.T) {
	cases := []struct {
		name     string
		planner  movingPlanner
		env      queueEnv
		progress bool
	}{
		{
			name:     "the verifier waits on all three",
			planner:  movingPlanner{items: []string{"a", "b", "moved"}, dependsOn: "[0,1,2]"},
			progress: true,
		},
		{
			name:     "the verifier waits on none",
			planner:  movingPlanner{items: []string{"a", "b", "moved"}, dependsOn: "[]"},
			progress: true,
		},
		{
			name:    "one failed for another reason",
			planner: movingPlanner{items: []string{"a", "failed", "moved"}, dependsOn: "[0,1,2]"},
		},
		{
			name:    "the verifier ran and could not read",
			planner: movingPlanner{items: []string{"a", "b", "moved"}, dependsOn: "[0,1]"},
			env:     queueEnv{unreadable: true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, Config{})
			// The gateway dates its audit rows by the wall clock, and a pass
			// reads the rows written while it ran.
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
			useRealLoopIn(t, f, tc.planner, environment.Factory{
				EnvID: "test.env.queue", Domain: "test",
				Serves: []capability.CapabilityID{queueAct, queueVerifier},
				Build:  func(environment.BuildContext) (environment.Environment, error) { return tc.env, nil },
			})
			f.use(t, map[string]string{"git": "aaa"})
			obj := f.declare(t, objective.Objective{
				TemplateID:      "test.objective.queue",
				Status:          objective.StatusActive,
				Cadence:         &objective.Cadence{Every: "1h"},
				Autonomy:        &objective.Autonomy{Level: objective.AutonomyAct, Ceiling: objective.AutonomyAct},
				MaxIterations:   1,
				SuccessCriteria: []objective.Criterion{{ID: queueCriterion, Verifier: queueVerifier}},
			})

			f.pass(t, obj.ID, reconcile.TriggerManual)
			after := time.Now()

			// The plan ran: three items, each with its row.
			events, err := f.store.ListToolEvents(context.Background(), storage.ToolEventFilter{ObjectiveID: string(obj.ID)})
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			items := 0
			for _, e := range events {
				if e.Kind == storage.ToolEventExecute && e.Capability == string(queueAct) {
					items++
				}
			}
			if items != len(tc.planner.items) {
				t.Fatalf("the pass handled %d items, want %d: %+v", items, len(tc.planner.items), events)
			}

			q := &queue{f: f, obj: obj, t: t}
			if tc.progress {
				wantProgress(t, q, after)
				return
			}
			if o := latestOutcome(t, f, obj.ID); o.Ending == endingPassAllowanceSpent {
				t.Errorf("ending = %q, want a pass that counts as it did", o.Ending)
			}
		})
	}
}
