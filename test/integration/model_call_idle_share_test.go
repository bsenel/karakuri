package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/config"
	karakuriauth "github.com/bsenel/karakuri/internal/auth"
	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

type idleTokenShare struct {
	IdleTokens             *int64   `json:"idle_tokens"`
	Share                  *float64 `json:"share"`
	UnknownCalls           int64    `json:"unknown_calls"`
	UnknownCodingAgentRuns int64    `json:"unknown_coding_agent_runs"`
	Reason                 string   `json:"reason"`
}

type idleShare struct {
	Input      idleTokenShare `json:"input_tokens"`
	CacheRead  idleTokenShare `json:"cache_read_tokens"`
	CacheWrite idleTokenShare `json:"cache_write_tokens"`
	Output     idleTokenShare `json:"output_tokens"`
}

func (s idleShare) byType() map[string]idleTokenShare {
	return map[string]idleTokenShare{
		"input": s.Input, "cache read": s.CacheRead, "cache write": s.CacheWrite, "output": s.Output,
	}
}

func modelCallIdleShare(t *testing.T, baseURL, token string, query url.Values) idleShare {
	t.Helper()
	resp := doJSON(t, token, http.MethodGet, baseURL+"/api/v1/cost/calls?"+query.Encode(), nil)
	defer resp.Body.Close()
	assertStatus(t, resp, http.StatusOK)
	var answer struct {
		IdleShare *idleShare `json:"idle_share"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&answer); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if answer.IdleShare == nil {
		t.Fatal("the answer has no idle_share")
	}
	return *answer.IdleShare
}

// recordPasses keeps a pass row for each loop, and a plan row with one action
// for each loop that acted. The plan rows are kept under actedObjective, which
// is the objective of those loops' model calls, as the loop writes them.
func recordPasses(t *testing.T, dbPath, actedObjective string, idle, acted []string) {
	t.Helper()
	db, err := platformdb.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db handle: %v", err)
	}
	defer sqlDB.Close()
	store := storage.NewGORMStorage(db)
	ctx := context.Background()
	for _, loop := range append(append([]string{}, idle...), acted...) {
		if err := store.SaveReconcileOutcome(ctx, reconcile.Outcome{
			ID: "pass-" + loop, ObjectiveID: "one", LoopID: loop,
			Trigger: "schedule", StartedAt: callsAt, EndedAt: callsAt,
		}); err != nil {
			t.Fatalf("record pass: %v", err)
		}
	}
	for _, loop := range acted {
		if err := store.SaveToolEvent(ctx, storage.ToolEvent{
			ID: "plan-" + loop, ObjectiveID: actedObjective, Kind: storage.ToolEventPlan, CreatedAt: callsAt,
			PayloadJSON: fmt.Sprintf(`{"loop_id":%q,"actions":[{"capability":"send_message"}]}`, loop),
		}); err != nil {
			t.Fatalf("record plan: %v", err)
		}
	}
}

// usage is a call with its input, cache read, cache write and output tokens;
// -1 is one that was not reported.
func usage(kind, objectiveID, loop string, at time.Time, tokens ...int) coreagent.ModelCallRecord {
	n := func(v int) *int {
		if v < 0 {
			return nil
		}
		return &v
	}
	return coreagent.ModelCallRecord{
		Call: coreagent.Call{Kind: kind, ObjectiveID: objectiveID, LoopID: loop}, Provider: "claude", At: at,
		InputTokens: n(tokens[0]), CacheReadTokens: n(tokens[1]), CacheWriteTokens: n(tokens[2]), OutputTokens: n(tokens[3]),
	}
}

func checkShare(t *testing.T, name string, got idleTokenShare, idle int64, share float64, unknown, unknownRuns int64) {
	t.Helper()
	if got.Share == nil || got.IdleTokens == nil {
		t.Errorf("%s = %+v, want a share of %v", name, got, share)
		return
	}
	if math.Abs(*got.Share-share) > 1e-9 || *got.IdleTokens != idle {
		t.Errorf("%s: share %v of %d idle tokens, want %v of %d", name, *got.Share, *got.IdleTokens, share, idle)
	}
	if got.UnknownCalls != unknown || got.UnknownCodingAgentRuns != unknownRuns || got.Reason != "" {
		t.Errorf("%s = %+v, want %d unknown, %d of them coding agent runs, and no reason", name, got, unknown, unknownRuns)
	}
}

func noShare(t *testing.T, name string, got idleTokenShare) {
	t.Helper()
	if got.Share != nil || got.Reason == "" {
		t.Errorf("%s = %+v, want no share and a reason", name, got)
	}
}

func TestModelCallIdleShare(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "idle.db")
	baseURL, adminToken, cleanup := startServerWith(t, func(cfg *config.Config) {
		cfg.Database.DSN = dbPath
	})
	defer cleanup()

	hour := func(n int) time.Time { return callsAt.Add(time.Duration(n) * time.Hour) }
	window := func(n int) url.Values {
		return url.Values{"since": {hour(n).Format(time.RFC3339)}, "until": {hour(n + 1).Format(time.RFC3339)}}
	}
	agent, plan, report := coreagent.CallCodingAgent, coreagent.CallPlan, coreagent.CallReport
	recordModelCalls(t, dbPath,
		// Hour 0: coding agent runs beside server calls.
		usage(plan, "one", "idle-a", hour(0), 100, 10, 0, 5),
		usage(agent, "one", "acted", hour(0), 300, 90, -1, 15),
		usage(agent, "one", "idle-a", hour(0), -1, -1, -1, -1),
		usage(report, "", "", hour(0), 100, 0, 20, -1),
		// Hour 1: no coding agent run reported anything.
		usage(plan, "one", "idle-b", hour(1), 100, 10, 1, 5),
		usage(agent, "one", "idle-b", hour(1), -1, -1, -1, -1),
		// Hour 2: input never reported, and a reported zero of cache reads.
		usage(plan, "one", "idle-c", hour(2), -1, 0, 4, 4),
		usage(plan, "one", "acted", hour(2), -1, 0, 4, -1),
		// Hour 3: only the call that was not idle reported input.
		usage(plan, "one", "idle-d", hour(3), -1, 1, 1, 1),
		usage(plan, "one", "acted", hour(3), 8, 1, 1, 1),
		// Hour 4: no idle call at all.
		usage(plan, "one", "acted", hour(4), 8, 1, 1, 1),
	)
	recordPasses(t, dbPath, "one", []string{"idle-a", "idle-b", "idle-c", "idle-d"}, []string{"acted"})

	got := modelCallIdleShare(t, baseURL, adminToken, window(0))
	checkShare(t, "input", got.Input, 100, 0.2, 1, 1)
	checkShare(t, "cache read", got.CacheRead, 10, 0.1, 1, 1)
	checkShare(t, "output", got.Output, 5, 0.25, 2, 1)
	// One run reported nothing at all, and the other no cache write.
	noShare(t, "cache write", got.CacheWrite)
	if !strings.Contains(got.CacheWrite.Reason, "coding agent usage is unknown") ||
		got.CacheWrite.UnknownCalls != 2 || got.CacheWrite.UnknownCodingAgentRuns != 2 {
		t.Errorf("cache write = %+v, want coding agent usage unknown, for 2 runs", got.CacheWrite)
	}

	for name, s := range modelCallIdleShare(t, baseURL, adminToken, window(1)).byType() {
		noShare(t, "runs that report nothing, "+name, s)
		if !strings.Contains(s.Reason, "coding agent usage is unknown") || s.UnknownCalls != 1 || s.UnknownCodingAgentRuns != 1 {
			t.Errorf("runs that report nothing, %s = %+v", name, s)
		}
	}

	got = modelCallIdleShare(t, baseURL, adminToken, window(2))
	noShare(t, "no call reported input", got.Input)
	noShare(t, "a total of zero", got.CacheRead)
	checkShare(t, "half of the cache write", got.CacheWrite, 4, 0.5, 0, 0)
	checkShare(t, "all reported output is idle", got.Output, 4, 1, 1, 0)

	// The idle call did not report input, so its share of it is not 0.
	got = modelCallIdleShare(t, baseURL, adminToken, window(3))
	noShare(t, "no idle call reported input", got.Input)

	// Every call reported and none was idle: that is a real 0.
	got = modelCallIdleShare(t, baseURL, adminToken, window(4))
	checkShare(t, "no idle call", got.Input, 0, 0, 0, 0)

	for name, s := range modelCallIdleShare(t, baseURL, adminToken, window(24)).byType() {
		noShare(t, "an empty window, "+name, s)
		if strings.Contains(s.Reason, "coding agent") || s.UnknownCalls != 0 || s.IdleTokens != nil {
			t.Errorf("an empty window, %s = %+v", name, s)
		}
	}
}

func TestModelCallIdleShareIsConfinedToTheCallersTwins(t *testing.T) {
	dbPath, svc, acmeEng, globexEng := seedTenancy(t)
	baseURL, adminToken, cleanup := startServerWith(t, func(cfg *config.Config) {
		cfg.Database.DSN = dbPath
	})
	defer cleanup()

	ctx := context.Background()
	mine := createTwin(t, baseURL, adminToken, "acme twin")
	theirs := createTwin(t, baseURL, adminToken, "globex twin")
	if err := svc.SetResourceContainers(ctx, "twin", mine, []string{acmeEng.ID}); err != nil {
		t.Fatalf("place acme twin: %v", err)
	}
	if err := svc.SetResourceContainers(ctx, "twin", theirs, []string{globexEng.ID}); err != nil {
		t.Fatalf("place globex twin: %v", err)
	}
	myObjective := createObjective(t, baseURL, adminToken, mine, "mine")
	theirObjective := createObjective(t, baseURL, adminToken, theirs, "theirs")
	recordModelCalls(t, dbPath,
		usage(coreagent.CallPlan, myObjective, "idle-mine", callsAt, 1, -1, -1, -1),
		usage(coreagent.CallPlan, myObjective, "acted", callsAt, 3, -1, -1, -1),
		usage(coreagent.CallPlan, theirObjective, "idle-theirs", callsAt, 100, -1, -1, -1),
		usage(coreagent.CallReport, "", "", callsAt, 1000, -1, -1, -1),
	)
	recordPasses(t, dbPath, myObjective, []string{"idle-mine", "idle-theirs"}, []string{"acted"})

	admin := modelCallIdleShare(t, baseURL, adminToken, nil)
	checkShare(t, "admin input", admin.Input, 101, 101.0/1104, 0, 0)

	token := createScopedUser(t, baseURL, adminToken, "olive", karakuriauth.RoleOperator, acmeEng.Label())
	got := modelCallIdleShare(t, baseURL, token, nil)
	checkShare(t, "olive input", got.Input, 1, 0.25, 0, 0)
}
