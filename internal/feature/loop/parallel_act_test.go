package loop

// Phase 48 step 2: the act step runs what is ready, up to a ceiling.
//
// What the code does today, read before writing these (2026-12-13): stepAct
// (act.go) walks p.Actions with one for loop, so two actions never overlap and
// plannedAction.DependsOn (step 1) is resolved and validated but never read
// there. serviceImpl carries no ceiling; the tests set maxParallelActions on
// it, as NewService will once loop.max_parallel_actions reaches it the way
// reconcile.max_concurrent reaches reconcile (config -> api/server.go ->
// constructor). Zero means 1: a service built without the setting runs as today.
//
// The fake environment sleeps a fixed time and records when each action
// started and ended, so every test reads overlap off the clock.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/environment"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	featurememory "github.com/bsenel/karakuri/internal/feature/memory"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

const parSleep = 300 * time.Millisecond

type parSpan struct{ start, end time.Time }

// parEnv is an environment whose action sleeps and records its own span,
// keyed by the capability the plan gave that action.
type parEnv struct {
	traceEnv
	sleeps map[string]time.Duration // default parSleep
	errs   map[string]error         // returned after the sleep
	block  bool                     // wait for the context instead of sleeping
	// firstSleep, when set, is the sleep of whichever action starts first.
	firstSleep time.Duration
	nStarted   int

	started   chan string
	cancelled chan string

	mu    sync.Mutex
	spans map[string]parSpan
}

func newParEnv() *parEnv {
	return &parEnv{
		traceEnv:  traceEnv{id: "test.env.par"},
		sleeps:    map[string]time.Duration{},
		errs:      map[string]error{},
		started:   make(chan string, 16),
		cancelled: make(chan string, 16),
		spans:     map[string]parSpan{},
	}
}

func parCap(i int) string { return fmt.Sprintf("test.par.a%d", i) }

func (e *parEnv) Act(ctx context.Context, a environment.Action) (environment.ActionResult, error) {
	cap := string(a.CapabilityID)
	e.mu.Lock()
	e.spans[cap] = parSpan{start: time.Now()}
	first := e.nStarted == 0
	e.nStarted++
	// Sent under the lock that chose first, so started has the order of the
	// start; it is buffered beyond what any test here starts, so never blocks.
	e.started <- cap
	e.mu.Unlock()

	if e.block {
		<-ctx.Done()
		e.cancelled <- cap
		return environment.ActionResult{}, ctx.Err()
	}
	d, ok := e.sleeps[cap]
	if !ok {
		d = parSleep
	}
	if first && e.firstSleep > 0 {
		d = e.firstSleep
	}
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
	e.mu.Lock()
	s := e.spans[cap]
	s.end = time.Now()
	e.spans[cap] = s
	e.mu.Unlock()

	if err := e.errs[cap]; err != nil {
		return environment.ActionResult{}, err
	}
	return environment.ActionResult{Success: true, StateDelta: map[string]any{"cap": cap}}, nil
}

func (e *parEnv) span(i int) (parSpan, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, ok := e.spans[parCap(i)]
	return s, ok
}

func (e *parEnv) ran(i int) bool {
	_, ok := e.span(i)
	return ok
}

func (e *parEnv) mustSpan(t *testing.T, i int) parSpan {
	t.Helper()
	s, ok := e.span(i)
	if !ok || s.end.IsZero() {
		t.Fatalf("action %d never ran to its end", i)
	}
	return s
}

// parAction is action i, writing its own branch; deps nil means depends_on is
// absent from the plan.
// It declares a path of its own, so that actions meant to run together are not
// held back as undeclared ones (Phase 48 step 3); a test overrides Paths to
// say otherwise.
func parAction(i int, deps *[]int) plannedAction {
	own := []string{fmt.Sprintf("own/a%d.txt", i)}
	return plannedAction{
		Paths:        &own,
		CapabilityID: parCap(i),
		EnvID:        "test.env.par",
		Params:       map[string]any{"branch": fmt.Sprintf("karakuri/b%d", i)},
		DependsOn:    deps,
	}
}

func parPlan(actions ...plannedAction) plan { return plan{Confidence: 0.9, Actions: actions} }

// parFixture is an act step over env with its audit rows seen in the order
// they are written.
func parFixture(t *testing.T, env *parEnv, ceiling int) (*stepContext, *gatewayAuditStore) {
	t.Helper()
	sc := decideFixture(t, unlimited)
	sc.envs = []environment.Environment{env}
	sc.svc.memSvc = featurememory.NewService(sc.svc.store, 5)
	sc.svc.maxParallelActions = ceiling
	rows := &gatewayAuditStore{StorageAdapter: sc.svc.store}
	sc.svc.gateway = gateway.New(rows, quotaOver(&takeCounter{}), sc.svc.costs)
	return sc, rows
}

func timedAct(sc *stepContext, p plan) ([]actionOutcome, time.Duration) {
	t0 := time.Now()
	out := stepAct(context.Background(), sc, p)
	return out, time.Since(t0)
}

func overlaps(a, b parSpan) bool { return a.start.Before(b.end) && b.start.Before(a.end) }

// (1) Two independent actions under a ceiling of 2 run together.
func TestParallelActCeilingTwoRunsIndependentActionsTogether(t *testing.T) {
	env := newParEnv()
	sc, _ := parFixture(t, env, 2)
	none := depsOf()
	out, _ := timedAct(sc, parPlan(parAction(0, none), parAction(1, none)))

	if len(out) != 2 || !out[0].Result.Success || !out[1].Result.Success {
		t.Fatalf("outcomes = %+v, want two successes", out)
	}
	// The spans decide, not the step's duration, which a loaded runner stretches.
	if !overlaps(env.mustSpan(t, 0), env.mustSpan(t, 1)) {
		t.Error("the two independent actions did not overlap")
	}
}

// (1b) The same plan under a ceiling of 1 takes two sleeps.
func TestParallelActCeilingOneRunsIndependentActionsOneAfterTheOther(t *testing.T) {
	env := newParEnv()
	sc, _ := parFixture(t, env, 1)
	none := depsOf()
	_, took := timedAct(sc, parPlan(parAction(0, none), parAction(1, none)))

	if limit := time.Duration(1.9 * float64(parSleep)); took < limit {
		t.Errorf("act step took %s, want at least %s: a ceiling of 1 runs one action at a time", took, limit)
	}
	if overlaps(env.mustSpan(t, 0), env.mustSpan(t, 1)) {
		t.Error("two actions overlapped under a ceiling of 1")
	}
}

// (2) An action never overlaps what it depends on, and starts only once that
// has ended; actions that depend on nothing still run beside each other.
func TestParallelActDependentNeverOverlapsItsDependency(t *testing.T) {
	env := newParEnv()
	sc, _ := parFixture(t, env, 3)
	none := depsOf()
	// 0 and 1 are independent; 2 waits for 0; 3 has no field, so waits for 2.
	out, _ := timedAct(sc, parPlan(parAction(0, none), parAction(1, none), parAction(2, depsOf(0)), parAction(3, nil)))

	if len(out) != 4 {
		t.Fatalf("%d outcomes, want 4", len(out))
	}
	s := [4]parSpan{}
	for i := range s {
		s[i] = env.mustSpan(t, i)
	}
	if !overlaps(s[0], s[1]) {
		t.Error("actions 0 and 1 depend on nothing and should have run together")
	}
	for _, dep := range [][2]int{{2, 0}, {3, 2}} {
		d, on := dep[0], dep[1]
		if overlaps(s[d], s[on]) || s[d].start.Before(s[on].end) {
			t.Errorf("action %d started at %s before action %d ended at %s", d, s[d].start.Format("05.000"), on, s[on].end.Format("05.000"))
		}
	}
}

// (3) No depends_on anywhere: strictly in order, whatever the ceiling.
func TestParallelActAPlanWithNoDependsOnRunsStrictlyInOrder(t *testing.T) {
	const nap = 100 * time.Millisecond
	env := newParEnv()
	for i := 0; i < 3; i++ {
		env.sleeps[parCap(i)] = nap
	}
	sc, _ := parFixture(t, env, 2)
	out, took := timedAct(sc, parPlan(parAction(0, nil), parAction(1, nil), parAction(2, nil)))

	if len(out) != 3 {
		t.Fatalf("%d outcomes, want 3", len(out))
	}
	for i := 1; i < 3; i++ {
		prev, cur := env.mustSpan(t, i-1), env.mustSpan(t, i)
		if cur.start.Before(prev.end) {
			t.Errorf("action %d started before action %d ended; a plan without depends_on is today's order", i, i-1)
		}
	}
	if took < 3*nap {
		t.Errorf("act step took %s, want at least %s", took, 3*nap)
	}
}

// (4) A failed action fails only its dependents.
func TestParallelActAFailureSkipsOnlyWhatDependsOnIt(t *testing.T) {
	env := newParEnv()
	env.errs[parCap(0)] = fmt.Errorf("adapter refused the call")
	sc, _ := parFixture(t, env, 2)
	none := depsOf()
	// 0 fails; 1 is independent; 2 depends on 0; 3 depends on 2 (transitive).
	out, _ := timedAct(sc, parPlan(parAction(0, none), parAction(1, none), parAction(2, depsOf(0)), parAction(3, depsOf(2))))

	if len(out) != 4 {
		t.Fatalf("%d outcomes, want one per planned action, 4: %+v", len(out), out)
	}
	if !out[0].Errored {
		t.Error("the failed action's outcome is not errored")
	}
	if !out[1].Result.Success || out[1].Errored {
		t.Errorf("the independent action did not succeed: %+v", out[1])
	}
	if !env.ran(1) {
		t.Error("the independent action never ran")
	}
	for _, i := range []int{2, 3} {
		if env.ran(i) {
			t.Errorf("action %d ran although something it depends on failed", i)
		}
		o := out[i]
		if o.CapabilityID != parCap(i) {
			t.Errorf("outcome %d names %q, want %q", i, o.CapabilityID, parCap(i))
		}
		if !o.Errored || o.Result.Success {
			t.Errorf("outcome %d = %+v, want errored and not successful", i, o)
		}
		if o.Err == nil || !strings.Contains(strings.ToLower(o.Err.Error()), "depend") {
			t.Errorf("outcome %d err = %v, want one saying the action was skipped because its dependency failed", i, o.Err)
		}
	}
}

// (5) Outcomes, audit rows and the iteration record follow plan order, not
// finish order: action 0 finishes last.
func TestParallelActOutcomesAuditRowsAndIterationRecordKeepPlanOrder(t *testing.T) {
	env := newParEnv()
	env.sleeps[parCap(0)] = parSleep
	env.sleeps[parCap(1)] = 50 * time.Millisecond
	sc, rows := parFixture(t, env, 2)
	none := depsOf()
	p := parPlan(parAction(0, none), parAction(1, none))
	out, _ := timedAct(sc, p)

	if len(out) != 2 || out[0].CapabilityID != parCap(0) || out[1].CapabilityID != parCap(1) {
		t.Fatalf("outcomes = %+v, want actions 0 then 1", out)
	}
	if !env.mustSpan(t, 1).end.Before(env.mustSpan(t, 0).end) {
		t.Fatal("action 1 did not finish before action 0, so the finish order was never different from the plan's")
	}

	var written []string
	for _, r := range rows.saved() {
		if r.Kind == storage.ToolEventExecute && strings.HasPrefix(r.Capability, "test.par.") {
			written = append(written, r.Capability)
		}
	}
	if want := []string{parCap(0), parCap(1)}; strings.Join(written, ",") != strings.Join(want, ",") {
		t.Errorf("audit rows were written in order %v, want plan order %v", written, want)
	}

	stepLearn(context.Background(), sc, coreloop.WorldState{}, p, out, 1)
	its, err := sc.svc.store.ListLoopIterations(context.Background(), sc.obj.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range its {
		if it.Step != string(coreloop.StepLearn) {
			continue
		}
		found = true
		var rec struct {
			Results []json.RawMessage `json:"results"`
		}
		if err := json.Unmarshal([]byte(it.OutputJSON), &rec); err != nil || len(rec.Results) != 2 {
			t.Fatalf("iteration record output %s: %v", it.OutputJSON, err)
		}
		if !strings.Contains(string(rec.Results[0]), parCap(0)) || !strings.Contains(string(rec.Results[1]), parCap(1)) {
			t.Errorf("iteration record results = %s, want plan order", it.OutputJSON)
		}
	}
	if !found {
		t.Fatal("no learn iteration record was written")
	}
}

// (6) A stop reaches every running action.
func TestParallelActAStopCancelsEveryRunningAction(t *testing.T) {
	env := newParEnv()
	env.block = true
	sc, _ := parFixture(t, env, 2)
	none := depsOf()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan []actionOutcome, 1)
	go func() { done <- stepAct(ctx, sc, parPlan(parAction(0, none), parAction(1, none))) }()

	for i := 0; i < 2; i++ {
		select {
		case <-env.started:
		case <-time.After(3 * time.Second):
			cancel()
			t.Fatalf("only %d of 2 independent actions were running at once under a ceiling of 2", i)
		}
	}
	cancel()
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case c := <-env.cancelled:
			seen[c] = true
		case <-time.After(3 * time.Second):
			t.Fatalf("only %d of 2 running actions saw their context cancelled", i)
		}
	}
	if !seen[parCap(0)] || !seen[parCap(1)] {
		t.Errorf("cancelled actions = %v, want both", seen)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stepAct did not return after the stop")
	}
}

// (7) After a provider rate limit no further action starts, even when a slot
// is free and the action is independent.
func TestParallelActNoActionStartsAfterAProviderRateLimit(t *testing.T) {
	env := newParEnv()
	env.sleeps[parCap(0)] = 50 * time.Millisecond
	env.sleeps[parCap(1)] = parSleep
	env.errs[parCap(0)] = fmt.Errorf("delegate_to_cli: %w", &coreerrors.ProviderRateLimitError{Provider: "claude_code", RetryAfter: time.Hour})
	sc, _ := parFixture(t, env, 2)
	none := depsOf()
	timedAct(sc, parPlan(parAction(0, none), parAction(1, none), parAction(2, none), parAction(3, none)))

	if env.ran(2) || env.ran(3) {
		t.Errorf("an action started after the provider refused for quota (ran 2: %v, ran 3: %v)", env.ran(2), env.ran(3))
	}
	sc.state.mu.Lock()
	defer sc.state.mu.Unlock()
	if !sc.state.outOfQuota || sc.state.retryAfter != time.Hour {
		t.Errorf("state out of quota = %v, retry after %s; want the pass out of quota for an hour", sc.state.outOfQuota, sc.state.retryAfter)
	}
}

// (8) A service nobody gave a ceiling runs one action at a time.
func TestParallelActCeilingDefaultsToOne(t *testing.T) {
	env := newParEnv()
	sc, _ := parFixture(t, env, 0)
	none := depsOf()
	_, took := timedAct(sc, parPlan(parAction(0, none), parAction(1, none)))

	if limit := time.Duration(1.9 * float64(parSleep)); took < limit {
		t.Errorf("act step took %s with no ceiling set, want at least %s: the default is 1", took, limit)
	}
	if overlaps(env.mustSpan(t, 0), env.mustSpan(t, 1)) {
		t.Error("two actions overlapped with no ceiling set")
	}
}

// (9) A stop's record names the action still running, not the last one
// started: the first of two overlapping actions returns while the second runs.
func TestParallelActRecordsTheActionThatEndedNotTheLastStarted(t *testing.T) {
	env := newParEnv()
	env.firstSleep = 50 * time.Millisecond
	env.sleeps[parCap(0)] = 5 * time.Second
	env.sleeps[parCap(1)] = 5 * time.Second
	sc, _ := parFixture(t, env, 2)
	sc.state = &loopState{}
	none := depsOf()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan []actionOutcome, 1)
	go func() { done <- stepAct(ctx, sc, parPlan(parAction(0, none), parAction(1, none))) }()

	var first, second string
	for i, dst := range []*string{&first, &second} {
		select {
		case *dst = <-env.started:
		case <-time.After(3 * time.Second):
			t.Fatalf("only %d of 2 independent actions were running at once", i)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if finished, _ := sc.state.actions(); len(finished) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the first-started action never ended")
		}
		time.Sleep(5 * time.Millisecond)
	}

	finished, running := sc.state.actions()
	if running == nil || running.CapabilityID != second {
		t.Errorf("in flight = %+v, want %s", running, second)
	}
	if len(finished) != 1 || finished[0].CapabilityID != first {
		t.Errorf("done = %+v, want only %s", finished, first)
	}
	cancel()
	<-done
}
