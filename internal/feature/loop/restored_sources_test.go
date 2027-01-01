package loop

// EB-020 review: a restored loop gets ReadThirdParty back from storage but not
// the sources themselves. A row a later iteration writes must not state an
// empty third_party_sources, which says nothing outside was read.

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// outsideEnv is a planEnv whose observation somebody outside wrote.
type outsideEnv struct{ *planEnv }

func (e outsideEnv) Observe(ctx context.Context, q environment.ObservationQuery) (environment.Observation, error) {
	obs, err := e.planEnv.Observe(ctx, q)
	obs.Trust = environment.TrustThirdParty
	return obs, err
}

// laterIterationRow restores a loop waiting at a checkpoint, approves it, and
// returns the payload of the row of the given kind that the next iteration
// writes for replannedPlan.
func laterIterationRow(t *testing.T, kind string, after coreagent.AuthorityBounds, readBefore, outsideNow bool) map[string]json.RawMessage {
	t.Helper()
	before, _, obj := traceLoopFixture(t)
	before.tracer = nil
	planProcess(t, before, shownPlan)
	before.domReg = recheckRegistry(t, agentWithID(wideAgentID, wideBounds()))
	ctx := context.Background()

	run, err := before.Run(ctx, coreloop.Request{Objective: obj, MaxIter: 2})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	cpID := waitAtCheckpoint(t, before, run.LoopID)
	waitStoredPausedAt(t, before.store, run.LoopID, cpID)

	st, err := before.store.GetLoopState(ctx, run.LoopID)
	if err != nil {
		t.Fatalf("get loop state: %v", err)
	}
	st.ReadThirdParty = readBefore
	if err := before.store.SaveLoopState(ctx, st); err != nil {
		t.Fatalf("save loop state: %v", err)
	}

	hub := event.NewHub()
	cpSvc := featurecp.NewService(before.store, hub)
	next := &serviceImpl{
		store:  before.store,
		memSvc: before.memSvc,
		cpSvc:  cpSvc,
		hub:    hub,
		otel:   before.otel,
		states: map[string]*loopState{},
		domReg: recheckRegistry(t, agentWithID(wideAgentID, after)),
	}
	cpSvc.SetResumer(next)
	_, env := planProcess(t, next, replannedPlan)
	if outsideNow {
		reg := environment.NewRegistry()
		if err := reg.Register(environment.Factory{
			EnvID:  "test.env.ok",
			Domain: "test",
			Serves: []capability.CapabilityID{"test.act.ok", "test.act.other"},
			Build: func(environment.BuildContext) (environment.Environment, error) {
				return outsideEnv{env}, nil
			},
		}); err != nil {
			t.Fatalf("register: %v", err)
		}
		next.envReg = reg
	}
	if err := next.ResumeStoredLoops(ctx); err != nil {
		t.Fatalf("ResumeStoredLoops: %v", err)
	}
	approve := corecheckpoint.Decision{Choice: corecheckpoint.ChoiceApprove, Approver: "user:ada"}
	if err := next.cpSvc.Resolve(ctx, cpID, approve); err != nil {
		t.Fatalf("resolve: %v", err)
	}

	deadline := time.Now().Add(stopBound)
	for {
		rows, err := next.store.ListToolEvents(ctx, storage.ToolEventFilter{ObjectiveID: string(obj.ID), Kind: kind})
		if err != nil {
			t.Fatalf("list tool events: %v", err)
		}
		i := slices.IndexFunc(rows, func(r storage.ToolEvent) bool {
			return strings.Contains(r.PayloadJSON, "replanned.txt")
		})
		if i >= 0 {
			var payload map[string]json.RawMessage
			if err := json.Unmarshal([]byte(rows[i].PayloadJSON), &payload); err != nil {
				t.Fatalf("payload: %v", err)
			}
			return payload
		}
		if time.Now().After(deadline) {
			t.Fatalf("no %s row for the later iteration within %s", kind, stopBound)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRestoredLoopLaterRowsStateSourcesOnlyWhenTheyAreKnown(t *testing.T) {
	// Refuses the second iteration's plan and not the approved one.
	refusing := coreagent.AuthorityBounds{
		ActionLimits:        []coreagent.ActionLimit{{Capability: "test.act.other", Parameter: "target", Patterns: []string{"allowed-*"}}},
		RefuseOutsideLimits: true,
	}
	rows := []struct {
		name   string
		kind   string
		bounds coreagent.AuthorityBounds
	}{
		{"refusal", storage.ToolEventRefusal, refusing},
		{"escalation", storage.ToolEventEscalation, wideBounds()},
	}
	cases := []struct {
		name                   string
		readBefore, outsideNow bool
		want                   string // "" when the key is left out
	}{
		{"read before the restart", true, false, ""},
		{"never read", false, false, "null"},
		{"read after the restart", false, true, `["test.env.ok"]`},
	}
	for _, row := range rows {
		for _, c := range cases {
			t.Run(row.name+"/"+c.name, func(t *testing.T) {
				payload := laterIterationRow(t, row.kind, row.bounds, c.readBefore, c.outsideNow)
				sources, stated := payload["third_party_sources"]
				if stated != (c.want != "") || string(sources) != c.want {
					t.Errorf("third_party_sources stated = %v (%s), want %q", stated, sources, c.want)
				}
			})
		}
	}
}
