package loop

import (
	"context"
	"testing"
	"time"

	"github.com/bsenel/karakuri/domains/software"
	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	featurememory "github.com/bsenel/karakuri/internal/feature/memory"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// emptyForge holds no pull request, so no handed-over kind is filed.
type emptyForge struct {
	versioncontrol.VersionControlAdapter
}

func (emptyForge) Active() bool { return true }

func (emptyForge) ListPRs(context.Context, string, time.Time) ([]versioncontrol.PRSummary, error) {
	return nil, nil
}

func (emptyForge) ListPRsFrom(context.Context, string, string) ([]versioncontrol.PRSummary, error) {
	return nil, nil
}

func (emptyForge) ListMergedPRs(context.Context, string, int) ([]versioncontrol.PRSummary, error) {
	return nil, nil
}

func (emptyForge) ListClosedPRs(context.Context, string, int) ([]versioncontrol.PRSummary, error) {
	return nil, nil
}

// A factory is told which template the objective it builds for came from.
func TestBuildEnvironmentsPutsTheObjectivesTemplateOnTheBuildContext(t *testing.T) {
	reg, built := tenantRegistry(t)
	BuildEnvironments(context.Background(), nil, reg, nil, objective.Objective{ID: "obj-a", Domain: "test", TemplateID: "test.objective.a"})
	got := built()
	if len(got) == 0 {
		t.Fatal("no factory was built")
	}
	for _, bc := range got {
		if bc.TemplateID != "test.objective.a" {
			t.Errorf("BuildContext.TemplateID = %q, want the objective's", bc.TemplateID)
		}
	}
}

// EB-020: a handed-over blocker whose audit row has no clean provenance sends
// the backlog stream's plan to a person, and no other stream's. The objectives
// go through BuildEnvironments, the observe step and the decide step.
func TestAHandedBlockerEscalatesOnlyTheBacklogStreamsPlan(t *testing.T) {
	for templateID, escalates := range map[string]bool{
		"software.objective.roadmap_delivery":    false,
		"software.objective.engineering_backlog": true,
	} {
		t.Run(templateID, func(t *testing.T) {
			ctx := context.Background()
			sc := decideFixture(t, coreagent.AuthorityBounds{MaxAutonomousActions: coreagent.UnlimitedActions})
			sc.svc.memSvc = featurememory.NewService(sc.svc.store, 5)
			sc.svc.otel = observability.NewOTel(nil)
			store := sc.svc.store
			obj := objective.Objective{ID: "obj-stream", TwinID: "twin-1", Mode: objective.ModeStanding, Domain: "software", TemplateID: templateID}
			if err := store.SaveObjective(ctx, obj); err != nil {
				t.Fatalf("save objective: %v", err)
			}
			at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
			if err := store.SaveReconcileState(ctx, reconcile.State{ObjectiveID: obj.ID, TwinID: obj.TwinID, Handovers: []reconcile.Handover{
				{Kind: reconcile.BlockerPlanError, Subject: string(obj.ID), Reason: reconcile.HandoverRecurring, At: at},
			}}); err != nil {
				t.Fatalf("save state: %v", err)
			}
			if err := store.SaveToolEvent(ctx, storage.ToolEvent{ID: "run-end-failed", ObjectiveID: string(obj.ID), Kind: storage.ToolEventRunEnd,
				PayloadJSON: `{"outcome":"errored","error":"planner: no JSON in the reply"}`, CreatedAt: at}); err != nil {
				t.Fatalf("save row: %v", err)
			}

			toolReg := tools.NewRegistry()
			toolReg.VC.Set("forge", "stub", emptyForge{})
			pack := software.NewWithTools(toolReg)
			pack.WithStorage(store)
			envReg := environment.NewRegistry()
			for _, f := range pack.EnvironmentFactories() {
				if f.EnvID != software.EnvHandedBlockers {
					continue
				}
				if err := envReg.Register(f); err != nil {
					t.Fatalf("register %s: %v", f.EnvID, err)
				}
			}
			sc.obj = obj
			sc.envs = BuildEnvironments(ctx, store, envReg, sc.svc.hub, obj)
			if ws := stepObserve(ctx, sc); len(ws.Observations) != 1 {
				t.Fatalf("observations = %d (blind %v), want the handed blockers", len(ws.Observations), ws.Blind)
			}

			_, paused := stepDecide(ctx, sc, plan{Confidence: 0.99, Actions: []plannedAction{{CapabilityID: "test.run"}}}, nil)
			if paused != escalates {
				t.Errorf("paused = %v, want %v", paused, escalates)
			}
		})
	}
}
