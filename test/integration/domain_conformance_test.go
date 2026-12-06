package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	domainsw "github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/conformance"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/feature/gateway"
)

// Phase 39 step 7, slice 3: the app api.NewApp builds hands the conformance
// endpoint the gateway's pack servers, so the server suite has a production
// caller.
func TestDomainConformanceRunsTheServerSuiteForTheServedSoftwarePack(t *testing.T) {
	onTestGateway = func(gw *gateway.Gateway) {
		server := domainsw.New().MCPServer(func(context.Context, domain.CallContract) map[string]string { return nil })
		if err := gw.ServePack(context.Background(), "software", server); err != nil {
			t.Fatalf("serve the software pack: %v", err)
		}
	}
	t.Cleanup(func() { onTestGateway = nil })
	baseURL, token, cleanup := startServer(t)
	defer cleanup()

	resp := doJSON(t, token, http.MethodGet, baseURL+"/api/v1/domains/software/conformance", nil)
	assertStatus(t, resp, http.StatusOK)
	defer resp.Body.Close()
	var results []conformance.Result
	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		t.Fatalf("decode: %v", err)
	}
	declared := map[string]bool{}
	for _, r := range results {
		declared[r.Check] = r.Declared
	}
	for check, want := range map[string]bool{
		conformance.CheckLifecycleRepeat: false,
		conformance.CheckSecretInResult:  true,
		conformance.CheckTenantSecrets:   true,
		conformance.CheckIsolation:       true,
	} {
		got, ok := declared[check]
		if !ok {
			t.Errorf("no result for check %q", check)
		} else if got != want {
			t.Errorf("%s declared = %v, want %v", check, got, want)
		}
	}
}
