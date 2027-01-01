package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/config"
	domainsw "github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/api"
	"github.com/bsenel/karakuri/internal/app"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/event"
	objectivepkg "github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/feature/audit"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"github.com/bsenel/karakuri/internal/platform/tools"
)

// startServer starts the API server on a random port and returns the base URL + cleanup func.
// testAdminPassword is the bootstrap administrator's password across the suite.
const testAdminPassword = "integration-test-admin-pw"

// startServer boots the real API app and returns its base URL plus an access
// token for the bootstrap administrator. Auth is not optional any more, so
// every test needs a credential; tests that care about authorization mint their
// own principals from this one.
func startServer(t *testing.T) (baseURL string, adminToken string, cleanup func()) {
	return startServerWith(t, nil)
}

// startServerWith is startServer with a hook to adjust configuration before the
// app is built. The quota tests use it to set a limit low enough to trip
// deliberately; everything else takes the defaults. extra registers
// capabilities no pack ships, such as a verifier declaring a metric for a
// measured criterion.
func startServerWith(t *testing.T, configure func(*config.Config), extra ...capability.Capability) (baseURL string, adminToken string, cleanup func()) {
	t.Helper()

	apiApp, token, removeDB := newTestApp(t, configure, extra...)
	// Listen on a random port
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		removeDB()
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()

	srv := &http.Server{Handler: validateResponses(t, apiApp.Handler())}
	go func() { _ = srv.Serve(ln) }()

	base := "http://" + addr

	// Wait for server to be ready
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(base + "/api/v1/health")
		if err == nil {
			resp.Body.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	return base, token, func() {
		_ = srv.Shutdown(context.Background())
		removeDB()
	}
}

// onTestGateway, when set, is handed the gateway newTestApp builds, so a test
// can serve a pack behind it before the app is built.
var onTestGateway func(*gateway.Gateway)

// onTestProviders, when set, may replace the model providers newTestApp
// registers before the app is built.
var onTestProviders func(*llm.Registry)

// testPacks are domain packs newTestApp registers beside the software pack.
var testPacks []domain.Pack

// newTestApp builds the whole app on a temporary database and returns it with
// an admin token, without serving it. A test that inspects the router itself
// (the OpenAPI coverage check) needs the app, not a URL. Its models are local
// stand-ins; see standInModels.
func newTestApp(t *testing.T, configure func(*config.Config), extra ...capability.Capability) (*api.App, string, func()) {
	t.Helper()
	standInModels(t)

	// Create a temp SQLite file
	dbFile, err := os.CreateTemp("", "karakuri-test-*.db")
	if err != nil {
		t.Fatalf("create temp db: %v", err)
	}
	dbPath := dbFile.Name()
	dbFile.Close()

	cfg := config.Default()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = dbPath
	// A fixed signing key and a known bootstrap password keep the suite
	// deterministic; without the password the server refuses to start.
	cfg.Auth.JWT.Keys = []config.JWTKeyConfig{{
		ID: "test", Algorithm: "HS256", Active: true,
		Secret: strings.Repeat("integration-test-signing-key", 2),
	}}
	t.Setenv(cfg.Auth.Bootstrap.EnvVar, testAdminPassword)
	// httptest serves plain HTTP, and Go's cookie jar — unlike a browser, which
	// trusts localhost — will not send a Secure cookie over it. Without this the
	// cookie-session tests would fail for a reason that has nothing to do with
	// what they are testing. It is the same switch a developer flips locally.
	cfg.Auth.Cookies.InsecureAllowHTTP = true
	cfg.Git.RepoPath = t.TempDir()
	cfg.Git.WorktreeBase = "worktrees"
	cfg.Git.BaseBranch = "main"
	cfg.Git.BranchPrefix = "karakuri"
	cfg.Observability.Exporters = nil
	// The suite makes far more requests in a few seconds than any human would,
	// so the shipped rate limit would throttle tests that are not about
	// throttling. Cases that want the limiter set their own.
	cfg.Quota.RequestsPerMinute = 100000
	if configure != nil {
		configure(cfg)
	}

	// Open DB and run migrations
	gormDB, err := platformdb.Open(cfg.Database.Driver, cfg.Database.DSN)
	if err != nil {
		os.Remove(dbPath)
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(gormDB, cfg.Database.DSN); err != nil {
		os.Remove(dbPath)
		t.Fatalf("migrate db: %v", err)
	}
	store := storage.NewGORMStorage(gormDB)

	// LLM providers. standInModels has pointed Claude at a local stand-in.
	providers := llm.NewRegistry(nil)
	claude, err := llm.NewClaudeProvider(llm.WithClaudeModel("claude-sonnet-4-6"))
	if err != nil {
		os.Remove(dbPath)
		t.Fatalf("claude provider: %v", err)
	}
	providers.Register(claude)
	if onTestProviders != nil {
		onTestProviders(providers)
	}

	// Observability — empty registry is fine
	exporters := observability.NewExporterRegistry()
	otel := observability.NewOTel(exporters)

	toolReg := tools.NewRegistry()
	hub := event.NewHub()
	capReg := capability.NewRegistry()
	envReg := environment.NewRegistry()
	domReg := domain.NewRegistry()

	// Register universal capabilities
	for _, cap := range capability.Universal {
		_ = capReg.Register(cap)
	}

	// Register software domain pack (enabled)
	swPack := domainsw.New()
	ctx := context.Background()
	if err := domReg.Register(ctx, swPack, domain.Config{}); err != nil {
		t.Logf("domain register (non-fatal): %v", err)
	}
	for _, cap := range swPack.Capabilities() {
		_ = capReg.Register(cap)
	}
	for _, c := range extra {
		if err := capReg.Register(c); err != nil {
			os.Remove(dbPath)
			t.Fatalf("register %s: %v", c.ID, err)
		}
	}
	for _, factory := range swPack.EnvironmentFactories() {
		_ = envReg.Register(factory)
	}
	var templates []objectivepkg.Template
	templates = append(templates, swPack.ObjectiveTemplates()...)
	for _, pack := range testPacks {
		if err := domReg.Register(ctx, pack, domain.Config{}); err != nil {
			os.Remove(dbPath)
			t.Fatalf("register pack %s: %v", pack.ID(), err)
		}
		for _, cap := range pack.Capabilities() {
			_ = capReg.Register(cap)
		}
		for _, factory := range pack.EnvironmentFactories() {
			_ = envReg.Register(factory)
		}
		templates = append(templates, pack.ObjectiveTemplates()...)
	}

	authDeps, err := app.BuildAuth(ctx, gormDB, store, cfg)
	if err != nil {
		os.Remove(dbPath)
		t.Fatalf("build auth: %v", err)
	}
	quotaDeps, err := app.BuildQuota(ctx, gormDB, cfg, hub)
	if err != nil {
		os.Remove(dbPath)
		t.Fatalf("build quota: %v", err)
	}
	t.Cleanup(func() { _ = quotaDeps.Close() })

	// The audit retention as bootstrap resolves it: no floor configured means
	// the package floor.
	auditKeep := audit.Retention{FloorDays: cfg.Audit.Retention.FloorDays, Days: cfg.Audit.Retention.Days}
	if auditKeep.FloorDays == 0 {
		auditKeep.FloorDays = audit.FloorDays
	}
	gw := gateway.New(store, quotaDeps, quotaDeps.Costs)
	if onTestGateway != nil {
		onTestGateway(gw)
	}
	apiApp := api.NewApp(cfg, store, providers, toolReg, exporters, hub, otel, capReg, envReg, domReg, templates, auditKeep, nil, nil, "", authDeps, quotaDeps, gw)

	pair, err := authDeps.Tokens.IssueForPassword(ctx, cfg.Auth.Bootstrap.AdminID, testAdminPassword)
	if err != nil {
		os.Remove(dbPath)
		t.Fatalf("issue admin token: %v", err)
	}

	return apiApp, pair.AccessToken, func() { os.Remove(dbPath) }
}

// doJSON issues an HTTP request with a JSON body. An empty token sends the
// request unauthenticated, which is what the 401 cases want.
func doJSON(t *testing.T, token, method, url string, body any) *http.Response {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	return resp
}

// decodeJSON decodes the response body into a map.
func decodeJSON(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	return m
}

// decodeJSONSlice decodes the response body into a slice of maps.
func decodeJSONSlice(t *testing.T, resp *http.Response) []any {
	t.Helper()
	defer resp.Body.Close()
	var s []any
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		t.Fatalf("decode json slice: %v", err)
	}
	return s
}

// assertStatus checks the response status code.
func assertStatus(t *testing.T, resp *http.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("expected status %d, got %d: %s", want, resp.StatusCode, string(body))
	}
}

// assertField asserts that the map contains a key with a non-zero value.
func assertField(t *testing.T, m map[string]any, key string) {
	t.Helper()
	v, ok := m[key]
	if !ok {
		t.Fatalf("expected key %q in response, got keys: %v", key, mapKeys(m))
	}
	if v == nil || fmt.Sprintf("%v", v) == "" {
		t.Fatalf("expected non-empty value for key %q, got %v", key, v)
	}
}

func mapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// TestHealth verifies GET /api/v1/health returns 200 with status: ok — and,
// since Phase 14, that it does so without a credential: a load balancer and the
// SPA's login screen both have to reach it before they can authenticate.
func TestHealth(t *testing.T) {
	baseURL, _, cleanup := startServer(t)
	defer cleanup()

	resp, err := http.Get(baseURL + "/api/v1/health")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}
	assertStatus(t, resp, http.StatusOK)
	m := decodeJSON(t, resp)
	if m["status"] != "ok" {
		t.Fatalf("expected status=ok, got %v", m["status"])
	}
}

// TestTwinCRUD tests POST /twins, GET /twins/:id, GET /twins, PUT /twins/:id.
func TestTwinCRUD(t *testing.T) {
	baseURL, adminToken, cleanup := startServer(t)
	defer cleanup()

	t.Run("create", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/twins", map[string]any{
			"name":   "test-twin",
			"kind":   "assistant",
			"domain": "software",
		})
		assertStatus(t, resp, http.StatusOK)
		m := decodeJSON(t, resp)
		assertField(t, m, "id")
		assertField(t, m, "name")
	})

	t.Run("create_then_get", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/twins", map[string]any{
			"name":   "twin-for-get",
			"kind":   "executor",
			"domain": "software",
		})
		assertStatus(t, resp, http.StatusOK)
		created := decodeJSON(t, resp)
		id := created["id"].(string)

		resp2 := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/twins/"+id, nil)
		assertStatus(t, resp2, http.StatusOK)
		got := decodeJSON(t, resp2)
		if got["id"] != id {
			t.Fatalf("expected id=%s, got %v", id, got["id"])
		}
	})

	t.Run("list", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/twins", nil)
		assertStatus(t, resp, http.StatusOK)
		_ = decodeJSONSlice(t, resp)
	})

	t.Run("update", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/twins", map[string]any{
			"name":   "original-name",
			"kind":   "watcher",
			"domain": "software",
		})
		assertStatus(t, resp, http.StatusOK)
		created := decodeJSON(t, resp)
		id := created["id"].(string)

		resp2 := doJSON(t, adminToken, http.MethodPut, baseURL+"/api/v1/twins/"+id, map[string]any{
			"name": "updated-name",
		})
		assertStatus(t, resp2, http.StatusOK)
		updated := decodeJSON(t, resp2)
		if updated["name"] != "updated-name" {
			t.Fatalf("expected name=updated-name, got %v", updated["name"])
		}
	})
}

// TestObjectiveCRUD tests POST /objectives, GET /objectives/:id, GET /objectives, POST /objectives/:id/status.
func TestObjectiveCRUD(t *testing.T) {
	baseURL, adminToken, cleanup := startServer(t)
	defer cleanup()

	// Create a twin first
	twinResp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/twins", map[string]any{
		"name": "obj-twin", "kind": "assistant", "domain": "software",
	})
	assertStatus(t, twinResp, http.StatusOK)
	twinM := decodeJSON(t, twinResp)
	twinID := twinM["id"].(string)

	t.Run("create", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/objectives", map[string]any{
			"title":       "Test Objective",
			"description": "An integration test objective",
			"domain":      "software",
			"priority":    1,
			"twin_id":     twinID,
			"template_id": "software.objective.code_review",
		})
		assertStatus(t, resp, http.StatusOK)
		m := decodeJSON(t, resp)
		assertField(t, m, "id")
		assertField(t, m, "title")
	})

	t.Run("create_then_get", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/objectives", map[string]any{
			"title":       "Objective for Get",
			"domain":      "software",
			"template_id": "software.objective.code_review",
		})
		assertStatus(t, resp, http.StatusOK)
		created := decodeJSON(t, resp)
		id := created["id"].(string)

		resp2 := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/objectives/"+id, nil)
		assertStatus(t, resp2, http.StatusOK)
		got := decodeJSON(t, resp2)
		if got["id"] != id {
			t.Fatalf("expected id=%s, got %v", id, got["id"])
		}
	})

	t.Run("list", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/objectives", nil)
		assertStatus(t, resp, http.StatusOK)
		_ = decodeJSONSlice(t, resp)
	})

	t.Run("update_status", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/objectives", map[string]any{
			"title":       "Status Objective",
			"domain":      "software",
			"template_id": "software.objective.code_review",
		})
		assertStatus(t, resp, http.StatusOK)
		created := decodeJSON(t, resp)
		id := created["id"].(string)

		resp2 := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/objectives/"+id+"/status", map[string]any{
			"status": "active",
		})
		assertStatus(t, resp2, http.StatusOK)
		m := decodeJSON(t, resp2)
		if m["status"] != "active" {
			t.Fatalf("expected status=active, got %v", m["status"])
		}
	})
}

// TestLoopStartStatus tests POST /loops (start a loop) and GET /loops/:id/status.
func TestLoopStartStatus(t *testing.T) {
	baseURL, adminToken, cleanup := startServer(t)
	defer cleanup()

	// Create twin and objective
	twinResp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/twins", map[string]any{
		"name": "loop-twin", "kind": "executor", "domain": "software",
	})
	assertStatus(t, twinResp, http.StatusOK)
	twinM := decodeJSON(t, twinResp)
	twinID := twinM["id"].(string)

	objResp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/objectives", map[string]any{
		"title": "Loop Objective", "domain": "software", "template_id": "software.objective.code_review",
	})
	assertStatus(t, objResp, http.StatusOK)
	objM := decodeJSON(t, objResp)
	objID := objM["id"].(string)

	t.Run("start_loop", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/loops", map[string]any{
			"objective_id": objID,
			"twin_id":      twinID,
			"max_iter":     1,
		})
		assertStatus(t, resp, http.StatusOK)
		m := decodeJSON(t, resp)
		assertField(t, m, "loop_id")

		loopID := m["loop_id"].(string)

		// Poll status within 2s
		deadline := time.Now().Add(2 * time.Second)
		var statusM map[string]any
		for time.Now().Before(deadline) {
			statusResp := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/loops/"+loopID+"/status", nil)
			if statusResp.StatusCode == http.StatusOK {
				statusM = decodeJSON(t, statusResp)
				break
			}
			statusResp.Body.Close()
			time.Sleep(50 * time.Millisecond)
		}
		if statusM == nil {
			t.Fatal("loop status never returned 200")
		}
		assertField(t, statusM, "loop_id")

		// Phase 37 step 3: the loop is stopped, or had already ended, and the
		// answer says which. A second stop changes nothing and says so.
		stopResp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/loops/"+loopID+"/stop", map[string]any{
			"reason": "integration test",
		})
		assertStatus(t, stopResp, http.StatusOK)
		stopM := decodeJSON(t, stopResp)
		if stopM["loop_id"] != loopID {
			t.Errorf("stop answered for loop %v, want %s", stopM["loop_id"], loopID)
		}
		if f := stopM["found"]; f != "running" && f != "ended" {
			t.Errorf("stop found = %v, want running or ended", f)
		}

		againResp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/loops/"+loopID+"/stop", map[string]any{
			"reason": "integration test, again",
		})
		assertStatus(t, againResp, http.StatusOK)
		if againM := decodeJSON(t, againResp); againM["found"] != "ended" {
			t.Errorf("second stop found = %v, want ended", againM["found"])
		}
	})

	t.Run("stop_unknown_loop", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/loops/loop-nobody-knows/stop", map[string]any{
			"reason": "integration test",
		})
		assertStatus(t, resp, http.StatusNotFound)
		resp.Body.Close()
	})
}

// TestMemoryStoreRecall tests POST /memory/store and POST /memory/recall.
func TestMemoryStoreRecall(t *testing.T) {
	baseURL, adminToken, cleanup := startServer(t)
	defer cleanup()

	t.Run("store", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/memory/store", map[string]any{
			"id":         "test-entry-1",
			"agent_id":   "test-agent",
			"tier":       "episodic",
			"content":    "integration test memory entry",
			"confidence": 0.9,
		})
		assertStatus(t, resp, http.StatusOK)
		m := decodeJSON(t, resp)
		if m["status"] != "stored" {
			t.Fatalf("expected status=stored, got %v", m["status"])
		}
	})

	t.Run("recall", func(t *testing.T) {
		// Store first
		storeResp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/memory/store", map[string]any{
			"id":         "recall-entry-1",
			"agent_id":   "recall-agent",
			"tier":       "episodic",
			"content":    "unique content for recall test",
			"confidence": 0.95,
		})
		assertStatus(t, storeResp, http.StatusOK)
		storeResp.Body.Close()

		// Recall
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/memory/recall", map[string]any{
			"agent_id": "recall-agent",
			"tiers":    []string{"episodic"},
			"top_k":    5,
		})
		assertStatus(t, resp, http.StatusOK)
		entries := decodeJSONSlice(t, resp)
		if len(entries) == 0 {
			t.Fatal("expected at least one memory entry, got none")
		}
	})
}

// TestArtifactWriteGet tests POST /artifacts and GET /artifacts/:sha.
func TestArtifactWriteGet(t *testing.T) {
	baseURL, adminToken, cleanup := startServer(t)
	defer cleanup()

	t.Run("write", func(t *testing.T) {
		resp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/artifacts", map[string]any{
			"objective_id": "obj-test-123",
			"agent_id":     "agent-test",
			"capability":   "software.act.write_code",
			"content":      "package main\n\nfunc main() {}\n",
		})
		assertStatus(t, resp, http.StatusOK)
		m := decodeJSON(t, resp)
		assertField(t, m, "sha")
	})

	t.Run("write_then_get", func(t *testing.T) {
		content := "# Integration test artifact content"
		writeResp := doJSON(t, adminToken, http.MethodPost, baseURL+"/api/v1/artifacts", map[string]any{
			"objective_id": "obj-get-test",
			"agent_id":     "agent-get",
			"capability":   "software.act.write_design_doc",
			"content":      content,
		})
		assertStatus(t, writeResp, http.StatusOK)
		m := decodeJSON(t, writeResp)
		sha := m["sha"].(string)

		getResp := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/artifacts/"+sha, nil)
		assertStatus(t, getResp, http.StatusOK)
		body, err := io.ReadAll(getResp.Body)
		getResp.Body.Close()
		if err != nil {
			t.Fatalf("read artifact body: %v", err)
		}
		if string(body) != content {
			t.Fatalf("expected content %q, got %q", content, string(body))
		}
	})
}

// TestCheckpointList tests GET /checkpoints.
func TestCheckpointList(t *testing.T) {
	baseURL, adminToken, cleanup := startServer(t)
	defer cleanup()

	// GET /checkpoints should return empty list initially (no error)
	resp := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/checkpoints", nil)
	assertStatus(t, resp, http.StatusOK)
	items := decodeJSONSlice(t, resp)
	// May be empty — that's fine
	_ = items
}

func TestAuditEndpoint(t *testing.T) {
	baseURL, adminToken, cleanup := startServer(t)
	defer cleanup()

	// Empty audit log returns 200 + empty array — the endpoint must exist
	// and accept the filter query params introduced in Phase 13.
	resp := doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/audit?kind=escalation&limit=10", nil)
	assertStatus(t, resp, http.StatusOK)
	_ = decodeJSONSlice(t, resp)

	// bounds_violation tri-state must parse without error
	resp = doJSON(t, adminToken, http.MethodGet, baseURL+"/api/v1/audit?bounds_violation=true", nil)
	assertStatus(t, resp, http.StatusOK)
}
