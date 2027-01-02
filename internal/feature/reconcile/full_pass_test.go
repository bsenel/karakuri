package reconcile

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/storage"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
	"github.com/bsenel/karakuri/quota/cost"
)

// EB-029: a pass that did all it may do, and left only items it never reached,
// is progress. The pack declares the allowance on its template; what a pass did
// is read from its audit rows, and what still waits is the criterion, which the
// forge settles. No model is asked. The names below are no pack's.

const (
	queueCriterion = "queue-empty"
	queueVerifier  = capability.CapabilityID("test.verify.queue_empty")
	queueAct       = capability.CapabilityID("test.act.handle")
	queueActOther  = capability.CapabilityID("test.act.handle_plainly")
	queueLimit     = 3
)

// queue is a stream whose items wait until a pass handles them.
type queue struct {
	f       *fixture
	obj     objective.Objective
	waiting int
	// ok and failed are the actions the next pass makes of the declared
	// capabilities; ok never exceeds what waits.
	ok, failed int
	// other is a second required criterion, reported not met when set.
	other  string
	rows   int
	passes int
	// actedOn names what the i-th successful action of a pass acted on, as
	// the state delta of its audit row. Nil records none. With stuck set the
	// pass posts and leaves every item waiting.
	actedOn func(pass, i int) (item, head string)
	stuck   bool
	t       *testing.T
}

func newQueue(t *testing.T, declared bool, cfg Config) *queue {
	t.Helper()
	f := newFixture(t, cfg)
	tmpl := objective.Template{ID: "test.objective.queue", Title: "queue", Domain: "test"}
	if declared {
		tmpl.PassAllowance = &objective.PassAllowance{
			Verifier:     queueVerifier,
			Capabilities: []capability.CapabilityID{queueAct, queueActOther},
			Limit:        queueLimit,
		}
	}
	reg := domain.NewRegistry()
	if err := reg.Register(context.Background(), &limitsPack{templates: []objective.Template{tmpl}}, domain.Config{}); err != nil {
		t.Fatalf("register pack: %v", err)
	}
	f.svc.domReg = reg
	f.use(t, map[string]string{"git": "aaa"})
	obj := f.declare(t, objective.Objective{
		TwinID:     "twin-1",
		TemplateID: tmpl.ID,
		Status:     objective.StatusActive,
		Cadence:    &objective.Cadence{Every: "1h"},
		Autonomy:   &objective.Autonomy{Level: objective.AutonomyAct, Ceiling: objective.AutonomyAct},
	})
	q := &queue{f: f, obj: obj, waiting: 7, ok: queueLimit, t: t}
	f.loops.diagnosis = "items still wait"
	f.loops.onRun = q.work
	return q
}

// work is what one pass's loop does: it writes an audit row for each action and
// settles the criterion from what is left.
func (q *queue) work() {
	done := min(q.ok, q.waiting)
	if !q.stuck {
		q.waiting -= done
	}
	q.passes++
	for i := 0; i < done+q.failed; i++ {
		q.rows++
		act := queueAct
		if i%2 == 1 {
			act = queueActOther
		}
		payload := ""
		if q.actedOn != nil && i < done {
			item, head := q.actedOn(q.passes, i)
			raw, err := json.Marshal(map[string]any{"result": environment.ActionResult{
				Success: true, StateDelta: map[string]any{"item": item, "head": head},
			}})
			if err != nil {
				q.t.Errorf("marshal payload: %v", err)
			}
			payload = string(raw)
		}
		if err := q.f.store.SaveToolEvent(context.Background(), storage.ToolEvent{
			PayloadJSON: payload,
			ID:          fmt.Sprintf("row-%d", q.rows), ObjectiveID: string(q.obj.ID),
			Capability: string(act), Kind: storage.ToolEventExecute,
			Success: i < done, CreatedAt: q.f.clock,
		}); err != nil {
			q.t.Errorf("save audit row: %v", err)
		}
	}
	state, status := objective.CriterionNotMet, objective.StatusFailed
	if q.waiting == 0 && q.other == "" {
		state, status = objective.CriterionMet, objective.StatusCompleted
	}
	criteria := []objective.Criterion{{ID: queueCriterion, Verifier: queueVerifier, State: state}}
	if q.other != "" {
		criteria = append(criteria, objective.Criterion{ID: q.other, State: objective.CriterionNotMet})
	}
	q.f.loops.mu.Lock()
	defer q.f.loops.mu.Unlock()
	q.f.loops.status, q.f.loops.criteria = status, criteria
	q.f.loops.criteriaMet = 0
	if status == objective.StatusCompleted {
		q.f.loops.criteriaMet = 1
	}
}

// first runs the pass that starts a scenario.
func (q *queue) first() {
	q.t.Helper()
	q.f.pass(q.t, q.obj.ID, reconcile.TriggerManual)
}

// tick is the supervisor coming round, one deployment floor later: far less
// than the stream's cadence of an hour, so only a pass that is due runs.
func (q *queue) tick() {
	q.t.Helper()
	q.f.clock = q.f.clock.Add(q.f.svc.cfg.DefaultMinInterval)
	q.f.pass(q.t, q.obj.ID, "")
}

func (q *queue) state() reconcile.State {
	q.t.Helper()
	return q.f.state(q.t, q.obj.ID)
}

func (q *queue) attempts() int {
	q.t.Helper()
	n := 0
	for _, b := range q.state().Blockers {
		n += b.Attempts
	}
	return n
}

// wantNoFailedPass checks nothing was counted against the stream.
func wantNoFailedPass(t *testing.T, q *queue) {
	t.Helper()
	st := q.state()
	if st.Paused {
		t.Errorf("paused (%s), want the stream running", st.PausedReason)
	}
	if st.ConsecutiveFailures != 0 {
		t.Errorf("consecutive_failures = %d, want 0", st.ConsecutiveFailures)
	}
	if n := q.attempts(); n != 0 {
		t.Errorf("failed attempts = %d, want 0", n)
	}
	if len(st.Blockers) != 0 {
		t.Errorf("blockers = %+v, want none", st.Blockers)
	}
	if len(st.Handovers) != 0 {
		t.Errorf("handovers = %+v, want none", st.Handovers)
	}
	if o := latestOutcome(t, q.f, q.obj.ID); o.Failed() {
		t.Errorf("the pass is filed as failed: %q", o.Error)
	}
}

// The row's first check: seven wait and a pass handles three.
func TestFullPassesEndWithTheStreamConverged(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.first()
	wantNoFailedPass(t, q)
	q.tick()
	wantNoFailedPass(t, q)
	q.tick()

	if got := q.f.loops.count(); got != 3 {
		t.Fatalf("the loop ran %d times, want 3: each full pass makes the next due at once", got)
	}
	wantNoFailedPass(t, q)
	if st := q.state(); st.LastConvergedAt == nil {
		t.Error("the stream did not end converged")
	}
}

func TestFullPassesPastEveryLimitDoNotStopTheStream(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.waiting = 100
	q.first()
	for range 8 {
		q.f.again(t, q.obj.ID)
	}
	if got := q.f.loops.count(); got != 9 {
		t.Errorf("the loop ran %d times, want 9", got)
	}
	// Past the attempt limit, the breaker, the stall count and no_progress:
	// the stream's ref never moves, as a stream that only reviews commits
	// nothing.
	wantNoFailedPass(t, q)
}

func TestTheNextPassAfterAFullOneIsDueAtOnce(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.first()

	st := q.state()
	latest := q.f.clock.Add(q.f.svc.cfg.DefaultMinInterval)
	if st.NextDueAt == nil || st.NextDueAt.After(latest) {
		t.Errorf("next due = %v, want no later than %v, not the cadence's slot", st.NextDueAt, latest)
	}
	q.tick()
	if got := q.f.loops.count(); got != 2 {
		t.Errorf("the loop ran %d times, want 2", got)
	}
}

// The criterion is the forge's answer and stays it: progress is not success.
func TestAFullPassIsNotConvergence(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.first()

	o := latestOutcome(t, q.f, q.obj.ID)
	if o.Converged || q.state().LastConvergedAt != nil {
		t.Error("a pass that left items waiting reads as converged")
	}
	if len(o.Criteria) != 1 || o.Criteria[0].State != objective.CriterionNotMet {
		t.Errorf("criteria = %+v, want %s not met", o.Criteria, queueCriterion)
	}
	if got := q.f.objectiveStatus(t, q.obj.ID); got == objective.StatusConverged {
		t.Errorf("objective status = %q", got)
	}
}

// A stream that already holds the blocker, from a pass that did nothing, is
// making progress too once its passes are full.
func TestAFullPassIsNoAttemptOnAnExistingBlocker(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.waiting, q.ok = 100, 0
	q.first()
	wantBlockers(t, q.state(), reconcile.Blocker{Kind: reconcile.BlockerVerifyFailed, Subject: queueCriterion, Count: 1})

	q.ok = queueLimit
	for range 5 {
		q.f.again(t, q.obj.ID)
	}
	st := q.state()
	if st.Paused {
		t.Errorf("paused (%s), want the stream running", st.PausedReason)
	}
	if n := q.attempts(); n != 0 {
		t.Errorf("failed attempts = %d, want 0", n)
	}
	for _, b := range st.Blockers {
		if b.Count > 1 {
			t.Errorf("blocker %s/%s was raised again: count %d", b.Kind, b.Subject, b.Count)
		}
	}
}

// ── a pass is full only when it moved the queue ───────────────────────────

// A post that succeeds and leaves its item waiting is progress once: the same
// item at the same head again moved nothing, and the attempts run out.
func TestReviewsThatLeaveTheirItemsWaitingStillStopTheStream(t *testing.T) {
	cases := []struct {
		name string
		// sets is how many different sets of items the passes go through
		// before they repeat one.
		sets int
	}{
		{"the same items every pass", 1},
		{"two sets in turn", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := newQueue(t, true, Config{})
			q.stuck = true
			q.actedOn = func(pass, i int) (string, string) {
				return fmt.Sprintf("item-%d-%d", pass%tc.sets, i), "h1"
			}
			q.first()
			for range tc.sets + objective.DefaultBlockerAttempts {
				q.f.again(t, q.obj.ID)
			}
			if st := q.state(); !st.Paused {
				t.Fatalf("not paused after %d passes: %+v", q.passes, st.Blockers)
			}
			if n := q.attempts(); n != objective.DefaultBlockerAttempts {
				t.Errorf("failed attempts = %d, want %d", n, objective.DefaultBlockerAttempts)
			}
		})
	}
}

func TestPassesThatPostSomethingNewRunOneAfterAnother(t *testing.T) {
	cases := []struct {
		name    string
		actedOn func(pass, i int) (string, string)
	}{
		{"seven wait, three a pass", func(pass, i int) (string, string) {
			return fmt.Sprintf("item-%d", (pass-1)*queueLimit+i), "h1"
		}},
		{"a new head on an item posted the pass before", func(pass, i int) (string, string) {
			return fmt.Sprintf("item-%d", i), fmt.Sprintf("h%d", pass)
		}},
		{"one item stays beside two new ones", func(pass, i int) (string, string) {
			if i == 0 {
				return "stays", "h1"
			}
			return fmt.Sprintf("item-%d-%d", pass, i), "h1"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := newQueue(t, true, Config{})
			q.actedOn = tc.actedOn
			q.first()
			wantNoFailedPass(t, q)
			q.tick()
			wantNoFailedPass(t, q)
			q.tick()
			wantNoFailedPass(t, q)
			if got := q.f.loops.count(); got != 3 {
				t.Errorf("the loop ran %d times, want 3", got)
			}
		})
	}
}

// ── controls: what still counts ───────────────────────────────────────────

// wantStoppedAfterAttempts runs the scenario until the attempts are spent.
func wantStoppedAfterAttempts(t *testing.T, q *queue) {
	t.Helper()
	q.first()
	for range objective.DefaultBlockerAttempts {
		q.f.again(t, q.obj.ID)
	}
	st := q.state()
	if !st.Paused {
		t.Fatalf("not paused after %d attempts: %+v", objective.DefaultBlockerAttempts, st.Blockers)
	}
	if n := q.attempts(); n != objective.DefaultBlockerAttempts {
		t.Errorf("failed attempts = %d, want %d", n, objective.DefaultBlockerAttempts)
	}
}

func TestAPassThatFellShortStillStopsTheStream(t *testing.T) {
	cases := []struct {
		name       string
		ok, failed int
	}{
		{"nothing done", 0, 0},
		{"fewer than it may", queueLimit - 1, 0},
		{"one item fails each time", 0, 1},
		{"one it tried failed beside fewer", queueLimit - 1, 1},
		{"one it tried failed beside a full allowance", queueLimit, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := newQueue(t, true, Config{})
			q.waiting, q.ok, q.failed = 100, tc.ok, tc.failed
			wantStoppedAfterAttempts(t, q)
			// The pass's own rows are what was read.
			if tried := q.state().Blockers[0].Tried; len(tried) > 0 && len(tried[0].AuditRows) != tc.ok+tc.failed {
				t.Errorf("the attempt's audit rows = %v, want %d", tried[0].AuditRows, tc.ok+tc.failed)
			}
		})
	}
}

// Only this pass's rows count: a full pass before does not carry over.
func TestAnEarlierFullPassDoesNotExcuseAnEmptyOne(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.waiting = 100
	q.first()
	q.ok = 0
	for range objective.DefaultBlockerAttempts + 1 {
		q.f.again(t, q.obj.ID)
	}
	if st := q.state(); !st.Paused {
		t.Errorf("not paused after the empty passes: %+v", st.Blockers)
	}
}

// The allowance is about its own criterion: another one not met still counts.
func TestAFullPassWithAnotherCriterionNotMetStillCounts(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.waiting, q.other = 100, "something-else"
	q.first()
	q.f.again(t, q.obj.ID)

	if q.state().ConsecutiveFailures == 0 && q.attempts() == 0 {
		t.Error("neither the breaker nor a blocker counted the other criterion")
	}
}

func TestAStreamThatDeclaresNoAllowanceBehavesAsBefore(t *testing.T) {
	q := newQueue(t, false, Config{})
	q.waiting = 100
	wantStoppedAfterAttempts(t, q)
}

// ── controls: what still holds the next pass ──────────────────────────────

// wantHeld ticks once and checks no second loop started.
func wantNextPassHeld(t *testing.T, q *queue) {
	t.Helper()
	q.tick()
	if got := q.f.loops.count(); got != 1 {
		t.Errorf("the loop ran %d times, want 1: the next pass is held", got)
	}
}

func TestAQuotaHoldStillHoldsThePassAfterAFullOne(t *testing.T) {
	q := newQueue(t, true, reserveConfig())
	q.first()
	q.f.svc.WithQuotaReader(reserveReader{windows: []providerquota.Window{
		spanning(q.f.clock, "five_hour", 0.95, time.Hour, 4*time.Hour),
	}})
	wantNextPassHeld(t, q)
}

func TestAQuietWindowStillHoldsThePassAfterAFullOne(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.obj.Cadence = &objective.Cadence{Every: "1h", Quiet: []string{"12:05-14:00"}}
	if err := q.f.store.SaveObjective(context.Background(), q.obj); err != nil {
		t.Fatalf("save objective: %v", err)
	}
	q.first()
	wantNextPassHeld(t, q)
}

func TestABudgetStillHoldsThePassAfterAFullOne(t *testing.T) {
	q := newQueue(t, true, Config{})
	ledger := cost.NewMemoryLedger()
	q.f.svc.quota = karakuriquota.Deps{Costs: &karakuriquota.Recorder{Ledger: ledger}}
	q.obj.Budget = &objective.Budget{Daily: 10}
	if err := q.f.store.SaveObjective(context.Background(), q.obj); err != nil {
		t.Fatalf("save objective: %v", err)
	}
	q.first()
	if err := ledger.Record(context.Background(), cost.Event{
		Subject: karakuriquota.CostSubject("twin-1"), ResourceType: "objective", ResourceID: string(q.obj.ID),
		Provider: "claude", Units: 1, UnitKind: cost.UnitTokens, Cost: 12, OccurredAt: q.f.clock,
	}); err != nil {
		t.Fatalf("seed ledger: %v", err)
	}
	wantNextPassHeld(t, q)
}

func TestAPauseStillHoldsThePassAfterAFullOne(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.first()
	if err := q.f.svc.Pause(context.Background(), q.obj.ID, "someone", "looking"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	wantNextPassHeld(t, q)
}

func TestABoundsViolationStillBlocksAFullPass(t *testing.T) {
	q := newQueue(t, true, Config{})
	q.f.loops.violation = &environment.BoundsViolation{
		Reason: "main moved, outside the action's declared refs",
		Refs:   []string{"refs/heads/main"},
	}
	q.first()
	st := q.state()
	if !st.Paused {
		t.Fatal("a pass that broke its bounds left the stream running")
	}
	wantNextPassHeld(t, q)
}
