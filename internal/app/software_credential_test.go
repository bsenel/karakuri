package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/auth"
	"github.com/bsenel/karakuri/auth/jwt"
	"github.com/bsenel/karakuri/config"
	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/delegation"
	"github.com/bsenel/karakuri/internal/feature/gateway"
	"github.com/bsenel/karakuri/internal/platform/tools"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

// Phase 39 step 6, slice S2, wired as the server wires it: the real
// delegation.Issuer signs every call the gateway routes to the software pack's
// server and the server verifies an acting call through the same issuer. A
// call through the gateway acts; the very same contract, credential and all,
// replayed straight to the server once the call ended is refused, because the
// gateway revoked the credential when the call ended.

// callIssuer is a delegation.Issuer over a fresh keyring, as buildAuthStack
// builds one; a call credential touches neither the store nor the audit sink.
func callIssuer(t *testing.T) *delegation.Issuer {
	t.Helper()
	key, err := jwt.NewHMACKey("k1", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	keys, err := jwt.NewKeyring(key)
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	return delegation.NewIssuer(auth.NewMemoryStore(), keys, auth.TokenConfig{Issuer: "karakuri", Audience: "karakuri-api"}, &rowStore{})
}

// credentialedServer is the software pack's server as bootstrap serves it:
// both sides of the call credential set by withCallCredentials with a real
// issuer. Every test here that sends an acting call through a gateway builds
// its server with it.
func credentialedServer(t *testing.T, gw *gateway.Gateway, server *software.MCPServer) *software.MCPServer {
	t.Helper()
	return withCallCredentials(gw, server, callIssuer(t), config.Default().Gateway.CallTimeout())
}

// contractRecorder is a pack's server that hands every call to the real one
// and keeps the contract each call carried.
type contractRecorder struct {
	domain.PackServer
	mu        sync.Mutex
	contracts []domain.CallContract
}

func (r *contractRecorder) CallTool(ctx context.Context, c domain.CallContract, tool capability.CapabilityID, params map[string]any) (environment.ActionResult, error) {
	r.mu.Lock()
	r.contracts = append(r.contracts, c)
	r.mu.Unlock()
	return r.PackServer.CallTool(ctx, c, tool, params)
}

func (r *contractRecorder) seen() []domain.CallContract {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domain.CallContract(nil), r.contracts...)
}

// actingSetup is a gateway serving the software pack's acting tools over a
// repository, with the coding agent a writingAgent.
type actingSetup struct {
	gw       *gateway.Gateway
	server   *software.MCPServer
	recorder *contractRecorder
	agent    *writingAgent
}

func newActingSetup(t *testing.T) actingSetup {
	t.Helper()
	repo := actingRepo(t)
	agent := &writingAgent{}
	reg := tools.NewRegistry()
	reg.CLIAgents.Set("agent", "stub", agent)
	bindings := func(context.Context, domain.CallContract) map[string]string {
		return map[string]string{"cli_agents": "agent"}
	}
	gw := gateway.New(&rowStore{}, karakuriquota.Deps{}, &karakuriquota.Recorder{})
	server := credentialedServer(t, gw,
		software.NewWithTools(reg).MCPServer(bindings).WithWorkspaces(software.NewWorkspaces(repo, time.Hour, time.Now)))
	recorder := &contractRecorder{PackServer: server}
	if err := gw.ServePack(context.Background(), "software", recorder); err != nil {
		t.Fatalf("serve the software pack: %v", err)
	}
	return actingSetup{gw: gw, server: server, recorder: recorder, agent: agent}
}

func writeCodeCall() gateway.Call {
	call := fetchPRsCall()
	call.Capability = "software.act.write_code"
	call.EnvID = "software.env.cli_agent"
	call.Params = map[string]any{
		"prompt":        "implement the step",
		"allowed_tools": []any{"Read", "Edit"},
		"branch":        "karakuri/phase-39-step-06-credential",
	}
	return call
}

func TestAnActingCallThroughTheGatewayActsAndItsCredentialReplayedAfterwardsIsRefused(t *testing.T) {
	s := newActingSetup(t)
	call := writeCodeCall()

	got, err := s.gw.Call(context.Background(), call, notOnTheInProcessPath(t))
	if err != nil {
		t.Fatalf("write_code through the gateway: %v", err)
	}
	if !got.Success {
		t.Fatalf("write_code through the gateway failed: %s", got.Error)
	}
	if n := len(s.agent.worktrees()); n != 1 {
		t.Fatalf("the coding agent ran %d times, want once", n)
	}
	seen := s.recorder.seen()
	if len(seen) != 1 {
		t.Fatalf("the pack's server received %d calls, want one", len(seen))
	}
	if seen[0].Credential == "" {
		t.Fatal("the call reached the pack's server with no credential")
	}

	// The same contract, credential included, straight to the server: the
	// credential died with its call.
	replay, err := s.server.CallTool(context.Background(), seen[0], "software.act.write_code", call.Params)
	if err == nil {
		t.Errorf("the replayed call was not refused: %+v", replay)
	}
	if n := len(s.agent.worktrees()); n != 1 {
		t.Errorf("the coding agent ran %d times; the replay must not reach it", n)
	}
}

// Wired as BootstrapServer wires it: withCallCredentials sets the issuer on
// the gateway and the verifier on the server. With only the server's side an
// acting call through the gateway carries nothing and is refused; with only
// the gateway's side, a call with no credential straight to the server acts.
func TestTheServersSoftwarePackIsServedWithBothSidesOfTheCallCredential(t *testing.T) {
	s := newActingSetup(t)

	got, err := s.gw.Call(context.Background(), writeCodeCall(), notOnTheInProcessPath(t))
	if err != nil || !got.Success {
		t.Fatalf("write_code through the wired gateway: err %v, result %+v; the gateway does not send a credential the server accepts", err, got)
	}
	if seen := s.recorder.seen(); len(seen) != 1 || seen[0].Credential == "" {
		t.Fatalf("the wired gateway sent %d calls, the first with no credential", len(seen))
	}

	bare := domain.CallContract{TenantID: "tenant-1", TwinID: "twin-1", ObjectiveID: "obj-1", LoopID: "loop-1", Pass: 1, ActionID: "action-2"}
	res, err := s.server.CallTool(context.Background(), bare, "software.act.write_code", writeCodeCall().Params)
	if err == nil {
		t.Errorf("an acting call with no credential straight to the wired server acted: %+v; the server has no verifier", res)
	}
	if n := len(s.agent.worktrees()); n != 1 {
		t.Errorf("the coding agent ran %d times, want only the gateway's call", n)
	}
}
