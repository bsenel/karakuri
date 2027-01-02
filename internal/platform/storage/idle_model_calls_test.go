package storage_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// idleRecords is what one case keeps in the store.
type idleRecords struct {
	calls  []coreagent.ModelCallRecord
	passes []reconcile.Outcome
	plans  []storage.ToolEvent
}

func idleCall(loop, objectiveID string, at time.Time, input int) coreagent.ModelCallRecord {
	return coreagent.ModelCallRecord{
		Call:     coreagent.Call{Kind: coreagent.CallPlan, ObjectiveID: objectiveID, LoopID: loop},
		Provider: "claude", InputTokens: &input, At: at,
	}
}

func idlePass(loop string) reconcile.Outcome {
	return reconcile.Outcome{LoopID: loop, ObjectiveID: "one", Trigger: "schedule", StartedAt: sumsAt, EndedAt: sumsAt}
}

// planRow is the audit row the loop writes before a plan's first action. The
// actions are the JSON the payload holds.
func planRow(loop, actions string, at time.Time) storage.ToolEvent {
	return storage.ToolEvent{
		ObjectiveID: "one", Kind: storage.ToolEventPlan, Success: true, CreatedAt: at,
		PayloadJSON: fmt.Sprintf(`{"loop_id":%q,"iteration":1,"reasoning":"r","actions":%s,"confidence":1}`, loop, actions),
	}
}

const oneAction = `[{"capability":"send_message","params":{}}]`

// nulPlanRow is a plan with one action whose reasoning holds a NUL.
func nulPlanRow(t *testing.T, loop string) storage.ToolEvent {
	t.Helper()
	reasoning, err := json.Marshal("before\x00after")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	row := planRow(loop, oneAction, sumsAt)
	row.PayloadJSON = strings.Replace(row.PayloadJSON, `"r"`, string(reasoning), 1)
	if !strings.Contains(row.PayloadJSON, `\u0000`) {
		t.Fatalf("payload holds no escaped NUL: %s", row.PayloadJSON)
	}
	return row
}

// planRowOf is a planRow of another objective.
func planRowOf(objectiveID, loop, actions string) storage.ToolEvent {
	row := planRow(loop, actions, sumsAt)
	row.ObjectiveID = objectiveID
	return row
}

func idleStore(t *testing.T, r idleRecords) *storage.GORMStorage {
	t.Helper()
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "idle.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	s := storage.NewGORMStorage(db)
	ctx := context.Background()
	for _, c := range r.calls {
		if err := s.RecordModelCall(ctx, c); err != nil {
			t.Fatalf("record call: %v", err)
		}
	}
	for i, p := range r.passes {
		p.ID = fmt.Sprintf("pass-%d", i)
		if err := s.SaveReconcileOutcome(ctx, p); err != nil {
			t.Fatalf("record pass: %v", err)
		}
	}
	for i, p := range r.plans {
		p.ID = fmt.Sprintf("plan-%d", i)
		if err := s.SaveToolEvent(ctx, p); err != nil {
			t.Fatalf("record plan: %v", err)
		}
	}
	return s
}

// Every case holds one idle call of 1 input token beside a subject of 10 input
// tokens, so the numerator says whether the subject was counted: 11 or 1.
func TestIdleModelCallsAreThoseOfPassesThatDidAndFiledNothing(t *testing.T) {
	subject := idleCall("subject", "one", sumsAt, 10)
	passed := []reconcile.Outcome{idlePass("subject")}
	escalated, checkpointed, late := idlePass("subject"), idlePass("subject"), idlePass("subject")
	escalated.Escalated = true
	checkpointed.CheckpointID = "cp-1"
	late.StartedAt, late.EndedAt = sumsAt.Add(2*time.Hour), sumsAt.Add(2*time.Hour)
	// A pass that looked and started no loop has a row with no loop id.
	senseOnly := idlePass("")

	for _, tc := range []struct {
		name    string
		subject coreagent.ModelCallRecord
		passes  []reconcile.Outcome
		plans   []storage.ToolEvent
		filter  coreagent.ModelCallFilter
		idle    bool
	}{
		{name: "a pass with no plan", subject: subject, passes: passed, idle: true},
		{name: "a plan with an empty action list", subject: subject, passes: passed,
			plans: []storage.ToolEvent{planRow("subject", `[]`, sumsAt)}, idle: true},
		{name: "a plan with a null action list", subject: subject, passes: passed,
			plans: []storage.ToolEvent{planRow("subject", `null`, sumsAt)}, idle: true},
		{name: "a pass with one action", subject: subject, passes: passed,
			plans: []storage.ToolEvent{planRow("subject", oneAction, sumsAt)}},
		// json.Marshal writes a NUL in the reasoning as the escape \u0000.
		{name: "a plan with a NUL in its reasoning", subject: subject, passes: passed,
			plans: []storage.ToolEvent{nulPlanRow(t, "subject")}},
		{name: "an empty plan and then one with an action", subject: subject, passes: passed,
			plans: []storage.ToolEvent{planRow("subject", `[]`, sumsAt), planRow("subject", oneAction, sumsAt)}},
		// The window bounds the calls, not the evidence about their pass.
		{name: "an action planned before the window", subject: subject, passes: passed,
			plans:  []storage.ToolEvent{planRow("subject", oneAction, sumsAt.Add(-time.Hour))},
			filter: coreagent.ModelCallFilter{Since: sumsAt}},
		{name: "a pass that ended after the window", subject: subject, passes: []reconcile.Outcome{late},
			filter: coreagent.ModelCallFilter{Until: sumsAt.Add(time.Hour)}, idle: true},
		{name: "an escalated pass", subject: subject, passes: []reconcile.Outcome{escalated}},
		{name: "a pass with a checkpoint", subject: subject, passes: []reconcile.Outcome{checkpointed}},
		{name: "a loop without a pass row", subject: subject},
		{name: "a call without a loop", subject: idleCall("", "one", sumsAt, 10), passes: []reconcile.Outcome{senseOnly}},
		{name: "two pass rows for one loop", subject: subject,
			passes: []reconcile.Outcome{idlePass("subject"), idlePass("subject")}, idle: true},
		{name: "one of two pass rows filed", subject: subject,
			passes: []reconcile.Outcome{escalated, idlePass("subject")}},
		{name: "a call before the window", subject: idleCall("subject", "one", sumsAt.Add(-time.Second), 10),
			passes: passed, filter: coreagent.ModelCallFilter{Since: sumsAt}},
		{name: "a call at the end of the window", subject: idleCall("subject", "one", sumsAt.Add(time.Hour), 10),
			passes: passed, filter: coreagent.ModelCallFilter{Until: sumsAt.Add(time.Hour)}},
		{name: "another objective", subject: idleCall("subject", "two", sumsAt, 10),
			passes: passed, filter: coreagent.ModelCallFilter{ObjectiveID: "one"}},
		{name: "an objective the caller may not see", subject: idleCall("subject", "two", sumsAt, 10),
			passes: passed, filter: coreagent.ModelCallFilter{ObjectiveIDs: []string{"one"}}},
		{name: "a pass of a second objective with one action", subject: idleCall("subject", "two", sumsAt, 10),
			passes: passed, plans: []storage.ToolEvent{planRowOf("two", "subject", oneAction)}},
		{name: "a plan row of an objective with no calls", subject: subject, passes: passed,
			plans: []storage.ToolEvent{planRowOf("three", "elsewhere", oneAction)}, idle: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := idleStore(t, idleRecords{
				calls:  []coreagent.ModelCallRecord{idleCall("control", "one", sumsAt, 1), tc.subject},
				passes: append([]reconcile.Outcome{idlePass("control")}, tc.passes...),
				plans:  tc.plans,
			})
			got, err := s.SumIdleModelCalls(context.Background(), tc.filter)
			if err != nil {
				t.Fatalf("sum idle: %v", err)
			}
			calls, input := int64(1), int64(1)
			if tc.idle {
				calls, input = 2, 11
			}
			if got.Calls != calls || !reflect.DeepEqual(got.InputTokens, tokenSum(input, 0)) {
				t.Errorf("idle calls = %d, input %+v; want %d calls of %d input tokens", got.Calls, got.InputTokens, calls, input)
			}
		})
	}
}

func TestIdleModelCallsKeepUnknownTokensUnknown(t *testing.T) {
	n := func(v int) *int { return &v }
	said := idleCall("idle", "one", sumsAt, 100)
	said.CacheReadTokens, said.OutputTokens = n(0), n(7)
	agentRun := idleCall("idle", "one", sumsAt, 0)
	agentRun.Kind, agentRun.InputTokens = coreagent.CallCodingAgent, nil
	s := idleStore(t, idleRecords{
		calls:  []coreagent.ModelCallRecord{said, agentRun},
		passes: []reconcile.Outcome{idlePass("idle")},
	})
	got, err := s.SumIdleModelCalls(context.Background(), coreagent.ModelCallFilter{})
	if err != nil {
		t.Fatalf("sum idle: %v", err)
	}
	for _, tc := range []struct {
		name      string
		got, want coreagent.ModelCallTokenSum
	}{
		{"input", got.InputTokens, tokenSum(100, 1)},
		{"cache read", got.CacheReadTokens, tokenSum(0, 1)},
		{"cache write", got.CacheWriteTokens, noSum(2)},
		{"output", got.OutputTokens, tokenSum(7, 1)},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s = %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}
	if got.Calls != 2 {
		t.Errorf("idle calls = %d, want 2", got.Calls)
	}
}

func TestIdleModelCallsOfACallerWithNoObjectivesAreNone(t *testing.T) {
	s := idleStore(t, idleRecords{
		calls:  []coreagent.ModelCallRecord{idleCall("idle", "one", sumsAt, 1)},
		passes: []reconcile.Outcome{idlePass("idle")},
	})
	got, err := s.SumIdleModelCalls(context.Background(), coreagent.ModelCallFilter{ObjectiveIDs: []string{}})
	if err != nil {
		t.Fatalf("sum idle: %v", err)
	}
	if !reflect.DeepEqual(got, coreagent.ModelCallTotals{}) {
		t.Errorf("idle = %+v, want nothing", got)
	}
}
