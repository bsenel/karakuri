package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/domains/tally"
	"github.com/bsenel/karakuri/internal/app"
	"github.com/bsenel/karakuri/internal/conformance"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/gateway"
)

// Phase 39 step 8, slice 2: the tally pack, driven end to end over HTTP.

// The titles the scripted model tells the two objectives apart by.
const (
	raiseTitle = "TALLY-RAISE"
	lowerTitle = "TALLY-LOWER"
)

// scriptModel points the Claude provider at a local stand-in for the Messages
// API that plans by the objective's title: raise sets the tally to 1, lower
// sets it to 0, and each then runs the verifier.
func scriptModel(t *testing.T) {
	t.Helper()
	plan := func(value string) string {
		return `{"actions":[` +
			`{"capability":"tally.set","env_id":"tally.env.counter","params":{"value":` + value + `},"reason":"set"},` +
			`{"capability":"tally.verify.at_least","env_id":"tally.env.counter","params":{"target":` + value + `},"reason":"check"}` +
			`],"confidence":0.9,"reasoning":"scripted"}`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		text := "nothing to add"
		switch {
		case strings.Contains(string(body), lowerTitle):
			text = plan("0")
		case strings.Contains(string(body), raiseTitle):
			text = plan("1")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_test", "type": "message", "role": "assistant", "model": "claude-sonnet-4-6",
			"content":     []map[string]any{{"type": "text", "text": text}},
			"stop_reason": "end_turn",
			"usage":       map[string]any{"input_tokens": 1, "output_tokens": 1},
		})
	}))
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_API_KEY", "not-a-real-key")
	t.Setenv("ANTHROPIC_BASE_URL", srv.URL)
}

// startBootstrapped boots the server as cmd/server does, from a configuration
// file whose only enabled domains: entry is tally. The supervisor's own wheel
// is off, so the test turns it with Tick.
func startBootstrapped(t *testing.T) (base, token string, tick func()) {
	t.Helper()
	for _, name := range []string{"KARAKURI_DATABASE_DRIVER", "KARAKURI_DATABASE_DSN", "KARAKURI_MEMORY_VECTOR_BACKEND", "KARAKURI_AUTH_ISSUER"} {
		t.Setenv(name, "")
	}
	// Set, so loading the configuration does not ask gh for a real token.
	t.Setenv("GITHUB_TOKEN", "not-a-real-token")

	dir := t.TempDir()
	cfg := config.Default()
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = filepath.Join(dir, "tally.db")
	cfg.Auth.JWT.Keys = []config.JWTKeyConfig{{
		ID: "test", Algorithm: "HS256", Active: true,
		Secret: strings.Repeat("integration-test-signing-key", 2),
	}}
	t.Setenv(cfg.Auth.Bootstrap.EnvVar, testAdminPassword)
	cfg.Git.RepoPath = dir
	cfg.Providers.ClaudeModel = "claude-sonnet-4-6" // the key is set, so the provider needs a model
	cfg.Observability.Exporters = nil
	cfg.Tools = config.ToolsConfig{}
	cfg.Quota.RequestsPerMinute = 100000
	off := false
	cfg.Reconcile.Enabled = &off
	cfg.Reconcile.LeaseTTL = "2s"
	cfg.Domains = []config.DomainConfig{{ID: "tally", Enabled: true}}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}
	path := filepath.Join(dir, "karakuri.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	boot, err := app.BootstrapServer(path)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	srv := httptest.NewServer(validateResponses(t, boot.App.Handler()))
	t.Cleanup(func() { srv.Close(); boot.Close() })

	// The same login newTestApp performs, over HTTP.
	token = login(t, srv.URL, cfg.Auth.Bootstrap.AdminID, testAdminPassword)
	return srv.URL, token, func() { boot.App.Reconcile.Tick(context.Background()) }
}

// getInto decodes a 200 answer of GET url into out.
func getInto(t *testing.T, token, url string, out any) {
	t.Helper()
	resp := doJSON(t, token, http.MethodGet, url, nil)
	assertStatus(t, resp, http.StatusOK)
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
}

func send(t *testing.T, token, method, url string, body any, want int) map[string]any {
	t.Helper()
	resp := doJSON(t, token, method, url, body)
	assertStatus(t, resp, want)
	return decodeJSON(t, resp)
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// approveNext approves the objective's next pending checkpoint. The tally pack
// declares no agent, so the default one asks before every plan.
func approveNext(t *testing.T, base, token, objectiveID string) {
	t.Helper()
	var id string
	eventually(t, "a checkpoint of "+objectiveID, func() bool {
		var pending []struct {
			ID          string `json:"id"`
			ObjectiveID string `json:"objective_id"`
		}
		getInto(t, token, base+"/api/v1/checkpoints", &pending)
		for _, c := range pending {
			if c.ObjectiveID == objectiveID {
				id = c.ID
			}
		}
		return id != ""
	})
	send(t, token, http.MethodPost, base+"/api/v1/checkpoints/"+id+"/resolve",
		map[string]any{"decision": "approve"}, http.StatusOK)
}

type reconcileView struct {
	State struct {
		CriteriaMet     float64    `json:"criteria_met"`
		LastConvergedAt *time.Time `json:"last_converged_at"`
	} `json:"state"`
	History []struct {
		Trigger string `json:"trigger"`
		LoopID  string `json:"loop_id"`
		Drift   struct {
			Changed      bool     `json:"changed"`
			Environments []string `json:"environments"`
		} `json:"drift"`
	} `json:"history"`
}

func objectiveStatus(t *testing.T, base, token, id string) string {
	t.Helper()
	var o struct {
		Status string `json:"status"`
	}
	getInto(t, token, base+"/api/v1/objectives/"+id, &o)
	return o.Status
}

func newTallyTwin(t *testing.T, base, token string) string {
	t.Helper()
	m := send(t, token, http.MethodPost, base+"/api/v1/twins",
		map[string]any{"name": "tally-twin", "kind": "person", "domain": "tally"}, http.StatusOK)
	id, _ := m["id"].(string)
	return id
}

// convergeFromTemplate holds a standing objective made from the pack's
// template until its verifier has met it.
func convergeFromTemplate(t *testing.T, base, token, twinID string, tick func()) string {
	t.Helper()
	m := send(t, token, http.MethodPost, base+"/api/v1/objectives", map[string]any{
		"title": raiseTitle, "domain": "tally", "twin_id": twinID,
		"template_id": "tally.reach", "max_iterations": 1,
	}, http.StatusOK)
	id, _ := m["id"].(string)
	send(t, token, http.MethodPut, base+"/api/v1/objectives/"+id+"/standing", map[string]any{
		"cadence":  map[string]any{"sense": "1s", "min_interval": "1s"},
		"autonomy": map[string]any{"level": "act", "ceiling": "act"},
	}, http.StatusOK)
	send(t, token, http.MethodPost, base+"/api/v1/objectives/"+id+"/reconcile", nil, http.StatusAccepted)
	approveNext(t, base, token, id)

	eventually(t, "the template objective to converge", func() bool {
		tick()
		return objectiveStatus(t, base, token, id) == "converged"
	})
	var view reconcileView
	getInto(t, token, base+"/api/v1/objectives/"+id+"/reconcile", &view)
	if view.State.CriteriaMet != 1 || view.State.LastConvergedAt == nil {
		t.Fatalf("converged state = %+v, want criteria_met 1 and a convergence time", view.State)
	}
	return id
}

// lowerTally runs a one-shot objective whose plan calls the pack's set tool
// with zero, so the value changes through the gateway.
func lowerTally(t *testing.T, base, token, twinID string) string {
	t.Helper()
	m := send(t, token, http.MethodPost, base+"/api/v1/objectives", map[string]any{
		"title": lowerTitle, "domain": "tally", "twin_id": twinID, "max_iterations": 1,
		"success_criteria": []map[string]any{{
			"id": "lowered", "description": "The tally was set to 0",
			"verifier": "tally.verify.at_least", "weight": 1, "kind": "verified",
		}},
	}, http.StatusOK)
	id, _ := m["id"].(string)
	send(t, token, http.MethodPost, base+"/api/v1/loops",
		map[string]any{"objective_id": id, "twin_id": twinID, "max_iter": 1}, http.StatusOK)
	approveNext(t, base, token, id)
	eventually(t, "the lowering objective to complete", func() bool {
		return objectiveStatus(t, base, token, id) == "completed"
	})
	return id
}

// expectReopened turns the wheel until a drift pass has started a new loop on
// the converged objective: reconcile reads the environment's snapshot, finds it
// differs from the one it converged on, makes the objective active again and
// asks again.
func expectReopened(t *testing.T, base, token, id string, tick func()) {
	t.Helper()
	eventually(t, "a drift pass to re-open the objective", func() bool {
		tick()
		var view reconcileView
		getInto(t, token, base+"/api/v1/objectives/"+id+"/reconcile", &view)
		for _, o := range view.History {
			if o.Trigger == "drift" && o.LoopID != "" && o.Drift.Changed {
				if len(o.Drift.Environments) != 1 || o.Drift.Environments[0] != "tally.env.counter" {
					t.Fatalf("drifted environments = %v, want the tally counter", o.Drift.Environments)
				}
				return true
			}
		}
		return false
	})
	if got := objectiveStatus(t, base, token, id); got != "active" {
		t.Errorf("status after the drift pass = %q, want active", got)
	}
}

// (a), (b) and (c), on the server wired as cmd/server wires it.
func TestTallyPackEndToEndFromItsDomainsEntry(t *testing.T) {
	scriptModel(t)
	base, token, tick := startBootstrapped(t)

	var domains []struct {
		ID string `json:"id"`
	}
	getInto(t, token, base+"/api/v1/domains", &domains)
	listed := false
	for _, d := range domains {
		listed = listed || d.ID == "tally"
	}
	if !listed {
		t.Fatalf("domains = %+v, want tally listed", domains)
	}

	// The server suite's results are there only for a pack the gateway serves.
	var results []conformance.Result
	getInto(t, token, base+"/api/v1/domains/tally/conformance", &results)
	byCheck := map[string]conformance.Result{}
	for _, r := range results {
		byCheck[r.Check] = r
		if !r.Passed {
			t.Errorf("check %s failed: %s", r.Check, r.Message)
		}
	}
	// What the endpoint's liveProbe lacks for each check to be tested.
	seam := map[string]string{
		conformance.CheckSnapshotStable: "liveProbe takes ServerProbe.SnapshotTool from " +
			"domain.ManifestOf(pack).SnapshotTool, which names none for any pack",
		conformance.CheckSnapshotBlind: "liveProbe takes ServerProbe.SnapshotTool from " +
			"domain.ManifestOf(pack).SnapshotTool, which names none for any pack, " +
			"and sets no ServerProbe.Blind contract",
	}
	for _, check := range []string{conformance.CheckSnapshotStable, conformance.CheckSnapshotBlind} {
		r, ok := byCheck[check]
		switch {
		case !ok:
			t.Errorf("no result for check %s", check)
		case r.Declared || !r.Passed:
			t.Errorf("%s: declared = %v, passed = %v, want tested and passed (%s). Missing seam: %s",
				check, r.Declared, r.Passed, r.Message, seam[check])
		}
	}

	twinID := newTallyTwin(t, base, token)
	id := convergeFromTemplate(t, base, token, twinID, tick)
	lowerTally(t, base, token, twinID)
	expectReopened(t, base, token, id, tick)
}

// signalRecorder is the tally pack's own server, noting each lifecycle signal
// and the value on either side of it.
type signalRecorder struct {
	inner domain.PackServer

	mu      sync.Mutex
	signals []recordedSignal
}

type recordedSignal struct {
	tool          capability.CapabilityID
	objectiveID   string
	before, after any
	err           error
}

func (r *signalRecorder) ListTools(ctx context.Context) ([]capability.CapabilityID, error) {
	return r.inner.ListTools(ctx)
}

func (r *signalRecorder) value(ctx context.Context, call domain.CallContract) any {
	res, err := r.inner.CallTool(ctx, call, "tally.read", nil)
	if err != nil {
		return err.Error()
	}
	return res.StateDelta["value"]
}

func (r *signalRecorder) CallTool(ctx context.Context, call domain.CallContract, tool capability.CapabilityID, params map[string]any) (environment.ActionResult, error) {
	if tool != domain.ToolPassEnded && tool != domain.ToolObjectiveEnded {
		return r.inner.CallTool(ctx, call, tool, params)
	}
	before := r.value(ctx, call)
	res, err := r.inner.CallTool(ctx, call, tool, params)
	after := r.value(ctx, call)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signals = append(r.signals, recordedSignal{
		tool: tool, objectiveID: call.ObjectiveID, before: before, after: after, err: err,
	})
	return res, err
}

func (r *signalRecorder) all() []recordedSignal {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recordedSignal(nil), r.signals...)
}

func (r *signalRecorder) count(tool capability.CapabilityID, objectiveID string) int {
	n := 0
	for _, s := range r.all() {
		if s.tool == tool && s.objectiveID == objectiveID {
			n++
		}
	}
	return n
}

// (d). BootstrapServer hands out no hold on the pack server it serves, so this
// wires the same pack into the suite's app with its server wrapped.
func TestTallyPackIsSignalledAndKeepsItsValue(t *testing.T) {
	scriptModel(t)
	pack := tally.New()
	recorder := &signalRecorder{inner: pack.MCPServer()}
	testPacks = []domain.Pack{pack}
	onTestGateway = func(gw *gateway.Gateway) {
		if err := gw.ServePack(context.Background(), pack.ID(), recorder); err != nil {
			t.Fatalf("serve the tally pack: %v", err)
		}
	}
	t.Cleanup(func() { testPacks, onTestGateway = nil, nil })
	apiApp, token, removeDB := newTestApp(t, func(c *config.Config) { c.Reconcile.LeaseTTL = "2s" })
	srv := httptest.NewServer(validateResponses(t, apiApp.Handler()))
	t.Cleanup(func() { srv.Close(); removeDB() })
	tick := func() { apiApp.Reconcile.Tick(context.Background()) }

	twinID := newTallyTwin(t, srv.URL, token)
	standing := convergeFromTemplate(t, srv.URL, token, twinID, tick)
	eventually(t, "the pass's end to reach the pack", func() bool {
		return recorder.count(domain.ToolPassEnded, standing) > 0
	})
	// A standing objective does not end with a run.
	if n := recorder.count(domain.ToolObjectiveEnded, standing); n != 0 {
		t.Errorf("the standing objective was signalled as ended %d times", n)
	}

	oneShot := lowerTally(t, srv.URL, token, twinID)
	eventually(t, "the one-shot objective's end to reach the pack", func() bool {
		return recorder.count(domain.ToolPassEnded, oneShot) > 0 &&
			recorder.count(domain.ToolObjectiveEnded, oneShot) > 0
	})

	// The raising objective left the value at 1, the lowering one at 0.
	for _, s := range recorder.all() {
		want := 1
		if s.objectiveID == oneShot {
			want = 0
		}
		if s.err != nil || s.before != want || s.after != want {
			t.Errorf("signal %s of %s: before %v, after %v, err %v, want the value %d untouched",
				s.tool, s.objectiveID, s.before, s.after, s.err, want)
		}
	}

	expectReopened(t, srv.URL, token, standing, tick)
}
