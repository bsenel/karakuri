package loop

// Phase 48 step 4: quota stops new starts, not running work.
//
// Read before writing (act.go, stepAct's dispatcher, 2026-12-13): an action
// that returns *coreerrors.ProviderRateLimitError sets sc.state.outOfQuota and
// an atomic outOfQuota; the dispatcher checks that atomic after it has a slot
// and breaks before starting. But the check for a failed dependency comes
// first, so an action that depends_on the refused one is recorded as
// "skipped: it depends on action N, which failed", a failure of its own that
// the pass should not carry. The tests marked "red" pin that.
//
// ConsecutiveFailures lives on the reconcile state, not on anything this
// package reads, so (c) asserts the run outcome only; reconcile's own tests
// hold what it does with a waiting_for_quota run.
//
// The review of pull request #333 (at 0361471) added the case where every call
// is refused. Independent actions under a ceiling of 3 all start before the
// first refusal returns, so each later one gets its own refusal and was
// recorded as a failure of its own, and its RetryAfter of 0 erased the wait the
// first one named. (e) is red for that. (f) pins the roadmap's acceptance at a
// ceiling of 1, and (g) pins that an ordinary error beside a refusal is still
// reported; neither is red.
//
// The review at a15d017 found that a refusal was noted only after the gateway
// had written the call's audit row, which waits for every earlier action. So a
// refused action behind a still running one did not stop new starts, and the
// slot the earlier one freed could start another. (h) is red for that.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	platformagent "github.com/bsenel/karakuri/internal/platform/agent"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// quotaParEnv refuses action 0 for quota after 50ms, while action 1 is still
// running its full sleep; 2 depends on 0 and 3 is independent.
func quotaParEnv() *parEnv {
	env := newParEnv()
	env.sleeps[parCap(0)] = 50 * time.Millisecond
	env.sleeps[parCap(1)] = parSleep
	env.errs[parCap(0)] = fmt.Errorf("delegate_to_cli: %w", &coreerrors.ProviderRateLimitError{Provider: "claude_code", RetryAfter: time.Hour})
	return env
}

func quotaParPlan() plan {
	none := depsOf()
	return parPlan(parAction(0, none), parAction(1, none), parAction(2, depsOf(0)), parAction(3, none))
}

// assertOnlyTheRefusalFailed: nothing but action 0 carries Errored or a
// failed result, and nothing after the refusal produced an outcome.
func assertOnlyTheRefusalFailed(t *testing.T, outs []actionOutcome) {
	t.Helper()
	for _, o := range outs {
		switch string(o.CapabilityID) {
		case parCap(0):
			if !o.Errored {
				t.Errorf("the refused action is not recorded errored")
			}
		case parCap(1):
			if o.Errored || !o.Result.Success {
				t.Errorf("a running action did not keep its own result: errored=%v success=%v err=%v", o.Errored, o.Result.Success, o.Err)
			}
		default:
			t.Errorf("action %s has an outcome (errored=%v, err=%v); after the quota refusal nothing else is started or recorded as failed", o.CapabilityID, o.Errored, o.Err)
		}
	}
}

// (a) A running action finishes on its own; nothing starts after the refusal.
func TestQuotaParallelRunningActionKeepsItsResultAndNothingNewStarts(t *testing.T) {
	env := quotaParEnv()
	sc, _ := parFixture(t, env, 3)
	outs, _ := timedAct(sc, quotaParPlan())

	if !env.ran(1) {
		t.Fatal("action 1 never started")
	}
	env.mustSpan(t, 1)
	if env.ran(2) || env.ran(3) {
		t.Errorf("an action started after the quota refusal (ran 2: %v, ran 3: %v)", env.ran(2), env.ran(3))
	}
	var got *actionOutcome
	for i := range outs {
		if string(outs[i].CapabilityID) == parCap(1) {
			got = &outs[i]
		}
	}
	if got == nil || got.Errored || !got.Result.Success {
		t.Errorf("action 1, running when the refusal came, must stay a success; got %+v", got)
	}
}

// (b) red: an action that depends_on the refused one is neither started nor
// recorded as a failure of its own.
func TestQuotaParallelDependentOfTheRefusedActionIsNotAFailure(t *testing.T) {
	env := quotaParEnv()
	sc, _ := parFixture(t, env, 3)
	outs, _ := timedAct(sc, quotaParPlan())

	if env.ran(2) {
		t.Error("the dependent of the refused action was started")
	}
	assertOnlyTheRefusalFailed(t, outs)
}

// (c) A whole pass with that refusal ends waiting for quota, not failed.
// ConsecutiveFailures is reconcile's, not read here; outcome only.
func TestQuotaParallelWholePassEndsWaitingForQuota(t *testing.T) {
	env := &quotaEnv{traceEnv: traceEnv{id: "test.env.ok"}, firstErr: fmt.Errorf("delegate_to_cli: %w", &coreerrors.ProviderRateLimitError{Provider: "claude_code", RetryAfter: quotaRetryAfter})}
	svc, req := quotaFixture(t, env, 5)
	svc.maxParallelActions = 3
	const planJSON = `{"actions":[` +
		`{"capability":"test.act.ok","env_id":"test.env.ok","params":{"n":1},"reason":"delegate","depends_on":[]},` +
		`{"capability":"test.act.ok","env_id":"test.env.ok","params":{"n":2},"reason":"independent","depends_on":[]},` +
		`{"capability":"test.act.ok","env_id":"test.env.ok","params":{"n":3},"reason":"after the first","depends_on":[0]}` +
		`],"confidence":0.95,"reasoning":"r"}`
	providers := llm.NewRegistry(nil)
	providers.Register(&traceProvider{reply: planJSON})
	svc.factory = platformagent.NewFactory(providers, svc.hub, svc.otel, nil)

	run, err := svc.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	st := waitStoredCompleted(t, svc.store, run.LoopID)
	if st.Outcome != coreloop.RunWaitingForQuota {
		t.Errorf("outcome = %q, want %q", st.Outcome, coreloop.RunWaitingForQuota)
	}
	if st.Iteration != 0 {
		t.Errorf("iteration = %d, want 0: no further iteration after the refusal", st.Iteration)
	}
	env.mu.Lock()
	defer env.mu.Unlock()
	for _, n := range env.acts {
		if n == "3" {
			t.Errorf("the dependent of the refused action reached the executor (acts %v)", env.acts)
		}
	}
}

// (d) Ceiling 1, the same plan: the refusal is the only failure and nothing
// after it starts.
func TestQuotaParallelCeilingOneNothingAfterTheRefusalStarts(t *testing.T) {
	env := quotaParEnv()
	sc, _ := parFixture(t, env, 1)
	outs, _ := timedAct(sc, quotaParPlan())

	if env.ran(1) || env.ran(2) || env.ran(3) {
		t.Errorf("an action started after the refusal (1: %v, 2: %v, 3: %v)", env.ran(1), env.ran(2), env.ran(3))
	}
	if len(outs) != 1 || !outs[0].Errored {
		t.Errorf("outcomes = %d, want only the refused action's own; got %+v", len(outs), outs)
	}
}

// refusingEnv refuses every call for quota. Action 0 is refused first and names
// an hour; the others are refused well after it and name no reset.
func refusingEnv() *parEnv {
	env := newParEnv()
	for i := 1; i < 4; i++ {
		env.sleeps[parCap(i)] = 400 * time.Millisecond
		env.errs[parCap(i)] = fmt.Errorf("delegate_to_cli: %w", &coreerrors.ProviderRateLimitError{Provider: "claude_code"})
	}
	env.sleeps[parCap(0)] = 50 * time.Millisecond
	env.errs[parCap(0)] = fmt.Errorf("delegate_to_cli: %w", &coreerrors.ProviderRateLimitError{Provider: "claude_code", RetryAfter: time.Hour})
	return env
}

func independentPlan(n int) plan {
	none := depsOf()
	actions := make([]plannedAction, n)
	for i := range actions {
		actions[i] = parAction(i, none)
	}
	return parPlan(actions...)
}

// assertOneRefusal: the pass reports action 0's refusal and nothing else, and
// waits as long as that refusal asked.
func assertOneRefusal(t *testing.T, sc *stepContext, outs []actionOutcome) {
	t.Helper()
	if len(outs) != 1 || string(outs[0].CapabilityID) != parCap(0) || !outs[0].Errored {
		t.Errorf("outcomes = %d, want only action 0's, errored", len(outs))
		for _, o := range outs {
			t.Logf("outcome %s: errored=%v err=%v", o.CapabilityID, o.Errored, o.Err)
		}
	}
	sc.state.mu.Lock()
	defer sc.state.mu.Unlock()
	if !sc.state.outOfQuota || sc.state.retryAfter != time.Hour {
		t.Errorf("state out of quota = %v, retry after %s; want the pass out of quota for an hour", sc.state.outOfQuota, sc.state.retryAfter)
	}
}

// (e) red: actions already running when the first refusal comes back, and
// refused in turn, are not failures of their own. The audit rows asserted at
// the end are a pin, which passed before any fix: they are the only record left
// of a later refusal.
func TestQuotaParallelLaterRefusalsAreNotFailuresOfTheirOwn(t *testing.T) {
	env := refusingEnv()
	sc, rows := parFixture(t, env, 3)
	outs, _ := timedAct(sc, independentPlan(4))

	first, ok0 := env.span(0)
	for _, i := range []int{1, 2} {
		s, ok := env.span(i)
		if !ok0 || !ok || !s.start.Before(first.end) {
			t.Fatalf("premise: action %d was not running when action 0 was refused, so this proves nothing", i)
		}
	}
	if env.ran(3) {
		t.Error("action 3 started after the refusal")
	}
	assertOneRefusal(t, sc, outs)

	saved := rows.saved()
	for _, i := range []int{0, 1, 2} {
		var got []storage.ToolEvent
		for _, r := range saved {
			if r.Kind == storage.ToolEventExecute && r.Capability == parCap(i) {
				got = append(got, r)
			}
		}
		if len(got) != 1 || got[0].Success || !strings.Contains(got[0].PayloadJSON, "provider rate limited") {
			t.Errorf("action %d audit rows = %+v, want one unsuccessful row holding the refusal", i, got)
		}
	}
}

// (h) red: a refusal is noticed while an earlier action is still running, so
// the slot that action frees starts nothing.
func TestQuotaParallelARefusalIsNoticedWhileAnEarlierActionRuns(t *testing.T) {
	env := newParEnv()
	env.sleeps[parCap(0)] = parSleep
	env.sleeps[parCap(1)] = 50 * time.Millisecond
	env.errs[parCap(1)] = fmt.Errorf("delegate_to_cli: %w", &coreerrors.ProviderRateLimitError{Provider: "claude_code", RetryAfter: time.Hour})
	sc, _ := parFixture(t, env, 2)
	outs, _ := timedAct(sc, independentPlan(3))

	if !env.mustSpan(t, 1).end.Before(env.mustSpan(t, 0).end) {
		t.Fatal("premise: action 1 was not refused while action 0 was running, so this proves nothing")
	}
	if env.ran(2) {
		t.Error("action 2 started after the refusal")
	}
	if len(outs) != 2 ||
		string(outs[0].CapabilityID) != parCap(0) || outs[0].Errored || !outs[0].Result.Success ||
		string(outs[1].CapabilityID) != parCap(1) || !outs[1].Errored {
		t.Errorf("outcomes = %d, want action 0's success and action 1's refusal", len(outs))
		for _, o := range outs {
			t.Logf("outcome %s: errored=%v success=%v err=%v", o.CapabilityID, o.Errored, o.Result.Success, o.Err)
		}
	}
	sc.state.mu.Lock()
	defer sc.state.mu.Unlock()
	if !sc.state.outOfQuota || sc.state.retryAfter != time.Hour {
		t.Errorf("state out of quota = %v, retry after %s; want the pass out of quota for an hour", sc.state.outOfQuota, sc.state.retryAfter)
	}
}

// (f) A pin, not a red test: the roadmap's acceptance read literally, at a
// ceiling of 1.
func TestQuotaParallelCeilingOneEveryCallRefusedStartsOneAction(t *testing.T) {
	env := refusingEnv()
	sc, _ := parFixture(t, env, 1)
	outs, _ := timedAct(sc, independentPlan(4))

	if !env.ran(0) || env.ran(1) || env.ran(2) || env.ran(3) {
		t.Errorf("want only action 0 started (ran 0: %v, 1: %v, 2: %v, 3: %v)", env.ran(0), env.ran(1), env.ran(2), env.ran(3))
	}
	assertOneRefusal(t, sc, outs)
}

// (g) A pin, not a red test: a running action that fails for a reason of its
// own keeps that failure beside another's quota refusal.
func TestQuotaParallelAnOrdinaryFailureBesideARefusalIsKept(t *testing.T) {
	env := refusingEnv()
	env.errs[parCap(1)] = fmt.Errorf("adapter refused the call")
	sc, _ := parFixture(t, env, 3)
	outs, _ := timedAct(sc, independentPlan(2))

	if !env.ran(1) {
		t.Fatal("action 1 never started")
	}
	if len(outs) != 2 || string(outs[1].CapabilityID) != parCap(1) || !outs[1].Errored || outs[1].Err == nil {
		t.Fatalf("outcomes = %+v, want action 1's own errored outcome after action 0's", outs)
	}
	var quota *coreerrors.ProviderRateLimitError
	if errors.As(outs[1].Err, &quota) {
		t.Errorf("action 1 err = %v, want its ordinary error", outs[1].Err)
	}
}
