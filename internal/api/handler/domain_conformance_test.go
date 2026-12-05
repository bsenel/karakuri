package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/conformance"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
	"github.com/go-chi/chi/v5"
)

// Phase 39 step 7, slice 3: GET /domains/{id}/conformance runs the server
// suite for a pack the gateway serves, with a probe that is safe against a live
// deployment.

type recordedCall struct {
	call   domain.CallContract
	tool   capability.CapabilityID
	params map[string]any
}

// recordingServer answers every call with success and keeps what it was sent.
type recordingServer struct {
	mu    sync.Mutex
	calls []recordedCall
}

func (s *recordingServer) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{"software.act.write_code", "software.verify.run_tests", software.CapFetchMetrics}, nil
}

func (s *recordingServer) CallTool(_ context.Context, call domain.CallContract, tool capability.CapabilityID, params map[string]any) (environment.ActionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, recordedCall{call, tool, params})
	return environment.ActionResult{Success: true, StateDelta: map[string]any{"status": "ok"}}, nil
}

// getConformance asks the endpoint about the software pack over a gateway that
// serves server, or no pack's server when server is nil.
func getConformance(t *testing.T, server domain.PackServer) (domain.Pack, []conformance.Result) {
	t.Helper()
	pack := software.New()
	domains := domain.NewRegistry()
	if err := domains.Register(context.Background(), pack, domain.Config{}); err != nil {
		t.Fatalf("register: %v", err)
	}
	gw := gateway.New(nil, karakuriquota.Deps{}, &karakuriquota.Recorder{})
	if server != nil {
		if err := gw.ServePack(context.Background(), pack.ID(), server); err != nil {
			t.Fatalf("serve: %v", err)
		}
	}
	r := chi.NewRouter()
	r.Get("/domains/{id}/conformance", (&DomainHandler{Domains: domains, Servers: gw}).Conformance)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/domains/software/conformance", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var results []conformance.Result
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return pack, results
}

// packResults is the pack-level suite's answer, as the endpoint gave it before.
func packResults(t *testing.T, pack domain.Pack) []conformance.Result {
	t.Helper()
	raw, err := json.Marshal(conformance.New().Run(context.Background(), pack))
	if err != nil {
		t.Fatal(err)
	}
	var out []conformance.Result
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestConformanceOfAPackWithNoServerIsUnchanged(t *testing.T) {
	pack, got := getConformance(t, nil)
	if want := packResults(t, pack); !reflect.DeepEqual(got, want) {
		t.Errorf("results = %+v, want the pack suite's %+v", got, want)
	}
}

func TestConformanceOfAServedPackAlsoRunsTheServerSuiteSafely(t *testing.T) {
	server := &recordingServer{}
	pack, got := getConformance(t, server)

	// The pack suite's results stay first and unchanged.
	want := packResults(t, pack)
	if len(got) < len(want) || !reflect.DeepEqual(got[:len(want)], want) {
		t.Fatalf("results = %+v, want them to start with the pack suite's %+v", got, want)
	}
	served := map[string][]conformance.Result{}
	for _, r := range got[len(want):] {
		served[r.Check] = append(served[r.Check], r)
	}
	// What the endpoint cannot arrange without planting a secret, writing into a
	// workspace or running a slow command is declared, never left out. The
	// software manifest names no snapshot tool.
	for check, declared := range map[string]bool{
		conformance.CheckLifecycleRepeat: false,
		conformance.CheckSnapshotStable:  true,
		conformance.CheckSnapshotBlind:   true,
		conformance.CheckCallTimeout:     true,
		conformance.CheckTenantSecrets:   true,
		conformance.CheckSecretInResult:  true,
		conformance.CheckIsolation:       true,
	} {
		rs := served[check]
		if len(rs) != 1 {
			t.Errorf("%s: %d results, want 1", check, len(rs))
			continue
		}
		if !rs[0].Passed || rs[0].Declared != declared {
			t.Errorf("%s = %+v, want passed with declared %v", check, rs[0], declared)
		}
	}

	server.mu.Lock()
	defer server.mu.Unlock()
	if len(server.calls) == 0 {
		t.Error("the pack's server was never called")
	}
	for _, c := range server.calls {
		if c.tool != domain.ToolPassEnded && c.tool != domain.ToolObjectiveEnded {
			t.Errorf("the endpoint called %s; only lifecycle signals and the manifest's snapshot tool are safe", c.tool)
		}
		// A signal naming nothing could match real work; these are synthetic.
		if c.call.ObjectiveID == "" || c.call.LoopID == "" {
			t.Errorf("%s was sent with no synthetic objective and loop: %+v", c.tool, c.call)
		}
		if c.call.Credential != "" || len(c.params) != 0 {
			t.Errorf("%s was sent a credential or params", c.tool)
		}
	}
}
