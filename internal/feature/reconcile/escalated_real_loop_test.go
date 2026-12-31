package reconcile

// EB-013 end to end: the real loop service stops at a checkpoint, a person
// answers it, and the supervisor records the answer on the pass's row.

import (
	"context"
	"testing"
	"time"

	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/event"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/platform/llm"
)

// actingPlanner answers every call with a plan of one action.
type actingPlanner struct{ remedyPlanner }

const planWithOneAction = `{"actions":[{"capability":"test.act.ok","env_id":"test.env.ok","reason":"r"}],` +
	`"confidence":0.95,"reasoning":"r"}`

func (actingPlanner) Complete(context.Context, llm.CompletionRequest) (llm.CompletionResponse, error) {
	return llm.CompletionResponse{Content: planWithOneAction, TokensUsed: 10}, nil
}

func (actingPlanner) Stream(context.Context, llm.CompletionRequest) (<-chan llm.CompletionChunk, error) {
	ch := make(chan llm.CompletionChunk, 1)
	ch <- llm.CompletionChunk{Content: planWithOneAction, Done: true}
	close(ch)
	return ch, nil
}

func TestAnApprovalOrRejectionReachesTheEscalatedRow(t *testing.T) {
	for _, choice := range []string{"approve", "reject"} {
		t.Run(choice, func(t *testing.T) {
			f := newFixture(t, Config{})
			real := useRealLoopPlanning(t, f, actingPlanner{})
			cpSvc := featurecp.NewService(f.store, event.NewHub())
			cpSvc.SetResumer(real.LoopRunner.(featurecp.LoopResumer))
			f.use(t, map[string]string{"git": "aaa"})
			obj := f.declare(t, objective.Objective{
				Cadence:       &objective.Cadence{Every: "1h"},
				Autonomy:      &objective.Autonomy{Level: objective.AutonomyPropose, Ceiling: objective.AutonomyActWithNotice},
				MaxIterations: 1,
			})
			ctx := context.Background()
			f.pass(t, obj.ID, reconcile.TriggerManual)

			loopID := f.state(t, obj.ID).ActiveLoopID
			if loopID == "" {
				t.Fatal("the pass did not escalate")
			}
			paused, err := f.store.GetLoopState(ctx, loopID)
			if err != nil || paused.CheckpointID == "" {
				t.Fatalf("paused loop = %+v, %v; want it at a checkpoint", paused, err)
			}
			d := corecheckpoint.Decision{Choice: choice, Approver: "user:ada"}
			if err := cpSvc.Resolve(ctx, paused.CheckpointID, d); err != nil {
				t.Fatalf("resolve: %v", err)
			}
			waitLoopCompleted(t, f, loopID)

			f.clock = f.clock.Add(6 * time.Minute)
			f.pass(t, obj.ID, "")

			row := onlyRow(t, f, obj, loopID)
			if row.Decision != choice || row.CheckpointID != paused.CheckpointID {
				t.Errorf("decision = %q checkpoint = %q, want %q at %q",
					row.Decision, row.CheckpointID, choice, paused.CheckpointID)
			}
			level := f.state(t, obj.ID).Autonomy
			if demoted := level == objective.AutonomySense; demoted != (choice == "reject") {
				t.Errorf("autonomy = %q after %s", level, choice)
			}
		})
	}
}

func waitLoopCompleted(t *testing.T, f *fixture, loopID string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		ls, err := f.store.GetLoopState(context.Background(), loopID)
		if err == nil && ls.Completed {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("loop %s did not end: %+v, %v", loopID, ls, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
