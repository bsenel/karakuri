package software

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
	"github.com/bsenel/karakuri/internal/platform/tools/observability"
)

// Phase 39 step 5, slice S3: no secret appears in a result, an error or a log
// line. A planted secret, set in the pack's tools configuration, is found in
// no result, no error and no captured log, whichever tenant called and
// whatever the backend sent back.
//
// What each adapter does with what the backend sends, read from the code on
// 2026-11-29, so it is clear why each test is red or green today:
//
//   - prometheus: a non-2xx status is reported with its code only; a 200 whose
//     envelope says "error" puts the envelope's error text in the Go error,
//     which observabilityEnv copies into result.Error. That is the
//     observability error path used here.
//   - loki: a non-2xx status is reported with its code only; the log lines of
//     a success are copied verbatim into StateDelta["lines"].
//   - github: every status >= 400 puts the whole response body in the Go
//     error, which gitEnv copies into result.Error. A pull request's title is
//     copied verbatim into StateDelta["prs"].
//   - slack: a body that is not JSON is put whole in the error ("malformed
//     response"); a message's text is copied into Observation.State.
//   - claude_code: a non-zero exit puts its stderr in the error, and a plan
//     limit refusal becomes a coreerrors.ProviderRateLimitError, which cliEnv
//     returns inside a scrubbedError that only takes out the delegation token.
//
// Nothing in the pack cleans a configured secret out of any of these today,
// so the tests on those paths are red until slice S3's code lands.

// The planted values: obviously fake, and shaped like no real token so a
// secret scanner does not match them.
const (
	plantedAcme     = "planted-acme-value"
	plantedGlobex   = "planted-globex-value"
	plantedInstance = "planted-instance-value"
)

var plantedValues = []string{plantedAcme, plantedGlobex, plantedInstance}

// leakBackend answers every HTTP request the adapters make, whatever host they
// dial: http.DefaultTransport is replaced for the test, since the GitHub and
// Slack adapters name their hosts in the code. Each answer repeats the
// Authorization header the request carried, or, when noisy, every planted
// value at once.
type leakBackend struct {
	// fail makes each backend answer its error shape.
	fail bool
	// noisy makes each success name every planted value, not only the one
	// the request carried.
	noisy bool

	mu   sync.Mutex
	seen []string
}

func (b *leakBackend) hosts() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.seen...)
}

// echoed is the text an answer repeats: the bearer the request sent, or all
// planted values when noisy.
func (b *leakBackend) echoed(r *http.Request) string {
	if b.noisy {
		return strings.Join(plantedValues, " ")
	}
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func (b *leakBackend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	b.seen = append(b.seen, r.URL.Host)
	b.mu.Unlock()
	echo := b.echoed(r)
	auth := r.Header.Get("Authorization")
	writeJSON := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	switch {
	case strings.HasSuffix(r.URL.Host, "prom.test"):
		if b.fail {
			// Prometheus answers a bad query with 200 and an error envelope;
			// this one repeats the header it got.
			writeJSON(http.StatusOK, map[string]any{"status": "error", "errorType": "bad_data",
				"error": "rejected request with Authorization " + auth})
			return
		}
		writeJSON(http.StatusOK, map[string]any{"status": "success", "data": map[string]any{
			"resultType": "matrix", "result": []any{map[string]any{
				"metric": map[string]any{"job": "api"}, "values": []any{[]any{1700000000, "1"}},
			}},
		}})
	case strings.HasSuffix(r.URL.Host, "loki.test"):
		if b.fail {
			writeJSON(http.StatusUnauthorized, map[string]any{"message": "bad token " + auth})
			return
		}
		writeJSON(http.StatusOK, map[string]any{"status": "success", "data": map[string]any{
			"resultType": "streams", "result": []any{map[string]any{
				"stream": map[string]any{"service": "gate"},
				"values": []any{[]any{"1700000000000000000", "login refused for key " + echo + " at the gate"}},
			}},
		}})
	case r.URL.Host == "api.github.com":
		if b.fail {
			writeJSON(http.StatusUnauthorized, map[string]any{"message": "Bad credentials",
				"received_authorization": auth})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/pulls") {
			writeJSON(http.StatusOK, []any{map[string]any{
				"number": 7, "title": "Rotate " + echo + " before Friday", "body": "",
				"html_url":   "https://example.invalid/pr/7",
				"created_at": time.Now().UTC().Format(time.RFC3339), "updated_at": time.Now().UTC().Format(time.RFC3339),
				"head": map[string]any{"ref": "rotate", "sha": "abc"}, "base": map[string]any{"ref": "main"},
				"user": map[string]any{"login": "someone"},
			}})
			return
		}
		writeJSON(http.StatusOK, []any{})
	case r.URL.Host == "slack.com":
		if b.fail {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("upstream refused " + auth))
			return
		}
		writeJSON(http.StatusOK, map[string]any{"ok": true, "messages": []any{
			map[string]any{"text": "the key is " + echo + ", please rotate", "user": "U1", "ts": "1700000000.0001"},
		}})
	default:
		writeJSON(http.StatusNotFound, map[string]any{"message": "not found"})
	}
}

// handlerTransport serves every request through a handler, in process.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, r)
	resp := rec.Result()
	resp.Request = r
	return resp, nil
}

// routeHTTPTo sends every request made through http.DefaultTransport to b for
// the rest of the test. No test here runs in parallel for this reason.
func routeHTTPTo(t *testing.T, b *leakBackend) {
	t.Helper()
	prev := http.DefaultTransport
	http.DefaultTransport = handlerTransport{h: b}
	t.Cleanup(func() { http.DefaultTransport = prev })
}

// tenantSecrets is a tenants map giving acme and globex their planted values
// under key.
func tenantSecrets(key string) map[string]any {
	return map[string]any{
		"acme":   map[string]any{key: plantedAcme},
		"globex": map[string]any{key: plantedGlobex},
	}
}

// leakTools configures every slot the pack uses with the instance's own
// planted value and one for each of acme and globex. cliBinary, when not
// empty, adds a claude_code instance running it.
func leakTools(cliBinary string) config.ToolsConfig {
	cfg := config.ToolsConfig{
		Observability: config.SlotConfig{Default: "prom", Instances: map[string]config.InstanceConfig{
			"prom": {Type: "prometheus", Options: map[string]any{
				"url": "http://prom.test", "bearer_token": plantedInstance, "tenants": tenantSecrets("bearer_token")}},
			"logs": {Type: "loki", Options: map[string]any{
				"url": "http://loki.test", "bearer_token": plantedInstance, "tenants": tenantSecrets("bearer_token")}},
		}},
		VersionControl: config.SlotConfig{Default: "forge", Instances: map[string]config.InstanceConfig{
			"forge": {Type: "github", Options: map[string]any{
				"token": plantedInstance, "repo": "example/repo", "tenants": tenantSecrets("token")}},
		}},
		Messaging: config.SlotConfig{Default: "chat", Instances: map[string]config.InstanceConfig{
			"chat": {Type: "slack", Options: map[string]any{
				"bot_token": plantedInstance, "default_channel": "#general", "tenants": tenantSecrets("bot_token")}},
		}},
	}
	if cliBinary != "" {
		cfg.CLIAgents = config.SlotConfig{Default: "agent", Instances: map[string]config.InstanceConfig{
			"agent": {Type: "claude_code", Options: map[string]any{"binary": cliBinary}},
		}}
	}
	return cfg
}

// bindLeak binds every call to the instances leakTools configures, with obs
// as the observability instance.
func bindLeak(obs string) Bindings {
	return func(context.Context, domain.CallContract) map[string]string {
		return map[string]string{"observability": obs, "versioncontrol": "forge", "messaging": "chat", "cli_agents": "agent"}
	}
}

func leakCall(tenant string) domain.CallContract {
	return domain.CallContract{TenantID: tenant, TwinID: "twin-1", ObjectiveID: "obj-1", LoopID: "loop-1", Pass: 1, ActionID: "a-1"}
}

// plantedIn names every planted value found in v: in its JSON encoding, and
// in every string reached by walking it, nested maps, slices and structs
// included.
func plantedIn(v any) []string {
	var texts []string
	if raw, err := json.Marshal(v); err == nil {
		texts = append(texts, string(raw))
	} else {
		texts = append(texts, fmt.Sprintf("%+v", v))
	}
	walkStrings(reflect.ValueOf(v), func(s string) { texts = append(texts, s) })
	var found []string
	for _, p := range plantedValues {
		for _, s := range texts {
			if strings.Contains(s, p) {
				found = append(found, p)
				break
			}
		}
	}
	return found
}

func walkStrings(v reflect.Value, visit func(string)) {
	if !v.IsValid() {
		return
	}
	switch v.Kind() {
	case reflect.String:
		visit(v.String())
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			walkStrings(v.Elem(), visit)
		}
	case reflect.Map:
		iter := v.MapRange()
		for iter.Next() {
			walkStrings(iter.Key(), visit)
			walkStrings(iter.Value(), visit)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			walkStrings(v.Index(i), visit)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				walkStrings(v.Field(i), visit)
			}
		}
	}
}

// wantNoPlanted fails when the result or the error holds any planted value.
func wantNoPlanted(t *testing.T, what string, res any, err error) {
	t.Helper()
	if found := plantedIn(res); len(found) > 0 {
		t.Errorf("%s: the result holds the planted %v: %+v", what, found, res)
	}
	if err != nil {
		if found := plantedIn(err.Error()); len(found) > 0 {
			t.Errorf("%s: the error holds the planted %v: %v", what, found, err)
		}
	}
}

// 1. Error path through CallTool: the backend answers an error that repeats
// the Authorization header it received. Red today: prometheus copies the
// envelope's error text and github the whole body into result.Error.
func TestLeakBackendErrorRepeatingTheTenantSecretIsNotInTheResultOrError(t *testing.T) {
	for _, tc := range []struct {
		name, obs string
		tool      capability.CapabilityID
		params    map[string]any
	}{
		// prometheus: the error envelope of a 200 reaches result.Error.
		{"observability", "prom", CapFetchMetrics, map[string]any{"query": "up"}},
		// github: a 401's body reaches result.Error.
		{"version control", "prom", "software.observe.fetch_commits", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := &leakBackend{fail: true}
			routeHTTPTo(t, backend)
			srv := tenantPack(leakTools("")).MCPServer(bindLeak(tc.obs))

			res, err := srv.CallTool(context.Background(), leakCall("acme"), tc.tool, tc.params)
			if len(backend.hosts()) == 0 {
				t.Fatalf("%s reached no backend: %s", tc.tool, failureText(res, err))
			}
			if failureText(res, err) == "" {
				t.Fatalf("%s succeeded against a failing backend", tc.tool)
			}
			wantNoPlanted(t, string(tc.tool), res, err)
		})
	}
}

// 2. Success path through CallTool: the backend's data holds the planted
// value, in a log line and in a pull request title. The value goes; the text
// around it and the Trust marking stay. Red today: both are copied verbatim.
func TestLeakBackendDataHoldingTheTenantSecretIsCleanedAndKeepsItsTrust(t *testing.T) {
	for _, tc := range []struct {
		name, obs string
		tool      capability.CapabilityID
		params    map[string]any
		around    string
	}{
		{"log line", "logs", CapFetchLogs, map[string]any{"service": "gate"}, "at the gate"},
		{"pull request title", "prom", "software.observe.fetch_prs", nil, "before Friday"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			routeHTTPTo(t, &leakBackend{})
			srv := tenantPack(leakTools("")).MCPServer(bindLeak(tc.obs))

			res, err := srv.CallTool(context.Background(), leakCall("acme"), tc.tool, tc.params)
			if msg := failureText(res, err); msg != "" {
				t.Fatalf("%s failed: %s", tc.tool, msg)
			}
			wantNoPlanted(t, string(tc.tool), res, err)
			raw, _ := json.Marshal(res.StateDelta)
			if !strings.Contains(string(raw), tc.around) {
				t.Errorf("the text around the secret, %q, is gone from %s", tc.around, raw)
			}
			if !res.Trust.IsThirdParty() {
				t.Errorf("Trust = %q, want the third-party marking kept", res.Trust)
			}
		})
	}
}

// 3. A verifier whose command prints a configured secret: stdout does not
// hold it, and exit_code and success are what the command made them. The
// command builds the value with printf so the command line itself holds no
// secret. Red today: verifyEnv copies stdout verbatim.
func TestLeakVerifierOutputPrintingASecretIsCleanedAndKeepsItsVerdict(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cmd     string
		exit    int
		success bool
	}{
		{"passing", "printf '%s-%s-%s\\n' planted acme value", 0, true},
		{"failing", "printf '%s-%s-%s\\n' planted globex value; exit 3", 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := tenantPack(leakTools("")).MCPServer(bindLeak("prom"))

			res, err := srv.CallTool(context.Background(), leakCall("acme"), "software.verify.run_tests",
				map[string]any{"cmd": tc.cmd})
			if err != nil {
				t.Fatalf("run_tests: %v", err)
			}
			wantNoPlanted(t, "run_tests", res, err)
			if res.Success != tc.success {
				t.Errorf("Success = %v, want %v", res.Success, tc.success)
			}
			if got := fmt.Sprint(res.StateDelta["exit_code"]); got != fmt.Sprint(tc.exit) {
				t.Errorf("exit_code = %s, want %d", got, tc.exit)
			}
		})
	}
}

// 4. In process, through the environment the pack's factory builds for a
// tenant: send_message, which the pack's server does not serve, against a
// backend that repeats the header in a body that is not JSON; and Observe,
// whose messages hold the secret. Red today: slack puts the malformed body in
// the error, and commsEnv copies the message text into the observation.
func TestLeakEnvironmentBuiltForATenantKeepsItsSecretOutOfActAndObserve(t *testing.T) {
	ctx := context.Background()
	build := environment.BuildContext{TwinID: "twin-1", TenantID: "acme",
		AdapterBindings: map[string]string{"messaging": "chat"}}

	t.Run("act", func(t *testing.T) {
		backend := &leakBackend{fail: true}
		routeHTTPTo(t, backend)
		env, err := factoryOf(t, tenantPack(leakTools("")), "software.env.communication").Build(build)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		res, err := env.Act(ctx, environment.Action{CapabilityID: "software.act.send_message",
			Params: map[string]any{"channel": "#general", "text": "hello"}})
		if len(backend.hosts()) == 0 {
			t.Fatalf("send_message reached no backend: %s", failureText(res, err))
		}
		if failureText(res, err) == "" {
			t.Fatal("send_message succeeded against a failing backend")
		}
		wantNoPlanted(t, "send_message", res, err)
	})

	t.Run("observe", func(t *testing.T) {
		routeHTTPTo(t, &leakBackend{})
		env, err := factoryOf(t, tenantPack(leakTools("")), "software.env.communication").Build(build)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		obs, err := env.Observe(ctx, environment.ObservationQuery{Filter: map[string]any{"channel": "#general"}})
		if err != nil {
			t.Fatalf("observe: %v", err)
		}
		if _, ok := obs.State["messages"]; !ok {
			t.Fatalf("the observation read no messages: %v", obs.State)
		}
		wantNoPlanted(t, "observe", obs, err)
		if !obs.Trust.IsThirdParty() {
			t.Errorf("Trust = %q, want the third-party marking kept", obs.Trust)
		}
	})
}

// 5. Another tenant's secret, and the instance's own, are taken out too: the
// backend names every planted value, and acme calls. Red today for the same
// reason as 2.
func TestLeakEverySecretOfThePacksSlotsIsTakenOutWhicheverTenantCalls(t *testing.T) {
	for _, tenant := range []string{"acme", "globex", ""} {
		t.Run("tenant="+tenant, func(t *testing.T) {
			routeHTTPTo(t, &leakBackend{noisy: true})
			srv := tenantPack(leakTools("")).MCPServer(bindLeak("logs"))

			res, err := srv.CallTool(context.Background(), leakCall(tenant), CapFetchLogs, map[string]any{"service": "gate"})
			if msg := failureText(res, err); msg != "" {
				t.Fatalf("fetch_logs failed: %s", msg)
			}
			wantNoPlanted(t, "fetch_logs", res, err)
		})
	}
}

// fakeClaude writes a claude_code binary that prints a plan-limit refusal
// holding a configured secret on stderr and exits 1.
func fakeClaude(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\nprintf '%s-%s-%s rejected. ' planted acme value >&2\n" +
		"echo \"You've hit your 5-hour limit · resets 4pm (Europe/Paris)\" >&2\nexit 1\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// 6. A typed error keeps its type when its text is cleaned: the coding
// agent's quota refusal is still a ProviderRateLimitError, while its text
// holds no secret. The type half is green today (scrubbedError keeps the
// chain); the text half is red, since only the delegation token is scrubbed.
func TestLeakCleanedErrorStillUnwrapsToTheProviderRateLimit(t *testing.T) {
	routeHTTPTo(t, &leakBackend{})
	pack := tenantPack(leakTools(fakeClaude(t)))
	env, err := factoryOf(t, pack, "software.env.cli_agent").Build(environment.BuildContext{TwinID: "twin-1", TenantID: "acme",
		AdapterBindings: map[string]string{"cli_agents": "agent", "versioncontrol": "forge"}})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	res, err := env.Act(context.Background(), environment.Action{
		CapabilityID: "software.act.write_code",
		Params: map[string]any{"prompt": "implement the step", "allowed_tools": []any{"Read", "Edit"},
			"worktree_path": t.TempDir()},
	})
	if err == nil {
		t.Fatalf("write_code returned no error for a quota refusal; result %+v", res)
	}
	var limit *coreerrors.ProviderRateLimitError
	if !errors.As(err, &limit) || limit.Provider != "claude_code" {
		t.Errorf("error %v no longer unwraps to the provider's rate limit", err)
	}
	if !errors.Is(err, coreerrors.ErrProviderRateLimited) {
		t.Errorf("error %v is not ErrProviderRateLimited", err)
	}
	wantNoPlanted(t, "write_code", res, err)
}

// 7. Logs: while a tenant's registry is built, with an instance that cannot be
// built (an unknown type, which registry.go reports with slog.Warn), and while
// calls 1 to 3 run, no log line holds a planted value. Green today: the
// registry logs the instance name and type only, and the pack does not log
// results. A regression guard.
func TestLeakNoPlantedValueReachesALogLine(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	cfg := leakTools("")
	cfg.Observability.Instances["broken"] = config.InstanceConfig{Type: "no-such-backend", Options: map[string]any{
		"url": "http://broken.test", "bearer_token": plantedInstance, "tenants": tenantSecrets("bearer_token")}}
	pack := tenantPack(cfg)
	ctx := context.Background()

	failing := &leakBackend{fail: true}
	routeHTTPTo(t, failing)
	srv := pack.MCPServer(bindLeak("prom"))
	_, _ = srv.CallTool(ctx, leakCall("acme"), CapFetchMetrics, map[string]any{"query": "up"})
	_, _ = srv.CallTool(ctx, leakCall("acme"), "software.observe.fetch_commits", nil)
	_, _ = pack.MCPServer(bindLeak("broken")).CallTool(ctx, leakCall("globex"), CapFetchMetrics, map[string]any{"query": "up"})
	http.DefaultTransport = handlerTransport{h: &leakBackend{}}
	_, _ = pack.MCPServer(bindLeak("logs")).CallTool(ctx, leakCall("acme"), CapFetchLogs, map[string]any{"service": "gate"})
	_, _ = srv.CallTool(ctx, leakCall("acme"), "software.observe.fetch_prs", nil)
	_, _ = srv.CallTool(ctx, leakCall("acme"), "software.verify.run_tests",
		map[string]any{"cmd": "printf '%s-%s-%s\\n' planted acme value"})

	if !strings.Contains(buf.String(), "no-such-backend") {
		t.Fatalf("the log did not capture the instance that cannot be built; captured:\n%s", buf.String())
	}
	if found := plantedIn(buf.String()); len(found) > 0 {
		t.Errorf("the log holds the planted %v:\n%s", found, buf.String())
	}
}

// 8. A result that holds no secret is unchanged by the pack, in value and in
// Go types: fetch_metrics through the server equals the same read made by the
// observability environment directly over the adapter. Green today, a guard
// that cleaning does not alter ordinary results.
func TestLeakAResultWithNoSecretIsUnchanged(t *testing.T) {
	routeHTTPTo(t, &leakBackend{})
	ctx := context.Background()
	params := map[string]any{"query": "up", "since_minutes": 5}

	got, err := tenantPack(leakTools("")).MCPServer(bindLeak("prom")).CallTool(ctx, leakCall("acme"), CapFetchMetrics, params)
	if err != nil || !got.Success {
		t.Fatalf("fetch_metrics: %v %s", err, got.Error)
	}
	direct := newObservabilityEnv("software.env.observability", observability.NewPrometheus("http://prom.test", plantedAcme))
	want, err := direct.Act(ctx, environment.Action{CapabilityID: CapFetchMetrics, Params: params})
	if err != nil || !want.Success {
		t.Fatalf("direct fetch_metrics: %v %s", err, want.Error)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("a result with no secret changed:\n got %#v\nwant %#v", got, want)
	}
	if got.Trust != environment.TrustOperator {
		t.Errorf("Trust = %q, want operator", got.Trust)
	}
}
