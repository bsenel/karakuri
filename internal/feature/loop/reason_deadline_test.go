package loop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// deadlineGuard is how long a test waits for something its deadline should
// have ended long before. It is generous so a slow machine does not fail a
// test, and finite so a call that never ends cannot hang the run.
const deadlineGuard = 5 * time.Second

// modelTurn is what the fake model does with one call: take that long, then
// return err or reply. A hang turn returns only when its context ends.
type modelTurn struct {
	take  time.Duration
	err   error
	reply string
	hang  bool
}

// turnScript plays turns in order and records the deadline each call was made
// under. A call past the end of the script hangs.
type turnScript struct {
	turns []modelTurn
	// killed is what a cut call returns instead of the context's error, as a
	// CLI adapter returns its process's "signal: killed".
	killed error

	mu        sync.Mutex
	calls     int
	deadlines []time.Time
	started   chan struct{}
}

func (s *turnScript) play(ctx context.Context) (string, error) {
	s.mu.Lock()
	turn := modelTurn{hang: true}
	if s.calls < len(s.turns) {
		turn = s.turns[s.calls]
	}
	s.calls++
	deadline, _ := ctx.Deadline()
	s.deadlines = append(s.deadlines, deadline)
	if s.started != nil && s.calls == 1 {
		close(s.started)
	}
	s.mu.Unlock()

	var after <-chan time.Time
	if !turn.hang {
		t := time.NewTimer(turn.take)
		defer t.Stop()
		after = t.C
	}
	select {
	case <-ctx.Done():
		if s.killed != nil {
			return "", s.killed
		}
		return "", ctx.Err()
	case <-after:
		return turn.reply, turn.err
	}
}

func (s *turnScript) made() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// turnAgent is the script as an agent, for stepReason on its own.
type turnAgent struct{ *turnScript }

func (a turnAgent) Run(ctx context.Context, _ coreagent.Input) (coreagent.Output, error) {
	reply, err := a.play(ctx)
	if err != nil {
		return coreagent.Output{}, err
	}
	return coreagent.Output{Content: reply, Confidence: 0.85}, nil
}

func (a turnAgent) Stream(context.Context, coreagent.Input) (<-chan coreagent.OutputChunk, error) {
	return nil, nil
}

// turnProvider is the script as a provider, for the whole loop.
type turnProvider struct {
	traceProvider
	script *turnScript
}

func (p *turnProvider) Complete(ctx context.Context, _ llm.CompletionRequest) (llm.CompletionResponse, error) {
	reply, err := p.script.play(ctx)
	if err != nil {
		return llm.CompletionResponse{}, err
	}
	return llm.CompletionResponse{Content: reply, TokensUsed: 10}, nil
}

// reasonWithin runs stepReason on ctx and fails the test if it has not
// returned within deadlineGuard.
func reasonWithin(t *testing.T, ctx context.Context, cancel context.CancelFunc, sc *stepContext) plan {
	t.Helper()
	done := make(chan plan, 1)
	go func() { done <- stepReason(ctx, sc, loop.WorldState{}) }()
	select {
	case p := <-done:
		return p
	case <-time.After(deadlineGuard):
		cancel()
		<-done
		t.Fatalf("stepReason still running after %s with a reason deadline of %s", deadlineGuard, sc.svc.reasonTimeout)
		return plan{}
	}
}

// wantDeadlineNamed checks the text of an ending names the model call deadline
// and how long it was.
func wantDeadlineNamed(t *testing.T, what, got string, timeout time.Duration) {
	t.Helper()
	if !strings.Contains(got, "model call deadline") || !strings.Contains(got, timeout.String()) {
		t.Errorf("%s = %q, want it to name the model call deadline and %s", what, got, timeout)
	}
}

// deadlineEndings are the ways a reason step's calls can use up its one
// deadline.
var deadlineEndings = []struct {
	name    string
	timeout time.Duration
	turns   []modelTurn
	killed  error
}{
	{
		name:    "a model that never answers",
		timeout: 200 * time.Millisecond,
	},
	{
		name:    "a cut call that reports only that its process was killed",
		timeout: 200 * time.Millisecond,
		killed:  errors.New("signal: killed"),
	},
	{
		// Each of the call, the wait and the retry is under the deadline;
		// together they are not.
		name:    "a rate limit, its wait and the retry together",
		timeout: 500 * time.Millisecond,
		turns: []modelTurn{
			{take: 300 * time.Millisecond, err: rateLimitedFor(300 * time.Millisecond)},
			{take: 300 * time.Millisecond, reply: tracePlan},
		},
	},
	{
		// Thirty seconds is past deadlineGuard: the wait itself must end.
		name:    "a rate-limit wait longer than the deadline",
		timeout: 200 * time.Millisecond,
		turns: []modelTurn{
			{err: rateLimitedFor(maxRateLimitWait)},
			{reply: tracePlan},
		},
	},
	{
		name:    "an unparsable answer and a retry that never answers",
		timeout: 200 * time.Millisecond,
		turns:   []modelTurn{{reply: "I'll start by reading the roadmap."}},
	},
}

func rateLimitedFor(d time.Duration) error {
	return &coreerrors.ProviderRateLimitError{Provider: "claude", RetryAfter: d}
}

// A step that hits its deadline ends with no plan and a reason that names it:
// no reason.plan placeholder, and not the prose fallback either.
func TestStepReasonEndsTheIterationAtTheDeadline(t *testing.T) {
	for _, c := range deadlineEndings {
		t.Run(c.name, func(t *testing.T) {
			script := &turnScript{turns: c.turns, killed: c.killed}
			sc := scriptedReasonContext(t, turnAgent{script})
			sc.svc.reasonTimeout = c.timeout
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			p := reasonWithin(t, ctx, cancel, sc)

			if len(p.Actions) != 0 {
				t.Errorf("plan has actions %+v, want none", p.Actions)
			}
			wantDeadlineNamed(t, "endReason", p.endReason, c.timeout)
			if p.endErr == nil {
				t.Fatal("endErr is nil, so the run would not end with the timeout")
			}
			wantDeadlineNamed(t, "endErr", p.endErr.Error(), c.timeout)
		})
	}
}

// The critique and revision calls of reflexion are the step's calls too: one
// that never answers is cut at the deadline. How the step then ends is not
// pinned here.
func TestStepReasonBoundsTheReflexionCallsByTheDeadline(t *testing.T) {
	for name, turns := range map[string][]modelTurn{
		"critique": {{reply: goodPlan}},
		"revision": {{reply: goodPlan}, {reply: "the draft is thin"}},
	} {
		t.Run(name, func(t *testing.T) {
			sc := scriptedReasonContext(t, turnAgent{&turnScript{turns: turns}})
			sc.agentDef.ReasoningStrategy = coreagent.ReasoningReflexion
			sc.svc.reasonTimeout = 200 * time.Millisecond
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			reasonWithin(t, ctx, cancel, sc)
		})
	}
}

// A stop from outside cancels the step's context while the model is being
// asked, or while the retry is being waited for. That is not a deadline.
func TestStepReasonDoesNotReportAStopAsADeadline(t *testing.T) {
	for name, turns := range map[string][]modelTurn{
		"during the call": nil,
		"during the wait": {{err: rateLimitedFor(maxRateLimitWait)}},
	} {
		t.Run(name, func(t *testing.T) {
			script := &turnScript{turns: turns, started: make(chan struct{})}
			sc := scriptedReasonContext(t, turnAgent{script})
			sc.svc.reasonTimeout = time.Minute
			ctx, cancel := context.WithCancelCause(context.Background())
			defer cancel(nil)
			go func() {
				<-script.started
				time.Sleep(50 * time.Millisecond)
				cancel(errLoopStopped)
			}()

			p := reasonWithin(t, ctx, func() { cancel(nil) }, sc)

			said := p.endReason + " " + p.Reasoning
			if p.endErr != nil {
				said += " " + p.endErr.Error()
			}
			if strings.Contains(said, "deadline") {
				t.Errorf("a stopped step says %q, want no deadline named", said)
			}
		})
	}
}

// deadlineLoopFixture is rateLimitLoopFixture with the provider playing
// script, the given reason deadline, and the retry wait on the real clock.
func deadlineLoopFixture(t *testing.T, timeout time.Duration, script *turnScript) (*serviceImpl, objective.Objective, *countingEnv) {
	t.Helper()
	svc, obj, _, env, _ := rateLimitLoopFixture(t)
	providers := llm.NewRegistry(nil)
	providers.Register(&turnProvider{script: script})
	svc.factory = platformagent.NewFactory(providers, svc.hub, svc.otel, nil)
	svc.sleep = nil
	svc.reasonTimeout = timeout
	return svc, obj, env
}

// runWithin is runSync on a context the test can cancel, failing the test if
// the loop has not returned within deadlineGuard. A rejection is queued so a
// loop that wrongly raises a checkpoint ends instead of waiting on it.
func runWithin(t *testing.T, svc *serviceImpl, loopID string, req loop.Request) *loopState {
	t.Helper()
	state := &loopState{
		id:         loopID,
		decisionCh: make(chan corecheckpoint.Decision, 1),
		request:    req,
		result:     loop.Result{LoopID: loopID, ObjectiveID: req.Objective.ID, Status: objective.StatusActive},
		status:     loop.Status{LoopID: loopID, ObjectiveID: req.Objective.ID, Step: loop.StepObserve},
	}
	state.decisionCh <- corecheckpoint.Decision{Choice: "reject", Approver: "ada"}
	svc.mu.Lock()
	svc.states[loopID] = state
	svc.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.runLoop(ctx, loopID, req)
	}()
	select {
	case <-done:
	case <-time.After(deadlineGuard):
		cancel()
		<-done
		t.Fatalf("loop still running after %s with a reason deadline of %s", deadlineGuard, svc.reasonTimeout)
	}
	return state
}

// The whole loop, not only stepReason, ends failed on the named deadline: no
// checkpoint, no placeholder, nothing acted on.
func TestRunLoopEndsFailedAtTheReasonDeadline(t *testing.T) {
	for i, c := range deadlineEndings {
		t.Run(c.name, func(t *testing.T) {
			loopID := fmt.Sprintf("loop-deadline-%04d", i)
			svc, obj, env := deadlineLoopFixture(t, c.timeout, &turnScript{turns: c.turns, killed: c.killed})
			events, unsub := svc.hub.Subscribe(context.Background(), "obj:"+string(obj.ID))
			defer unsub()

			st := runWithin(t, svc, loopID, loop.Request{Objective: obj, Agent: traceAgent(rateLimitBounds()), MaxIter: 1})

			if len(st.decisionCh) != 1 {
				t.Error("the loop paused and consumed the queued decision: a checkpoint was raised from a timeout")
			}
			pending, err := svc.store.ListPendingCheckpoints(context.Background(), "")
			if err != nil {
				t.Fatalf("list pending checkpoints: %v", err)
			}
			if len(pending) != 0 {
				t.Errorf("%d checkpoints after a timeout, want none: %+v", len(pending), pending)
			}

			st.mu.RLock()
			result := st.result
			st.mu.RUnlock()
			for _, it := range result.Iterations {
				if strings.Contains(fmt.Sprint(it.Output), "reason.plan") {
					t.Errorf("iteration %d %s output carries a reason.plan action: %v", it.Number, it.Step, it.Output)
				}
			}
			if acts := iterationSteps(result.Iterations, loop.StepAct); len(acts) != 0 {
				t.Errorf("recorded %d act iterations after a timeout, want none", len(acts))
			}
			if n := env.actCount(); n != 0 {
				t.Errorf("environment Act called %d times after a timeout, want none", n)
			}

			persisted, err := svc.store.GetLoopState(context.Background(), loopID)
			if err != nil {
				t.Fatalf("get loop state: %v", err)
			}
			if !persisted.Completed || persisted.Status != objective.StatusFailed {
				t.Errorf("persisted state completed=%v status=%q, want a completed failure", persisted.Completed, persisted.Status)
			}
			wantDeadlineNamed(t, "persisted error", persisted.Error, c.timeout)

			var reported string
			for _, e := range drain(events) {
				if e.Type == event.TypeObjectiveFailed {
					reported = fmt.Sprint(e.Payload["error"])
				}
			}
			wantDeadlineNamed(t, "objective.failed error", reported, c.timeout)
		})
	}
}

// Two iterations that each take most of the deadline both act: every reason
// step gets a fresh one.
func TestRunLoopGivesEachReasonStepItsOwnDeadline(t *testing.T) {
	const timeout = time.Second
	script := &turnScript{turns: []modelTurn{
		{take: 600 * time.Millisecond, reply: tracePlan},
		{take: 600 * time.Millisecond, reply: tracePlan},
	}}
	svc, obj, env := deadlineLoopFixture(t, timeout, script)
	start := time.Now()

	runWithin(t, svc, "loop-deadline-fresh", loop.Request{Objective: obj, Agent: traceAgent(rateLimitBounds()), MaxIter: 2})

	if n := env.actCount(); n != 2 {
		t.Errorf("environment Act called %d times, want 2: one per iteration", n)
	}
	if n := script.made(); n != 2 {
		t.Fatalf("model called %d times, want 2", n)
	}
	first, second := script.deadlines[0], script.deadlines[1]
	if first.IsZero() || second.IsZero() {
		t.Fatalf("calls made under deadlines %v and %v, want each to have one", first, second)
	}
	if first.After(start.Add(timeout + deadlineGuard)) {
		t.Errorf("first deadline is %s after the start, want about %s", first.Sub(start), timeout)
	}
	if gap := second.Sub(first); gap < 500*time.Millisecond {
		t.Errorf("second deadline is %s after the first, want a fresh one", gap)
	}
}

// The configured deadline reaches the service that enforces it.
func TestNewServiceKeepsTheConfiguredReasonTimeout(t *testing.T) {
	svc := NewService(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, karakuriquota.Deps{}, nil, nil, 0, 1, time.Minute)
	impl, ok := svc.(*serviceImpl)
	if !ok {
		t.Fatalf("NewService returned %T, want *serviceImpl", svc)
	}
	if impl.reasonTimeout != time.Minute {
		t.Errorf("reasonTimeout = %s, want the configured 1m", impl.reasonTimeout)
	}
}
