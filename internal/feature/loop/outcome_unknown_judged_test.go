package loop

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/memory"
	featurememory "github.com/bsenel/karakuri/internal/feature/memory"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// Phase 55 step 3: the judge, the dependent actions and the success count read
// an unknown outcome as neither success nor failure.

func TestTheJudgesLineSaysUnknownForAnUnknownOutcome(t *testing.T) {
	const cut = "post message: context deadline exceeded"
	for _, tc := range []struct {
		name    string
		result  environment.ActionResult
		want    string
		notWant []string
	}{
		{"cut write", environment.ActionResult{OutcomeUnknown: true, Error: cut},
			"UNKNOWN — error: " + cut, []string{"FAILED", "succeeded"}},
		{"unknown result claiming success", environment.ActionResult{Success: true, OutcomeUnknown: true},
			"UNKNOWN", []string{"FAILED", "succeeded"}},
		{"plain failure", environment.ActionResult{Error: "403 forbidden"},
			"FAILED — error: 403 forbidden", []string{"UNKNOWN", "succeeded"}},
		{"success", environment.ActionResult{Success: true},
			"succeeded", []string{"UNKNOWN", "FAILED"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := renderOutcomes([]actionOutcome{{CapabilityID: outsideCap, Result: tc.result}})

			if want := "1. " + outsideCap + ": " + tc.want + "\n"; !strings.HasPrefix(got, want) {
				t.Errorf("line = %q, want it to start %q", got, want)
			}
			for _, word := range tc.notWant {
				if strings.Contains(got, word) {
					t.Errorf("line = %q, want no %q", got, word)
				}
			}
		})
	}
}

// firstResultEnv answers the outside capability with first and every other one
// with a success, and records what it ran.
type firstResultEnv struct {
	provEnv
	first environment.ActionResult
	err   error

	mu  sync.Mutex
	ran []string
}

func (e *firstResultEnv) Act(_ context.Context, a environment.Action) (environment.ActionResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.ran = append(e.ran, string(a.CapabilityID))
	if string(a.CapabilityID) == outsideCap {
		return e.first, e.err
	}
	return environment.ActionResult{Success: true}, nil
}

const thirdCap = "software.verify.lint"

// unknownResults are the two ways a first action ends unknown: cut, and a
// result that claims success beside it.
func unknownResults() map[string]*firstResultEnv {
	const envID = "software.env.communication"
	return map[string]*firstResultEnv{
		"cut write": {provEnv: provEnv{id: envID},
			first: environment.ActionResult{OutcomeUnknown: true}, err: context.DeadlineExceeded},
		"unknown result claiming success": {provEnv: provEnv{id: envID},
			first: environment.ActionResult{Success: true, OutcomeUnknown: true}},
	}
}

// chain is three actions: the second has the depends_on given, and the third
// always names the second.
func chain(envID environment.EnvironmentID, second *[]int) plan {
	return plan{Confidence: 0.9, Actions: []plannedAction{
		{CapabilityID: outsideCap, EnvID: string(envID)},
		{CapabilityID: insideCap, EnvID: string(envID), DependsOn: second},
		{CapabilityID: thirdCap, EnvID: string(envID), DependsOn: depsOf(1)},
	}}
}

func skipReason(t *testing.T, o actionOutcome) string {
	t.Helper()
	if !o.Errored || o.Result.Success || o.Err == nil {
		t.Fatalf("outcome = %+v, want a skipped action", o)
	}
	if o.Result.OutcomeUnknown {
		t.Errorf("a skipped action never ran, so its outcome is known: %+v", o.Result)
	}
	if o.Result.Error != o.Err.Error() {
		t.Errorf("result error %q differs from the outcome's %q", o.Result.Error, o.Err)
	}
	return o.Result.Error
}

func TestADependentOfAnUnknownActionIsSkippedAndSaysUnknown(t *testing.T) {
	for name, env := range unknownResults() {
		t.Run(name, func(t *testing.T) {
			sc := outcomeFixture(t, env)

			out := stepAct(context.Background(), sc, chain(env.ID(), depsOf(0)))

			if !slices.Equal(env.ran, []string{outsideCap}) {
				t.Errorf("ran %v, want only the first action", env.ran)
			}
			if len(out) != 3 {
				t.Fatalf("outcomes = %+v, want three", out)
			}
			reason := skipReason(t, out[1])
			for _, want := range []string{"depends on action 0", "outcome", "unknown"} {
				if !strings.Contains(reason, want) {
					t.Errorf("reason = %q, want it to say %q", reason, want)
				}
			}
			if strings.Contains(strings.ToLower(reason), "fail") {
				t.Errorf("reason = %q, want it not to say the action failed", reason)
			}
			skipReason(t, out[2])
		})
	}
}

func TestADependentOfAFailedActionKeepsItsReason(t *testing.T) {
	env := &firstResultEnv{provEnv: provEnv{id: "software.env.communication"}, err: errors.New("403 forbidden")}
	sc := outcomeFixture(t, env)

	out := stepAct(context.Background(), sc, chain(env.ID(), depsOf(0)))

	if len(out) != 3 {
		t.Fatalf("outcomes = %+v, want three", out)
	}
	if got, want := skipReason(t, out[1]), "skipped: it depends on action 0, which failed"; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestWithoutDependsOnTheActionAfterAnUnknownOneStillRuns(t *testing.T) {
	for name, env := range unknownResults() {
		t.Run(name, func(t *testing.T) {
			sc := outcomeFixture(t, env)

			out := stepAct(context.Background(), sc, chain(env.ID(), nil))

			if want := []string{outsideCap, insideCap, thirdCap}; !slices.Equal(env.ran, want) {
				t.Errorf("ran %v, want %v", env.ran, want)
			}
			if len(out) != 3 || !out[1].Result.Success {
				t.Errorf("outcomes = %+v, want the second to succeed", out)
			}
		})
	}
}

// episodes keeps the episodic entries the learn step writes.
type episodes struct {
	storage.StorageAdapter
	entries []memory.Entry
}

func (s *episodes) SaveMemoryEpisodic(ctx context.Context, e memory.Entry) error {
	s.entries = append(s.entries, e)
	return s.StorageAdapter.SaveMemoryEpisodic(ctx, e)
}

func TestAnUnknownResultIsNotCountedAsSucceeded(t *testing.T) {
	for name, env := range unknownResults() {
		t.Run(name, func(t *testing.T) {
			sc := outcomeFixture(t, env)
			mem := &episodes{StorageAdapter: sc.svc.store}
			sc.svc.memSvc = featurememory.NewService(mem, 5)
			events, unsubscribe := sc.svc.hub.Subscribe(context.Background(), "obj:"+string(sc.obj.ID))
			defer unsubscribe()
			p := oneActionPlan(outsideCap, string(env.ID()))

			out := stepAct(context.Background(), sc, p)

			var rate any
			for len(events) > 0 {
				if e := <-events; e.Type == event.TypeLoopStepCompleted {
					rate = e.Payload["success_rate"]
				}
			}
			if rate != 0.0 {
				t.Errorf("success_rate = %v, want 0", rate)
			}

			stepLearn(context.Background(), sc, coreloop.WorldState{}, p, out, 0)
			if len(mem.entries) != 1 || !strings.Contains(mem.entries[0].Content, "(0 successful)") {
				t.Errorf("episodic entries = %+v, want one saying (0 successful)", mem.entries)
			}
		})
	}
}
