package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
)

// Phase 39 step 5: the server builds the software pack from cfg.Tools, so a
// tenant's call reaches the backend with that tenant's secret, never the
// instance's own, and a tenant with none cannot see.
func TestTheServersSoftwarePackResolvesEachTenantsSecretFromTheConfiguration(t *testing.T) {
	var mu sync.Mutex
	var auths []string
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auths = append(auths, r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[]}}`))
	}))
	t.Cleanup(stub.Close)

	cfg := &config.Config{Tools: config.ToolsConfig{Observability: config.SlotConfig{
		Default: "prom",
		Instances: map[string]config.InstanceConfig{"prom": {Type: "prometheus", Options: map[string]any{
			"url": stub.URL, "bearer_token": "instance-own",
			"tenants": map[string]any{"acme": map[string]any{"bearer_token": "acme-own"}},
		}}},
	}}}
	srv := newSoftwarePack(cfg, nil).MCPServer(func(context.Context, domain.CallContract) map[string]string {
		return map[string]string{"observability": "prom"}
	})
	fetch := func(tenant string) (string, error) {
		res, err := srv.CallTool(context.Background(), domain.CallContract{TenantID: tenant, TwinID: "twin-1"},
			capability.CapabilityID(software.CapFetchMetrics), map[string]any{"query": "up"})
		if err == nil && !res.Success {
			return res.Error, nil
		}
		return "", err
	}

	if failed, err := fetch("acme"); err != nil || failed != "" {
		t.Fatalf("fetch_metrics for acme failed: %v %s", err, failed)
	}
	mu.Lock()
	got := append([]string(nil), auths...)
	mu.Unlock()
	if len(got) == 0 {
		t.Fatal("fetch_metrics for acme reached no backend")
	}
	for _, a := range got {
		if a != "Bearer acme-own" {
			t.Errorf("acme reached the backend with Authorization %q, want its own token", a)
		}
	}

	if failed, err := fetch("initech"); err == nil && failed == "" {
		t.Error("fetch_metrics for initech, which has no secret, succeeded; it must get the cannot-see error")
	}
}
