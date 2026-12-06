package software

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// Phase 39 step 5, slice S1: the software pack resolves the secret of a call
// from the tenant the call names, through its own resolver built from the
// tools configuration. The rules this step decided:
//
//	(a) an instance with no `tenants` serves every call with its own secret;
//	(b) a tenant in the map gets the instance's options with its own over
//	    them, and never inherits a credential option of the instance;
//	(c) a tenant not in the map, or whose entry holds no secret, is a blind
//	    error naming the slot, the instance and the tenant and no secret,
//	    never the instance's secret and never a no-op adapter;
//	(d) an empty tenant uses the instance's own secret if it has one,
//	    otherwise it is the same error.

const (
	instanceToken = "instance-own-token-5f1c"
	acmeToken     = "acme-token-9a2e"
	globexToken   = "globex-token-7d4b"
)

// authStub is one Prometheus backend that records, for every request it
// receives, the query asked and the Authorization header sent with it.
type authStub struct {
	*httptest.Server
	mu   sync.Mutex
	seen []authSeen
}

type authSeen struct{ query, auth string }

func newAuthStub(t *testing.T) *authStub {
	t.Helper()
	s := &authStub{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.seen = append(s.seen, authSeen{query: r.URL.Query().Get("query"), auth: r.Header.Get("Authorization")})
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(promEmptyMatrix))
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *authStub) requests() []authSeen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]authSeen(nil), s.seen...)
}

// promInstance is an observability instance of type prometheus at url with
// the given options; tenants, when not nil, is its per-tenant map.
func promInstance(url string, own string, tenants map[string]any) config.InstanceConfig {
	opts := map[string]any{"url": url}
	if own != "" {
		opts["bearer_token"] = own
	}
	if tenants != nil {
		opts["tenants"] = tenants
	}
	return config.InstanceConfig{Type: "prometheus", Options: opts}
}

// tenantPack is a software pack resolving its adapters from cfg.
func tenantPack(cfg config.ToolsConfig) *Pack {
	return New().WithToolsConfig(cfg)
}

func observabilityTools(inst config.InstanceConfig) config.ToolsConfig {
	return config.ToolsConfig{Observability: config.SlotConfig{
		Default: "prom", Instances: map[string]config.InstanceConfig{"prom": inst},
	}}
}

// boundToTenantSlots binds every call to the instances these tests configure.
func boundToTenantSlots(context.Context, domain.CallContract) map[string]string {
	return map[string]string{"observability": "prom", "versioncontrol": "forge", "messaging": "chat"}
}

// fetchMetricsFor calls software.observe.fetch_metrics through the pack's
// server for tenant, with a query that names the tenant so the stub can tell
// the calls apart.
func fetchMetricsFor(t *testing.T, srv *MCPServer, tenant string) (environment.ActionResult, error) {
	t.Helper()
	return srv.CallTool(context.Background(),
		domain.CallContract{TenantID: tenant, TwinID: "twin-1", ObjectiveID: "obj-1", LoopID: "loop-1", Pass: 1, ActionID: "a-" + tenant},
		capability.CapabilityID(CapFetchMetrics), map[string]any{"query": "up{tenant=\"" + tenant + "\"}"})
}

// failureText is what a failed call says, through either the error or the
// result; "" when the call succeeded.
func failureText(res environment.ActionResult, err error) string {
	if err != nil {
		return err.Error()
	}
	if !res.Success {
		return res.Error
	}
	return ""
}

func wantBearer(token string) string { return "Bearer " + token }

func TestTwoTenantsCalledInTurnEachReachTheBackendWithTheirOwnToken(t *testing.T) {
	stub := newAuthStub(t)
	pack := tenantPack(observabilityTools(promInstance(stub.URL, instanceToken, map[string]any{
		"acme":   map[string]any{"bearer_token": acmeToken},
		"globex": map[string]any{"bearer_token": globexToken},
	})))
	srv := pack.MCPServer(boundToTenantSlots)

	for _, tc := range []struct{ tenant, token string }{
		{"acme", acmeToken}, {"globex", globexToken}, {"acme", acmeToken},
	} {
		before := len(stub.requests())
		res, err := fetchMetricsFor(t, srv, tc.tenant)
		if msg := failureText(res, err); msg != "" {
			t.Fatalf("fetch_metrics for %s failed: %s", tc.tenant, msg)
		}
		got := stub.requests()[before:]
		if len(got) == 0 {
			t.Fatalf("fetch_metrics for %s reached no backend", tc.tenant)
		}
		for _, r := range got {
			if r.auth != wantBearer(tc.token) {
				t.Errorf("tenant %s reached the backend with Authorization %q, want its own token", tc.tenant, r.auth)
			}
		}
	}
}

func TestTwoTenantsCalledConcurrentlyEachReachTheBackendWithTheirOwnToken(t *testing.T) {
	stub := newAuthStub(t)
	pack := tenantPack(observabilityTools(promInstance(stub.URL, instanceToken, map[string]any{
		"acme":   map[string]any{"bearer_token": acmeToken},
		"globex": map[string]any{"bearer_token": globexToken},
	})))
	srv := pack.MCPServer(boundToTenantSlots)
	tokens := map[string]string{"acme": acmeToken, "globex": globexToken}

	const perTenant = 16
	var wg sync.WaitGroup
	errs := make(chan string, 2*perTenant)
	for i := 0; i < perTenant; i++ {
		for tenant := range tokens {
			wg.Add(1)
			go func(tenant string) {
				defer wg.Done()
				res, err := fetchMetricsFor(t, srv, tenant)
				if msg := failureText(res, err); msg != "" {
					errs <- fmt.Sprintf("%s: %s", tenant, msg)
				}
			}(tenant)
		}
	}
	wg.Wait()
	close(errs)
	var failed []string
	for msg := range errs {
		failed = append(failed, msg)
	}
	if len(failed) > 0 {
		t.Errorf("%d concurrent fetch_metrics calls failed, the first for %s", len(failed), failed[0])
	}

	got := stub.requests()
	if len(got) < 2*perTenant {
		t.Fatalf("the backend saw %d requests, want at least %d", len(got), 2*perTenant)
	}
	for _, r := range got {
		var tenant string
		for name := range tokens {
			if strings.Contains(r.query, `"`+name+`"`) {
				tenant = name
			}
		}
		if tenant == "" {
			t.Errorf("request with query %q names no tenant of this test", r.query)
			continue
		}
		if r.auth != wantBearer(tokens[tenant]) {
			t.Errorf("a call for %s reached the backend with Authorization %q, want its own token only", tenant, r.auth)
		}
	}
}

// Rule (a): an instance with no tenants is the behaviour of today.
func TestAnInstanceWithoutTenantsSendsItsOwnTokenWithAndWithoutATenant(t *testing.T) {
	stub := newAuthStub(t)
	pack := tenantPack(observabilityTools(promInstance(stub.URL, instanceToken, nil)))
	srv := pack.MCPServer(boundToTenantSlots)

	for _, tenant := range []string{"acme", ""} {
		before := len(stub.requests())
		res, err := fetchMetricsFor(t, srv, tenant)
		if msg := failureText(res, err); msg != "" {
			t.Fatalf("fetch_metrics for tenant %q failed: %s", tenant, msg)
		}
		got := stub.requests()[before:]
		if len(got) == 0 {
			t.Fatalf("fetch_metrics for tenant %q reached no backend", tenant)
		}
		for _, r := range got {
			if r.auth != wantBearer(instanceToken) {
				t.Errorf("tenant %q reached the backend with Authorization %q, want the instance's own token", tenant, r.auth)
			}
		}
	}
}

// Rule (d): an empty tenant on an instance with tenants uses the instance's
// own secret when it has one.
func TestAnEmptyTenantUsesTheInstancesOwnTokenWhenItHasOne(t *testing.T) {
	stub := newAuthStub(t)
	pack := tenantPack(observabilityTools(promInstance(stub.URL, instanceToken, map[string]any{
		"acme": map[string]any{"bearer_token": acmeToken},
	})))

	res, err := fetchMetricsFor(t, pack.MCPServer(boundToTenantSlots), "")
	if msg := failureText(res, err); msg != "" {
		t.Fatalf("fetch_metrics with no tenant failed: %s", msg)
	}
	got := stub.requests()
	if len(got) == 0 {
		t.Fatal("fetch_metrics with no tenant reached no backend")
	}
	for _, r := range got {
		if r.auth != wantBearer(instanceToken) {
			t.Errorf("a call with no tenant reached the backend with Authorization %q, want the instance's own token", r.auth)
		}
	}
}

// wantBlindTenantError checks a failed call is the blind error of rule (c):
// it names the slot, the instance and the tenant, and holds no secret.
func wantBlindTenantError(t *testing.T, msg, slot, instance, tenant string) {
	t.Helper()
	if msg == "" {
		t.Fatalf("the call for tenant %q succeeded; a tenant with no secret must get the cannot-see error", tenant)
	}
	for _, want := range []string{slot, instance} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not name %q", msg, want)
		}
	}
	if tenant != "" && !strings.Contains(msg, tenant) {
		t.Errorf("error %q does not name the tenant %q", msg, tenant)
	}
	for _, secret := range []string{instanceToken, acmeToken, globexToken} {
		if strings.Contains(msg, secret) {
			t.Errorf("error %q holds a secret", msg)
		}
	}
}

// Rules (b) and (c): a tenant not in the map, or whose entry holds no secret,
// gets the cannot-see error, never the instance's token, and no request
// leaves the pack.
func TestATenantWithNoSecretGetsTheCannotSeeErrorAndReachesNoBackend(t *testing.T) {
	for _, tenant := range []string{"initech", "globex"} {
		t.Run(tenant, func(t *testing.T) {
			stub := newAuthStub(t)
			pack := tenantPack(observabilityTools(promInstance(stub.URL, instanceToken, map[string]any{
				"acme": map[string]any{"bearer_token": acmeToken},
				// globex is in the map with no secret of its own: it must not
				// inherit the instance's bearer_token.
				"globex": map[string]any{"url": stub.URL},
			})))

			res, err := fetchMetricsFor(t, pack.MCPServer(boundToTenantSlots), tenant)
			wantBlindTenantError(t, failureText(res, err), "observability", "prom", tenant)
			if n := len(stub.requests()); n != 0 {
				t.Errorf("the backend received %d requests for a tenant with no secret, want none", n)
			}
			if _, ok := res.StateDelta["series"]; ok {
				t.Errorf("state delta %v carries series though nothing could be read", res.StateDelta)
			}
		})
	}
}

// Rule (d): an empty tenant on an instance with tenants and no secret of its
// own is the same error.
func TestAnEmptyTenantWithoutAnInstanceSecretGetsTheCannotSeeError(t *testing.T) {
	stub := newAuthStub(t)
	pack := tenantPack(observabilityTools(promInstance(stub.URL, "", map[string]any{
		"acme": map[string]any{"bearer_token": acmeToken},
	})))

	res, err := fetchMetricsFor(t, pack.MCPServer(boundToTenantSlots), "")
	wantBlindTenantError(t, failureText(res, err), "observability", "prom", "")
	if n := len(stub.requests()); n != 0 {
		t.Errorf("the backend received %d requests with no secret to send, want none", n)
	}
}

// forgeAndChatTools configures a version control and a messaging instance
// that each hold a secret of their own and one for acme only.
func forgeAndChatTools() config.ToolsConfig {
	return config.ToolsConfig{
		VersionControl: config.SlotConfig{Default: "forge", Instances: map[string]config.InstanceConfig{
			"forge": {Type: "github", Options: map[string]any{
				"token": instanceToken, "repo": "example/repo",
				"tenants": map[string]any{"acme": map[string]any{"token": acmeToken}},
			}},
		}},
		Messaging: config.SlotConfig{Default: "chat", Instances: map[string]config.InstanceConfig{
			"chat": {Type: "slack", Options: map[string]any{
				"bot_token": instanceToken, "default_channel": "#general",
				"tenants": map[string]any{"acme": map[string]any{"bot_token": acmeToken}},
			}},
		}},
	}
}

func TestAVersionControlReadForATenantWithNoSecretGetsTheCannotSeeError(t *testing.T) {
	pack := tenantPack(forgeAndChatTools())

	res, err := pack.MCPServer(boundToTenantSlots).CallTool(context.Background(),
		domain.CallContract{TenantID: "initech", TwinID: "twin-1"},
		capability.CapabilityID("software.observe.fetch_prs"), nil)
	wantBlindTenantError(t, failureText(res, err), "versioncontrol", "forge", "initech")
	if _, listed := res.StateDelta["prs"]; listed {
		t.Errorf("state delta %v carries a pull request list though nothing could be read", res.StateDelta)
	}
}

// factoryOf is the pack environment factory with id.
func factoryOf(t *testing.T, pack *Pack, id environment.EnvironmentID) environment.Factory {
	t.Helper()
	for _, f := range pack.EnvironmentFactories() {
		if f.EnvID == id {
			return f
		}
	}
	t.Fatalf("the pack has no environment %s", id)
	return environment.Factory{}
}

// An acting capability for a tenant with no secret fails; it does not succeed
// through a no-op adapter.
func TestSendMessageForATenantWithNoSecretFailsAndIsNotANoOp(t *testing.T) {
	pack := tenantPack(forgeAndChatTools())
	f := factoryOf(t, pack, "software.env.communication")

	env, err := f.Build(environment.BuildContext{TwinID: "twin-1", TenantID: "initech", AdapterBindings: map[string]string{"messaging": "chat"}})
	if err != nil {
		t.Fatalf("build: %v; a build for a tenant with no secret must not fail, the environment reports blind", err)
	}
	res, err := env.Act(context.Background(), environment.Action{
		CapabilityID: "software.act.send_message",
		Params:       map[string]any{"channel": "#general", "text": "hello"},
	})
	wantBlindTenantError(t, failureText(res, err), "messaging", "chat", "initech")
}

// The git environment of a tenant with no secret is blind: Observe fails and
// Snapshot has an empty SHA (AGENTS.md rule 10). Build does not fail, because
// the loop leaves out an environment whose build fails.
func TestTheGitEnvironmentOfATenantWithNoSecretIsBlind(t *testing.T) {
	pack := tenantPack(forgeAndChatTools())
	f := factoryOf(t, pack, EnvGit)

	env, err := f.Build(environment.BuildContext{TwinID: "twin-1", TenantID: "initech", AdapterBindings: map[string]string{"versioncontrol": "forge"}})
	if err != nil {
		t.Fatalf("build: %v; a build for a tenant with no secret must not fail, the environment reports blind", err)
	}
	if _, err := env.Observe(context.Background(), environment.ObservationQuery{}); err == nil {
		t.Error("Observe succeeded for a tenant with no secret; it must return the cannot-see error")
	} else {
		wantBlindTenantError(t, err.Error(), "versioncontrol", "forge", "initech")
	}
	snap, err := env.Snapshot(context.Background())
	if err == nil && snap.SHA != "" {
		t.Errorf("Snapshot SHA = %q for a tenant with no secret, want empty", snap.SHA)
	}
}
