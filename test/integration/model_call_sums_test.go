package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/bsenel/karakuri/auth"
	"github.com/bsenel/karakuri/config"
	karakuriauth "github.com/bsenel/karakuri/internal/auth"
	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

var callsAt = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func recordModelCalls(t *testing.T, dbPath string, records ...coreagent.ModelCallRecord) {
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
	for _, r := range records {
		if err := store.RecordModelCall(context.Background(), r); err != nil {
			t.Fatalf("record %s: %v", r.Kind, err)
		}
	}
}

func modelCall(kind, objective string, at time.Time, input int) coreagent.ModelCallRecord {
	return coreagent.ModelCallRecord{
		Call: coreagent.Call{Kind: kind, ObjectiveID: objective}, Provider: "claude",
		SystemBytes: 10, UserBytes: 20, InputTokens: &input, At: at,
	}
}

func modelCalls(t *testing.T, baseURL, token string, query url.Values) coreagent.ModelCallReport {
	t.Helper()
	resp := doJSON(t, token, http.MethodGet, baseURL+"/api/v1/cost/calls?"+query.Encode(), nil)
	defer resp.Body.Close()
	assertStatus(t, resp, http.StatusOK)
	var report coreagent.ModelCallReport
	if err := json.NewDecoder(resp.Body).Decode(&report); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return report
}

// inputByKind is enough to tell which records were counted: each has its own
// power of ten.
func inputByKind(r coreagent.ModelCallReport) map[string]int64 {
	out := map[string]int64{}
	for _, row := range r.Kinds {
		if row.InputTokens.Sum != nil {
			out[row.Kind] = *row.InputTokens.Sum
		}
	}
	return out
}

func TestModelCallSumsRoute(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "calls.db")
	baseURL, adminToken, cleanup := startServerWith(t, func(cfg *config.Config) {
		cfg.Database.DSN = dbPath
	})
	defer cleanup()

	// The body as it is written: no records is an empty list and null sums.
	resp := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/cost/calls", nil)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	assertStatus(t, resp, http.StatusOK)
	var empty map[string]any
	if err := json.Unmarshal(body, &empty); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	if kinds, ok := empty["kinds"].([]any); !ok || len(kinds) != 0 {
		t.Errorf("kinds with no records = %v, want []", empty["kinds"])
	}
	total, _ := empty["total"].(map[string]any)
	input, _ := total["input_tokens"].(map[string]any)
	if sum, present := input["sum"]; !present || sum != nil {
		t.Errorf("input sum with no records = %v, want null", input["sum"])
	}

	failed := modelCall(coreagent.CallPlan, "two", callsAt.Add(time.Hour), 0)
	failed.Failed, failed.InputTokens = true, nil
	recordModelCalls(t, dbPath,
		modelCall(coreagent.CallPlan, "one", callsAt, 1),
		modelCall(coreagent.CallPlan, "two", callsAt.Add(time.Hour), 10),
		failed,
		modelCall(coreagent.CallJudge, "one", callsAt.Add(2*time.Hour), 100),
		modelCall(coreagent.CallReport, "", callsAt.Add(3*time.Hour), 1000),
	)

	all := modelCalls(t, baseURL, adminToken, nil)
	kinds := []string{}
	for _, row := range all.Kinds {
		kinds = append(kinds, row.Kind)
	}
	if want := []string{"judge", "plan", "report"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
	sum := int64(1111)
	want := coreagent.ModelCallTotals{
		Calls: 5, Failed: 1, SystemBytes: 50, UserBytes: 100,
		InputTokens:      coreagent.ModelCallTokenSum{Sum: &sum, UnknownCalls: 1},
		CacheReadTokens:  coreagent.ModelCallTokenSum{UnknownCalls: 5},
		CacheWriteTokens: coreagent.ModelCallTokenSum{UnknownCalls: 5},
		OutputTokens:     coreagent.ModelCallTokenSum{UnknownCalls: 5},
	}
	if !reflect.DeepEqual(all.Total, want) {
		t.Errorf("total = %+v, want %+v", all.Total, want)
	}

	at := func(d time.Duration) string { return callsAt.Add(d).Format(time.RFC3339) }
	for _, tc := range []struct {
		name  string
		query url.Values
		want  map[string]int64
	}{
		{"since", url.Values{"since": {at(2 * time.Hour)}}, map[string]int64{"judge": 100, "report": 1000}},
		{"until", url.Values{"until": {at(2 * time.Hour)}}, map[string]int64{"plan": 11}},
		{"objective", url.Values{"objective": {"one"}}, map[string]int64{"plan": 1, "judge": 100}},
		{"all three", url.Values{"since": {at(time.Hour)}, "until": {at(3 * time.Hour)}, "objective": {"one"}},
			map[string]int64{"judge": 100}},
	} {
		if got := inputByKind(modelCalls(t, baseURL, adminToken, tc.query)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: input by kind = %v, want %v", tc.name, got, tc.want)
		}
	}

	for _, param := range []string{"since", "until"} {
		resp := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/cost/calls?"+param+"=yesterday", nil)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s=yesterday answered %d, want 400", param, resp.StatusCode)
		}
	}

	viewer := createScopedUser(t, baseURL, adminToken, "vera", karakuriauth.RoleViewer, "*")
	resp = doJSON(t, viewer, http.MethodGet, baseURL+"/api/v1/cost/calls", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("a viewer, without cost:read, got %d, want 403", resp.StatusCode)
	}
}

// A twin a caller is explicitly denied is left out of the sums, though the
// rest of their grants reach every twin.
func TestModelCallSumsLeaveOutADeniedTwin(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "calls.db")
	baseURL, adminToken, cleanup := startServerWith(t, func(cfg *config.Config) {
		cfg.Database.DSN = dbPath
	})
	defer cleanup()

	kept := createTwin(t, baseURL, adminToken, "kept twin")
	denied := createTwin(t, baseURL, adminToken, "denied twin")
	recordModelCalls(t, dbPath,
		modelCall(coreagent.CallPlan, createObjective(t, baseURL, adminToken, kept, "kept"), callsAt, 1),
		modelCall(coreagent.CallPlan, createObjective(t, baseURL, adminToken, denied, "denied"), callsAt, 10),
	)
	token := createScopedUser(t, baseURL, adminToken, "dana", karakuriauth.RoleOperator, "*")
	if got := inputByKind(modelCalls(t, baseURL, token, nil)); !reflect.DeepEqual(got, map[string]int64{"plan": 11}) {
		t.Fatalf("before the deny = %v, want both twins' calls", got)
	}

	denyTwin(t, dbPath, "dana", denied)
	if got := inputByKind(modelCalls(t, baseURL, token, nil)); !reflect.DeepEqual(got, map[string]int64{"plan": 1}) {
		t.Errorf("after the deny = %v, want only the kept twin's calls", got)
	}
}

// denyTwin takes twin:read on one twin back from a principal. No route writes a
// role, so it goes into the auth store.
func denyTwin(t *testing.T, dbPath, principal, twinID string) {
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
	store, err := karakuriauth.NewStore(db)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	ctx := context.Background()
	role := auth.Role{Name: "deny-twin", Policies: []auth.Policy{
		auth.Deny("deny-twin-read", karakuriauth.ActionTwinRead, "*"),
	}}
	if err := store.PutRole(ctx, role); err != nil {
		t.Fatalf("put role: %v", err)
	}
	if err := store.PutBinding(ctx, auth.RoleBinding{
		ID: "deny-" + principal, PrincipalID: principal, Role: role.Name, Scope: "twin:" + twinID,
	}); err != nil {
		t.Fatalf("put binding: %v", err)
	}
}

// A caller counts the calls of objectives of the twins they may read, and no
// others. A call without an objective belongs to no twin, so it is shown only
// to a caller whose read is not narrowed to some twins.
func TestModelCallSumsAreConfinedToTheCallersTwins(t *testing.T) {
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
		modelCall(coreagent.CallPlan, myObjective, callsAt, 1),
		modelCall(coreagent.CallPlan, theirObjective, callsAt, 10),
		modelCall(coreagent.CallReport, "", callsAt, 100),
	)

	if got := inputByKind(modelCalls(t, baseURL, adminToken, nil)); !reflect.DeepEqual(got, map[string]int64{"plan": 11, "report": 100}) {
		t.Errorf("admin = %v, want every call", got)
	}
	for user, scope := range map[string]string{"olive": acmeEng.Label(), "scout": "twin:" + mine} {
		token := createScopedUser(t, baseURL, adminToken, user, karakuriauth.RoleOperator, scope)
		if got := inputByKind(modelCalls(t, baseURL, token, nil)); !reflect.DeepEqual(got, map[string]int64{"plan": 1}) {
			t.Errorf("%s = %v, want only the calls of the acme twin's objective", user, got)
		}
		if got := modelCalls(t, baseURL, token, url.Values{"objective": {theirObjective}}); got.Total.Calls != 0 {
			t.Errorf("%s asking for the other tenant's objective counted %d calls", user, got.Total.Calls)
		}
	}
}
