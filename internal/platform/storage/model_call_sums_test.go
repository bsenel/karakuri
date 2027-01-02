package storage_test

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

var sumsAt = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

// sqlLog keeps the statements gorm ran.
type sqlLog struct {
	logger.Interface
	statements *[]string
}

func (l sqlLog) LogMode(logger.LogLevel) logger.Interface { return l }

func (l sqlLog) Trace(_ context.Context, _ time.Time, fc func() (string, int64), _ error) {
	sql, _ := fc()
	*l.statements = append(*l.statements, sql)
}

func sumsStore(t *testing.T) (*storage.GORMStorage, *[]string) {
	t.Helper()
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "sums.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	statements := &[]string{}
	s := storage.NewGORMStorage(db.Session(&gorm.Session{Logger: sqlLog{logger.Discard, statements}}))
	n := func(v int) *int { return &v }
	call := func(kind, objective string, at time.Time) coreagent.ModelCallRecord {
		return coreagent.ModelCallRecord{Call: coreagent.Call{Kind: kind, ObjectiveID: objective}, Provider: "claude", At: at}
	}

	a := call(coreagent.CallPlan, "one", sumsAt)
	a.SystemBytes, a.UserBytes = 10, 20
	a.LoopID = "loop-a"
	a.InputTokens, a.CacheReadTokens, a.OutputTokens = n(100), n(0), n(7)
	b := call(coreagent.CallPlan, "two", sumsAt.Add(time.Hour))
	b.SystemBytes, b.UserBytes, b.Failed = 1, 2, true
	b.InputTokens = n(50)
	c := call(coreagent.CallJudge, "one", sumsAt.Add(2*time.Hour))
	c.SystemBytes, c.UserBytes = 5, 6
	c.OutputTokens = n(3)
	// A digest names no objective.
	d := call(coreagent.CallReport, "", sumsAt.Add(3*time.Hour))
	d.UserBytes = 9
	// Saved out of kind order, so the order of the rows is the query's.
	for _, r := range []coreagent.ModelCallRecord{d, a, b, c} {
		if err := s.RecordModelCall(context.Background(), r); err != nil {
			t.Fatalf("record %s: %v", r.Kind, err)
		}
	}
	*statements = nil
	return s, statements
}

func tokenSum(sum, unknown int64) coreagent.ModelCallTokenSum {
	return coreagent.ModelCallTokenSum{Sum: &sum, UnknownCalls: unknown}
}

func noSum(unknown int64) coreagent.ModelCallTokenSum {
	return coreagent.ModelCallTokenSum{UnknownCalls: unknown}
}

func TestModelCallSumsByKindAreExactAndMadeInTheDatabase(t *testing.T) {
	s, statements := sumsStore(t)
	got, err := s.SumModelCalls(context.Background(), coreagent.ModelCallFilter{})
	if err != nil {
		t.Fatalf("sum: %v", err)
	}
	want := []coreagent.ModelCallSum{
		{Kind: coreagent.CallJudge, ModelCallTotals: coreagent.ModelCallTotals{
			Calls: 1, SystemBytes: 5, UserBytes: 6,
			InputTokens: noSum(1), CacheReadTokens: noSum(1), CacheWriteTokens: noSum(1), OutputTokens: tokenSum(3, 0),
		}},
		{Kind: coreagent.CallPlan, ModelCallTotals: coreagent.ModelCallTotals{
			Calls: 2, Failed: 1, SystemBytes: 11, UserBytes: 22,
			// A reported zero is a sum of 0; the other call did not say.
			InputTokens: tokenSum(150, 0), CacheReadTokens: tokenSum(0, 1), CacheWriteTokens: noSum(2), OutputTokens: tokenSum(7, 1),
		}},
		{Kind: coreagent.CallReport, ModelCallTotals: coreagent.ModelCallTotals{
			Calls: 1, UserBytes: 9,
			InputTokens: noSum(1), CacheReadTokens: noSum(1), CacheWriteTokens: noSum(1), OutputTokens: noSum(1),
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sums = %+v\nwant %+v", got, want)
	}
	if len(*statements) == 0 {
		t.Fatal("no statement was run")
	}
	for _, q := range *statements {
		if up := strings.ToUpper(q); !strings.Contains(up, "GROUP BY") || !strings.Contains(up, "SUM(") {
			t.Errorf("the sum is not made in the database: %s", q)
		}
	}
}

func TestModelCallSumsApplyEveryFilter(t *testing.T) {
	s, _ := sumsStore(t)
	// The same instants in another zone, which SQLite's text comparison must
	// not be fooled by.
	paris := time.FixedZone("", 2*60*60)
	for _, tc := range []struct {
		name   string
		filter coreagent.ModelCallFilter
		want   map[string]int64 // kind to calls
	}{
		{"since is inclusive", coreagent.ModelCallFilter{Since: sumsAt.Add(2 * time.Hour)},
			map[string]int64{"judge": 1, "report": 1}},
		{"since in another zone", coreagent.ModelCallFilter{Since: sumsAt.Add(2 * time.Hour).In(paris)},
			map[string]int64{"judge": 1, "report": 1}},
		{"until is exclusive", coreagent.ModelCallFilter{Until: sumsAt.Add(2 * time.Hour)},
			map[string]int64{"plan": 2}},
		{"until in another zone", coreagent.ModelCallFilter{Until: sumsAt.Add(2 * time.Hour).In(paris)},
			map[string]int64{"plan": 2}},
		{"objective", coreagent.ModelCallFilter{ObjectiveID: "one"},
			map[string]int64{"judge": 1, "plan": 1}},
		{"loop", coreagent.ModelCallFilter{ObjectiveID: "one", LoopID: "loop-a"},
			map[string]int64{"plan": 1}},
		{"another loop", coreagent.ModelCallFilter{ObjectiveID: "one", LoopID: "loop-b"},
			map[string]int64{}},
		{"a set of objectives", coreagent.ModelCallFilter{ObjectiveIDs: []string{"two"}},
			map[string]int64{"plan": 1}},
		{"an objective outside the set", coreagent.ModelCallFilter{ObjectiveID: "one", ObjectiveIDs: []string{"two"}},
			map[string]int64{}},
		{"an empty set", coreagent.ModelCallFilter{ObjectiveIDs: []string{}},
			map[string]int64{}},
		{"a window with no records", coreagent.ModelCallFilter{Since: sumsAt.Add(24 * time.Hour)},
			map[string]int64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := s.SumModelCalls(context.Background(), tc.filter)
			if err != nil {
				t.Fatalf("sum: %v", err)
			}
			got := map[string]int64{}
			for _, r := range rows {
				got[r.Kind] = r.Calls
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("calls by kind = %v, want %v", got, tc.want)
			}
		})
	}
}
