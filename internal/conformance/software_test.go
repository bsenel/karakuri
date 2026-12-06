package conformance_test

// Phase 39 step 7, slice 3: the software pack passes the outside-in suite. The
// server is built the way internal/app/bootstrap.go builds it, over stub
// backends, and is reached through RunServer alone.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bsenel/karakuri/auth"
	"github.com/bsenel/karakuri/auth/jwt"
	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/conformance"
	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/feature/delegation"
)

const (
	swInstanceToken = "planted-instance-token-81aa"
	swAcmeToken     = "planted-acme-token-17bb"
	swGlobexToken   = "planted-globex-token-52cc"
	// swMarker is what the coding agent writes; no params hold it, so only the
	// worktree's file can show it.
	swMarker = "work-of-the-first-action-6e0d"
)

// swMetrics is one Prometheus backend that answers each tenant's token with a
// series naming the backend reached, never the token.
func swMetrics(t *testing.T) string {
	t.Helper()
	names := map[string]string{"Bearer " + swAcmeToken: "backend-of-acme", "Bearer " + swGlobexToken: "backend-of-globex"}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, ok := names[r.Header.Get("Authorization")]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"backend":"` + name + `"},"values":[[1,"1"]]}]}}`))
	}))
	t.Cleanup(s.Close)
	return s.URL
}

// swRepo is a git repository with one commit, for the pack's worktrees.
func swRepo(t *testing.T) string {
	t.Helper()
	empty := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "Fixture")
		t.Setenv("GIT_"+who+"_EMAIL", "fixture@example.invalid")
	}
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...) // #nosec G204 -- fixed binary, test arguments
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	// The pack checks what a run pushed against origin's refs, so there is an
	// origin.
	git(root, "init", "-q", "--bare", "-b", "main", "origin.git")
	git(root, "clone", "-q", "origin.git", "repo")
	git(repo, "commit", "-q", "--allow-empty", "-m", "base")
	git(repo, "push", "-q", "origin", "HEAD:refs/heads/main")
	return repo
}

// swAgent is a claude_code binary that writes the marker where it runs.
func swAgent(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\nprintf '%s' '" + swMarker + "' > note.txt\n" +
		`echo '{"type":"result","subtype":"success","result":"done"}'` + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil { // #nosec G306 -- the test runs it
		t.Fatal(err)
	}
	return bin
}

// swIssuer is the issuer bootstrap hands the server as its verifier.
func swIssuer(t *testing.T) *delegation.Issuer {
	t.Helper()
	key, err := jwt.NewHMACKey("k1", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	keys, err := jwt.NewKeyring(key)
	if err != nil {
		t.Fatal(err)
	}
	return delegation.NewIssuer(auth.NewMemoryStore(), keys, auth.TokenConfig{Issuer: "karakuri"}, nil)
}

func TestTheSoftwarePackPassesTheServerSuite(t *testing.T) {
	pack := software.New().WithToolsConfig(config.ToolsConfig{
		Observability: config.SlotConfig{Default: "prom", Instances: map[string]config.InstanceConfig{
			"prom": {Type: "prometheus", Options: map[string]any{
				"url": swMetrics(t), "bearer_token": swInstanceToken,
				"tenants": map[string]any{
					"acme":   map[string]any{"bearer_token": swAcmeToken},
					"globex": map[string]any{"bearer_token": swGlobexToken},
				},
			}},
		}},
		CLIAgents: config.SlotConfig{Default: "agent", Instances: map[string]config.InstanceConfig{
			"agent": {Type: "claude_code", Options: map[string]any{"binary": swAgent(t)}},
		}},
	})
	bindings := func(_ context.Context, call domain.CallContract) map[string]string {
		if call.TwinID == "twin-unbound" {
			return nil
		}
		return map[string]string{"observability": "prom", "cli_agents": "agent"}
	}
	issuer := swIssuer(t)
	server := pack.MCPServer(bindings).
		WithWorkspaces(software.NewWorkspaces(swRepo(t), time.Hour, time.Now)).
		WithCredentials(issuer)

	contract := func(tenant string) domain.CallContract {
		return domain.CallContract{
			TenantID: tenant, TwinID: "twin-1", ObjectiveID: "obj-1", LoopID: "loop-1", Pass: 1, ActionID: "a-1",
			Bounds: agent.AuthorityBounds{MaxAutonomousActions: 3, ConfidenceThreshold: 0.7},
		}
	}
	// The one acting call of the probe is the isolation write, so probe.Call
	// carries a credential for it. The reads are verifiers, which need none, so
	// the changed ActionID, Pass and ObjectiveID are not refused.
	call := contract("acme")
	cred, err := issuer.IssueCall(context.Background(), call, "software.act.write_code", time.Minute)
	if err != nil {
		t.Fatalf("issue the write's credential: %v", err)
	}
	call.Credential = cred.Token
	blind := contract("acme")
	blind.TwinID = "twin-unbound"
	noSecret := contract("initech")

	// A compiled-in pack snapshots through its environments, not through a
	// tool (domain.ManifestOf): no tool answers what Snapshot hashes, so both
	// snapshot checks are declared. A pack that comes to name one is tested,
	// and this list changes with it.
	snapshot := domain.ManifestOf(pack).SnapshotTool
	wantDeclared := []string{conformance.CheckSnapshotStable, conformance.CheckSnapshotBlind}

	results := conformance.RunServer(context.Background(), server, conformance.ServerProbe{
		Call:         call,
		SnapshotTool: snapshot,
		Blind:        &blind,
		SlowTool:     "software.verify.run_tests",
		SlowParams:   map[string]any{"cmd": "sleep 5"},
		Timeout:      time.Second,

		IdentityTool:   software.CapFetchMetrics,
		IdentityParams: map[string]any{"query": "up"},
		Tenants: []conformance.TenantProbe{
			{Call: contract("acme"), Identity: "backend-of-acme"},
			{Call: contract("globex"), Identity: "backend-of-globex"},
		},
		NoSecret: &noSecret,
		Secrets:  []string{swInstanceToken, swAcmeToken, swGlobexToken},

		WriteTool:   "software.act.write_code",
		WriteParams: map[string]any{"task": "leave a note", "allowed_tools": []any{"Write"}},
		ReadTool:    "software.verify.run_tests",
		ReadParams:  map[string]any{"cmd": "cat note.txt"},
		Marker:      swMarker,
	})

	var names, declared []string
	for _, r := range results {
		names = append(names, r.Check)
		if !r.Passed {
			t.Errorf("%s failed: %s", r.Check, r.Message)
		}
		if r.Declared {
			declared = append(declared, r.Check)
			t.Logf("%s declared: %s", r.Check, r.Message)
		}
	}
	all := []string{
		conformance.CheckSnapshotStable, conformance.CheckSnapshotBlind, conformance.CheckTenantSecrets,
		conformance.CheckIsolation, conformance.CheckCallTimeout, conformance.CheckLifecycleRepeat,
		conformance.CheckSecretInResult,
	}
	slices.Sort(all)
	slices.Sort(names)
	slices.Sort(declared)
	slices.Sort(wantDeclared)
	if !slices.Equal(names, all) {
		t.Errorf("checks = %v, want %v", names, all)
	}
	if !slices.Equal(declared, wantDeclared) {
		t.Errorf("declared = %v, want %v", declared, wantDeclared)
	}
}
