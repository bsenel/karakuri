package loop

// Phase 50: an approved action is checked again, against the bounds as they are
// then, before it runs. Only a refusal stops it: an escalation is what the
// person has just answered. Nothing is observed or reasoned again.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	corecheckpoint "github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/objective"
	featurecp "github.com/bsenel/karakuri/internal/feature/checkpoint"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// recheckPack is a domain pack declaring the agents it is built with. A pack's
// definitions never change in a running process: the registry refuses a second
// registration, so a different set means a different process.
type recheckPack struct {
	manyAgentPack
	defs []coreagent.Definition
}

func (p *recheckPack) AgentDefinitions() []coreagent.Definition { return p.defs }

const (
	wideAgentID       = "trace-agent"
	narrowAgentID     = "trace-narrow"
	escalatingAgentID = "trace-escalating"
)

func agentWithID(id string, bounds coreagent.AuthorityBounds) coreagent.Definition {
	def := traceAgent(bounds)
	def.ID = coreagent.AgentID(id)
	return def
}

// wideBounds escalates every plan, so there is something to approve, and
// refuses none.
func wideBounds() coreagent.AuthorityBounds {
	return coreagent.AuthorityBounds{MaxAutonomousActions: 0}
}

// outsideLimit is a limit shownPlan's one action breaks: its target is
// "shown.txt".
func outsideLimit() []coreagent.ActionLimit {
	return []coreagent.ActionLimit{{Capability: "test.act.ok", Parameter: "target", Patterns: []string{"allowed-*"}}}
}

// narrowBounds refuses shownPlan.
func narrowBounds() coreagent.AuthorityBounds {
	return coreagent.AuthorityBounds{ActionLimits: outsideLimit(), RefuseOutsideLimits: true}
}

// escalatingBounds would escalate shownPlan on three counts and refuses it on
// none.
func escalatingBounds() coreagent.AuthorityBounds {
	return coreagent.AuthorityBounds{
		MaxAutonomousActions: 0,
		ConfidenceThreshold:  1.01,
		RequiresApprovalFor:  []capability.CapabilityID{"test.act.ok"},
		ActionLimits:         outsideLimit(),
	}
}

// recheckRegistry is where SelectAgent finds the bounds, and the only place
// these tests narrow them from, apart from the stored objective.
//
// What can change while a run waits, read at main e94d405:
//   - A request with an explicit agent (req.Agent.ID set) gets that definition
//     from SelectAgent whatever the registry and the objective say. Its bounds
//     are fixed for the whole run, and they are persisted with the request, so
//     a restart does not re-read them either. Reconcile always sends one, so a
//     standing objective's loop cannot be refused by this re-check as long as it
//     asks SelectAgent. The requests here carry none, as the loop API's do.
//   - In a running process the registry's definitions do not change. The stored
//     objective's AgentID does select another one, and SelectAgent reads it, so
//     the in-process tests narrow by rewriting it in the store. No API route
//     edits AgentID after the objective is created.
//   - Across a restart the registry is built again, so the restored tests give
//     the new process the same agent with other bounds, as a redeploy would.
//   - Only the reconcile supervisor sets RefuseOutsideLimits; no shipped agent
//     definition declares it. These definitions declare it themselves.
func recheckRegistry(t *testing.T, defs ...coreagent.Definition) *domain.Registry {
	t.Helper()
	return registryWith(t, &recheckPack{manyAgentPack: manyAgentPack{id: "test"}, defs: defs})
}

// recheckRun is a loop waiting at a checkpoint, on the service that will take
// the decision.
type recheckRun struct {
	svc      *serviceImpl
	provider *countingProvider
	env      *planEnv
	obj      objective.Objective
	loopID   string
	cpID     string // the checkpoint the loop waits on
	raised   []string
	// planned is the model calls the run had made when it came to wait.
	planned int
}

// waitingInProcess runs a loop, in this process, up to its checkpoint.
func waitingInProcess(t *testing.T, maxIter int, setup ...func(*serviceImpl)) *recheckRun {
	t.Helper()
	svc, _, obj := traceLoopFixture(t)
	svc.tracer = nil
	for _, f := range setup {
		f(svc)
	}
	provider, env := planProcess(t, svc, shownPlan)
	svc.domReg = recheckRegistry(t,
		agentWithID(wideAgentID, wideBounds()),
		agentWithID(narrowAgentID, narrowBounds()),
		agentWithID(escalatingAgentID, escalatingBounds()),
	)
	run, err := svc.Run(context.Background(), coreloop.Request{Objective: obj, MaxIter: maxIter})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	cpID := waitAtCheckpoint(t, svc, run.LoopID)
	return &recheckRun{
		svc: svc, provider: provider, env: env, obj: obj,
		loopID: run.LoopID, cpID: cpID, raised: []string{cpID}, planned: provider.count(),
	}
}

// selectAgent rewrites the agent the stored objective names, while its loop
// waits.
func (r *recheckRun) selectAgent(t *testing.T, id string) {
	t.Helper()
	ctx := context.Background()
	obj, err := r.svc.store.GetObjective(ctx, r.obj.ID)
	if err != nil {
		t.Fatalf("get objective: %v", err)
	}
	obj.AgentID = id
	if err := r.svc.store.SaveObjective(ctx, obj); err != nil {
		t.Fatalf("save objective: %v", err)
	}
}

// waitingRestored stops a loop at its checkpoint and restarts over the same
// store: a new service whose registry gives the agent the bounds `after`.
func waitingRestored(t *testing.T, maxIter int, after coreagent.AuthorityBounds) *recheckRun {
	t.Helper()
	before, _, obj := traceLoopFixture(t)
	before.tracer = nil
	planProcess(t, before, shownPlan)
	before.domReg = recheckRegistry(t, agentWithID(wideAgentID, wideBounds()))
	ctx := context.Background()

	run, err := before.Run(ctx, coreloop.Request{Objective: obj, MaxIter: maxIter})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	cpID := waitAtCheckpoint(t, before, run.LoopID)
	waitStoredPausedAt(t, before.store, run.LoopID, cpID)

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
	// The same reply, so a replay that wrongly reasons again is seen in the
	// call count rather than in a different plan.
	provider, env := planProcess(t, next, shownPlan)
	if err := next.ResumeStoredLoops(ctx); err != nil {
		t.Fatalf("ResumeStoredLoops: %v", err)
	}
	return &recheckRun{
		svc: next, provider: provider, env: env, obj: obj,
		loopID: run.LoopID, cpID: cpID, raised: []string{cpID},
	}
}

func (r *recheckRun) resolve(t *testing.T, choice, note string) {
	t.Helper()
	d := corecheckpoint.Decision{Choice: choice, Approver: "user:ada", Note: note}
	if err := r.svc.cpSvc.Resolve(context.Background(), r.cpID, d); err != nil {
		t.Fatalf("resolve %s: %v", choice, err)
	}
}

// modify answers the checkpoint with a modify and waits for the checkpoint the
// revised plan is shown on.
func (r *recheckRun) modify(t *testing.T) {
	t.Helper()
	first := r.cpID
	r.resolve(t, corecheckpoint.ChoiceModify, "narrower")
	deadline := time.Now().Add(stopBound)
	for r.cpID == first {
		if id := waitAtCheckpoint(t, r.svc, r.loopID); id != first {
			r.cpID = id
			r.raised = append(r.raised, id)
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no second checkpoint was raised for the modified plan within %s", stopBound)
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.planned = r.provider.count()
}

// ended waits for the run to be stored completed. A checkpoint nobody has been
// shown fails at once: the loop went on to ask again and will never end.
func (r *recheckRun) ended(t *testing.T) coreloop.State {
	t.Helper()
	known := map[string]bool{}
	for _, id := range r.raised {
		known[id] = true
	}
	deadline := time.Now().Add(stopBound)
	for {
		st, err := r.svc.store.GetLoopState(context.Background(), r.loopID)
		if err == nil && st.Completed {
			return st
		}
		for _, cp := range pendingFor(t, r.svc.store, r.obj) {
			if !known[cp.ID] {
				t.Fatalf("the run did not end: it raised another checkpoint (%q) after %d action(s) and %d model call(s)",
					cp.Reason, len(r.env.actions()), r.provider.count())
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("loop %s did not end within %s: completed=%v outcome=%q (err %v)", r.loopID, stopBound, st.Completed, st.Outcome, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// assertNotActed is what an approved action the bounds now refuse must come to.
func assertNotActed(t *testing.T, r *recheckRun) {
	t.Helper()
	// Guards the fixture: the narrowed bounds do refuse the plan shown.
	verdict := narrowBounds().DecideActions(0.95, 0, []environment.Action{
		{CapabilityID: "test.act.ok", Params: map[string]any{"target": "shown.txt"}},
	}, nil, coreagent.Evidence{})
	if !verdict.Refuse {
		t.Fatalf("fixture: the narrowed bounds do not refuse the plan: %+v", verdict)
	}

	st := r.ended(t)
	if ran := r.env.actions(); len(ran) != 0 {
		t.Errorf("%d action(s) ran that the bounds refuse when they would run, want none: %+v", len(ran), ran)
	}
	if n := r.provider.count(); n != r.planned {
		t.Errorf("the model was called %d time(s) after the approval, want none", n-r.planned)
	}
	if st.Outcome != coreloop.RunRefusedByBounds {
		t.Errorf("outcome = %q, want %q", st.Outcome, coreloop.RunRefusedByBounds)
	}
	if st.Error != "" {
		t.Errorf("run ended with error %q, want none: the bounds did what they declare", st.Error)
	}
}

// assertRanOnce is what an approved action the bounds do not refuse must come
// to.
func assertRanOnce(t *testing.T, r *recheckRun) {
	t.Helper()
	st := r.ended(t)
	ran := r.env.actions()
	if len(ran) != 1 || ran[0].capability != "test.act.ok" {
		t.Errorf("actions run = %+v, want the approved test.act.ok exactly once", ran)
	}
	if n := r.provider.count(); n != r.planned {
		t.Errorf("the model was called %d time(s) after the approval, want none", n-r.planned)
	}
	if st.Outcome == coreloop.RunRefusedByBounds {
		t.Errorf("outcome = %q for a plan the bounds do not refuse", st.Outcome)
	}
	if st.Error != "" {
		t.Errorf("run ended with error %q, want none", st.Error)
	}
	all := checkpointsFor(t, r.svc.store, r.obj)
	if len(all) != len(r.raised) {
		t.Errorf("checkpoints for the objective = %v, want only %v: an answered escalation is not asked again",
			checkpointIDs(all), r.raised)
	}
}

// Two iterations, so a run that does not end at the refusal plans again and is
// seen to.
func narrowedInProcess(t *testing.T) *recheckRun {
	t.Helper()
	r := waitingInProcess(t, 2)
	r.selectAgent(t, narrowAgentID)
	r.resolve(t, corecheckpoint.ChoiceApprove, "")
	return r
}

func narrowedRestored(t *testing.T) *recheckRun {
	t.Helper()
	r := waitingRestored(t, 2, narrowBounds())
	r.resolve(t, corecheckpoint.ChoiceApprove, "")
	return r
}

func narrowedAfterModify(t *testing.T) *recheckRun {
	t.Helper()
	r := waitingInProcess(t, 2)
	r.modify(t)
	r.selectAgent(t, narrowAgentID)
	r.resolve(t, corecheckpoint.ChoiceApprove, "")
	return r
}

func TestApprovedRecheckNarrowedBoundsStopTheActInProcess(t *testing.T) {
	assertNotActed(t, narrowedInProcess(t))
}

func TestApprovedRecheckNarrowedBoundsStopTheActAfterARestart(t *testing.T) {
	assertNotActed(t, narrowedRestored(t))
}

func TestApprovedRecheckNarrowedBoundsStopTheActAfterAModify(t *testing.T) {
	assertNotActed(t, narrowedAfterModify(t))
}

func TestApprovedRecheckUnchangedBoundsRunTheActionOnce(t *testing.T) {
	t.Run("in process", func(t *testing.T) {
		r := waitingInProcess(t, 1)
		r.resolve(t, corecheckpoint.ChoiceApprove, "")
		assertRanOnce(t, r)
	})
	t.Run("restored", func(t *testing.T) {
		r := waitingRestored(t, 1, wideBounds())
		r.resolve(t, corecheckpoint.ChoiceApprove, "")
		assertRanOnce(t, r)
	})
	t.Run("after a modify", func(t *testing.T) {
		r := waitingInProcess(t, 1)
		r.modify(t)
		r.resolve(t, corecheckpoint.ChoiceApprove, "")
		assertRanOnce(t, r)
	})
}

func TestApprovedRecheckDoesNotEscalateAgain(t *testing.T) {
	t.Run("in process", func(t *testing.T) {
		r := waitingInProcess(t, 1)
		r.selectAgent(t, escalatingAgentID)
		r.resolve(t, corecheckpoint.ChoiceApprove, "")
		assertRanOnce(t, r)
	})
	t.Run("restored", func(t *testing.T) {
		r := waitingRestored(t, 1, escalatingBounds())
		r.resolve(t, corecheckpoint.ChoiceApprove, "")
		assertRanOnce(t, r)
	})
}

// unreadableStore fails to read objectives once broken is set.
type unreadableStore struct {
	storage.StorageAdapter
	broken atomic.Bool
}

func (s *unreadableStore) GetObjective(ctx context.Context, id objective.ObjectiveID) (objective.Objective, error) {
	if s.broken.Load() {
		return objective.Objective{}, errors.New("store is unreadable")
	}
	return s.StorageAdapter.GetObjective(ctx, id)
}

// Bounds that could not be checked are not acted on.
func TestApprovedRecheckUnreadableObjectiveStopsTheAct(t *testing.T) {
	store := &unreadableStore{}
	r := waitingInProcess(t, 2, func(svc *serviceImpl) {
		store.StorageAdapter = svc.store
		svc.store = store
	})
	store.broken.Store(true)
	r.resolve(t, corecheckpoint.ChoiceApprove, "")

	st := r.ended(t)
	if ran := r.env.actions(); len(ran) != 0 {
		t.Errorf("%d action(s) ran under bounds that could not be checked, want none", len(ran))
	}
	if st.Outcome != coreloop.RunErrored || !strings.Contains(st.Error, "store is unreadable") {
		t.Errorf("outcome = %q, error = %q, want the run errored with the read's error", st.Outcome, st.Error)
	}
}

// The refusal is on the record, and told apart from a refusal at planning time,
// whose reason is the bounds policy's alone.
func TestApprovedRecheckRefusalIsAuditedAsAfterApproval(t *testing.T) {
	paths := []struct {
		name string
		run  func(*testing.T) *recheckRun
	}{
		{"in process", narrowedInProcess},
		{"restored", narrowedRestored},
		{"after a modify", narrowedAfterModify},
	}
	for _, path := range paths {
		t.Run(path.name, func(t *testing.T) {
			r := path.run(t)
			r.ended(t)

			rows, err := r.svc.store.ListToolEvents(context.Background(), storage.ToolEventFilter{ObjectiveID: string(r.obj.ID)})
			if err != nil {
				t.Fatalf("list tool events: %v", err)
			}
			var refusals []storage.ToolEvent
			for _, row := range rows {
				if row.Kind == storage.ToolEventRefusal {
					refusals = append(refusals, row)
				}
			}
			if len(refusals) != 1 {
				t.Fatalf("refusal rows = %d, want exactly one", len(refusals))
			}
			reason := refusals[0].EscalationReason
			// The capability and the bound, as AuthorityBounds.DecideActions
			// words a broken action limit.
			for _, want := range []string{`"test.act.ok"`, `parameter "target"`, "outside its limit [allowed-*]"} {
				if !strings.Contains(reason, want) {
					t.Errorf("refusal reason %q does not hold %s", reason, want)
				}
			}
			lower := strings.ToLower(reason)
			if !strings.Contains(lower, "after") || !strings.Contains(lower, "approv") {
				t.Errorf("refusal reason %q does not say the action was refused after it was approved", reason)
			}
		})
	}
}

// EB-020: a loop restored at a checkpoint does not hold the evidence of the
// process that made the plan, so its refusal row does not state what outside
// sources were read: an empty list would say there were none. A process that
// drafted the plan does hold it, and states it.
func TestApprovedRecheckRefusalStatesSourcesOnlyWhenTheyAreKnown(t *testing.T) {
	paths := []struct {
		name   string
		run    func(*testing.T) *recheckRun
		stated bool
	}{
		{"in process", narrowedInProcess, true},
		{"after a modify", narrowedAfterModify, true},
		{"restored", narrowedRestored, false},
	}
	for _, path := range paths {
		t.Run(path.name, func(t *testing.T) {
			r := path.run(t)
			r.ended(t)
			rows, err := r.svc.store.ListToolEvents(context.Background(),
				storage.ToolEventFilter{ObjectiveID: string(r.obj.ID), Kind: storage.ToolEventRefusal})
			if err != nil {
				t.Fatalf("list tool events: %v", err)
			}
			if len(rows) != 1 {
				t.Fatalf("refusal rows = %d, want exactly one", len(rows))
			}
			var payload map[string]json.RawMessage
			if err := json.Unmarshal([]byte(rows[0].PayloadJSON), &payload); err != nil {
				t.Fatalf("payload: %v", err)
			}
			sources, stated := payload["third_party_sources"]
			if stated != path.stated {
				t.Errorf("third_party_sources stated = %v (%s), want %v", stated, sources, path.stated)
			}
			// These runs read nothing outside: a stated list is empty, not null.
			if stated && string(sources) != "[]" {
				t.Errorf("third_party_sources = %s, want []", sources)
			}
		})
	}
}
