package storage_test

import (
	"context"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/platform/storage"
	"gorm.io/gorm"
)

var (
	countFrom = time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	countTo   = countFrom.Add(24 * time.Hour)
)

type countGroup struct {
	capability string
	success    bool
}

// seedCountRows saves rows that differ in every column a count can narrow by,
// including one on each bound of the window and one just outside each.
func seedCountRows(t *testing.T, s *storage.GORMStorage) {
	t.Helper()
	inside := countFrom.Add(time.Hour)
	rows := []storage.ToolEvent{
		{ID: "before-from", ObjectiveID: "obj-1", Capability: "git.push", Success: true, CreatedAt: countFrom.Add(-time.Second)},
		{ID: "at-from", ObjectiveID: "obj-1", Capability: "git.push", Success: true, CreatedAt: countFrom},
		{ID: "ok-1", ObjectiveID: "obj-1", Capability: "git.push", Success: true, CreatedAt: inside},
		{ID: "failed-1", ObjectiveID: "obj-1", Capability: "git.push", CreatedAt: inside},
		{ID: "failed-2", ObjectiveID: "obj-2", Capability: "git.push", CreatedAt: inside},
		{ID: "other-cap", ObjectiveID: "obj-2", Capability: "test.run", CreatedAt: inside, AgentID: "agent-1"},
		{ID: "no-cap", ObjectiveID: "obj-3", CreatedAt: inside, Provider: "provider-1", Model: "model-1"},
		{ID: "at-to", ObjectiveID: "obj-1", Capability: "test.run", Success: true, CreatedAt: countTo},
		{ID: "after-to", ObjectiveID: "obj-1", Capability: "test.run", Success: true, CreatedAt: countTo.Add(time.Second)},
		{ID: "rejected", ObjectiveID: "obj-1", Kind: storage.ToolEventRejection, CreatedAt: inside, TemplateID: "template-1"},
		{ID: "rejected-terminal", ObjectiveID: "obj-1", Kind: storage.ToolEventRejection, EscalationReason: "rejected_at_checkpoint", CreatedAt: inside, BoundsViolation: true},
		{ID: "escalated", ObjectiveID: "obj-2", Kind: storage.ToolEventEscalation, EscalationReason: "low_confidence", CreatedAt: inside},
	}
	for _, r := range rows {
		r.PayloadJSON = `{"note":"a payload no count needs"}`
		if err := s.SaveToolEvent(context.Background(), r); err != nil {
			t.Fatalf("save %s: %v", r.ID, err)
		}
	}
}

// listedCounts is what the count has to agree with: the rows ListToolEvents
// gives for the same narrowing, counted in Go.
func listedCounts(t *testing.T, s *storage.GORMStorage, f storage.ToolEventCountFilter) map[countGroup]int {
	t.Helper()
	list := f.ToolEventFilter
	list.Limit = 0
	events, err := s.ListToolEvents(context.Background(), list)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	out := map[countGroup]int{}
	for _, e := range events {
		if f.NoEscalationReason && e.EscalationReason != "" {
			continue
		}
		if f.CreatedAtUntil != nil && e.CreatedAt.After(*f.CreatedAtUntil) {
			continue
		}
		out[countGroup{e.Capability, e.Success}]++
	}
	return out
}

func countedGroups(t *testing.T, s *storage.GORMStorage, f storage.ToolEventCountFilter) map[countGroup]int {
	t.Helper()
	counts, err := s.CountToolEvents(context.Background(), f)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	out := map[countGroup]int{}
	for _, c := range counts {
		g := countGroup{c.Capability, c.Success}
		if _, seen := out[g]; seen {
			t.Errorf("group %+v returned twice", g)
		}
		out[g] = c.Count
	}
	return out
}

func totalCount(groups map[countGroup]int) int {
	n := 0
	for _, c := range groups {
		n += c
	}
	return n
}

func TestCountToolEventsMatchesListToolEvents(t *testing.T) {
	s, _ := newStoreWithDB(t)
	seedCountRows(t, s)

	from, to := countFrom, countTo
	zonedFrom := countFrom.In(time.FixedZone("east", 5*60*60))
	zonedTo := countTo.In(time.FixedZone("west", -8*60*60))
	violation := true
	type filter = storage.ToolEventFilter

	cases := []struct {
		name  string
		f     storage.ToolEventCountFilter
		total int
	}{
		{"everything", storage.ToolEventCountFilter{}, 12},
		{"kind", storage.ToolEventCountFilter{ToolEventFilter: filter{Kind: storage.ToolEventExecute}}, 9},
		{"set of objectives", storage.ToolEventCountFilter{ToolEventFilter: filter{ObjectiveIDs: []string{"obj-2", "obj-3"}}}, 4},
		{"lower bound is inclusive", storage.ToolEventCountFilter{ToolEventFilter: filter{CreatedAtSince: &from}}, 11},
		{"before is exclusive", storage.ToolEventCountFilter{ToolEventFilter: filter{CreatedAtSince: &from, CreatedAtBefore: &to}}, 9},
		{"until is inclusive", storage.ToolEventCountFilter{ToolEventFilter: filter{CreatedAtSince: &from}, CreatedAtUntil: &to}, 10},
		{"bounds in another zone", storage.ToolEventCountFilter{ToolEventFilter: filter{CreatedAtSince: &zonedFrom}, CreatedAtUntil: &zonedTo}, 10},
		{"empty escalation reason", storage.ToolEventCountFilter{NoEscalationReason: true}, 10},
		{"decided rejections", storage.ToolEventCountFilter{ToolEventFilter: filter{Kind: storage.ToolEventRejection}, NoEscalationReason: true}, 1},
		{"one objective", storage.ToolEventCountFilter{ToolEventFilter: filter{ObjectiveID: "obj-3"}}, 1},
		{"agent", storage.ToolEventCountFilter{ToolEventFilter: filter{AgentID: "agent-1"}}, 1},
		{"provider", storage.ToolEventCountFilter{ToolEventFilter: filter{Provider: "provider-1"}}, 1},
		{"model", storage.ToolEventCountFilter{ToolEventFilter: filter{Model: "model-1"}}, 1},
		{"template", storage.ToolEventCountFilter{ToolEventFilter: filter{TemplateID: "template-1"}}, 1},
		{"bounds violation", storage.ToolEventCountFilter{ToolEventFilter: filter{BoundsViolation: &violation}}, 1},
		{"limit does not cap a count", storage.ToolEventCountFilter{ToolEventFilter: filter{Limit: 1, OldestFirst: true}}, 12},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := listedCounts(t, s, tc.f)
			// Guards the oracle itself: a seed that stopped exercising a
			// case would otherwise let the two sides agree on nothing.
			if totalCount(want) != tc.total {
				t.Fatalf("listed rows = %d, want %d", totalCount(want), tc.total)
			}
			if got := countedGroups(t, s, tc.f); !maps.Equal(got, want) {
				t.Errorf("counts = %v, want %v", got, want)
			}
		})
	}
}

// A scope that covers no objective counts nothing. Counting everything there
// would hand one tenant the numbers of all the others.
func TestCountToolEventsEmptyScopeCountsNothing(t *testing.T) {
	s, _ := newStoreWithDB(t)
	seedCountRows(t, s)

	got := countedGroups(t, s, storage.ToolEventCountFilter{
		ToolEventFilter: storage.ToolEventFilter{ObjectiveIDs: []string{}},
	})
	if len(got) != 0 {
		t.Errorf("counts for an empty scope = %v, want none", got)
	}
}

// The count is the database's work: it groups there, and reads no payload.
func TestCountToolEventsGroupsWithoutReadingPayloads(t *testing.T) {
	s, db := newStoreWithDB(t)
	seedCountRows(t, s)

	var statements []string
	capture := func(tx *gorm.DB) {
		statements = append(statements, strings.ToLower(tx.Statement.SQL.String()))
	}
	if err := db.Callback().Query().After("gorm:query").Register("test:capture_query", capture); err != nil {
		t.Fatalf("register query callback: %v", err)
	}
	if err := db.Callback().Row().After("gorm:row").Register("test:capture_row", capture); err != nil {
		t.Fatalf("register row callback: %v", err)
	}
	if err := db.Callback().Raw().After("gorm:raw").Register("test:capture_raw", capture); err != nil {
		t.Fatalf("register raw callback: %v", err)
	}

	countedGroups(t, s, storage.ToolEventCountFilter{})

	if len(statements) == 0 {
		t.Fatal("no statement captured")
	}
	for _, sql := range statements {
		if !strings.Contains(sql, "group by") {
			t.Errorf("statement does not group in the database: %s", sql)
		}
		if strings.Contains(sql, "payload_json") || strings.Contains(sql, "select *") {
			t.Errorf("statement reads payloads: %s", sql)
		}
	}
}

// A row stored with another zone's offset would sort by its digits in SQLite,
// and a bound would drop or keep it wrongly. That includes a row saved with no
// time of its own, which is stamped on the way in.
func TestCountToolEventsUntilKeepsRowsSavedInAnotherZone(t *testing.T) {
	local := time.Local
	time.Local = time.FixedZone("east", 5*60*60)
	t.Cleanup(func() { time.Local = local })

	s, _ := newStoreWithDB(t)
	for _, r := range []storage.ToolEvent{
		{ID: "stamped-on-save"},
		{ID: "stamped-east", CreatedAt: time.Now().Add(-time.Minute).In(time.Local)},
	} {
		if err := s.SaveToolEvent(context.Background(), r); err != nil {
			t.Fatalf("save %s: %v", r.ID, err)
		}
	}

	until := time.Now().Add(time.Minute).UTC()
	got := countedGroups(t, s, storage.ToolEventCountFilter{CreatedAtUntil: &until})
	if totalCount(got) != 2 {
		t.Errorf("counted rows = %d, want 2", totalCount(got))
	}
}
