package software

// Phase 39 step 6, slice S2, the pack's half: the software pack's server
// refuses an acting call (a tool whose ID starts with software.act.) unless
// the call carries a credential its verifier accepts for that very call and
// tool, and it refuses before it builds any environment or makes any worktree.
// A server with no verifier refuses every acting call (fail closed). Observe
// tools, verifiers and lifecycle signals are not gated in this group.
//
// The verifier is packCredentials, a fake of the domain.CredentialVerifier
// port with the rules delegation.Issuer applies: the pack cannot import the
// feature layer, which is the point of the port (ADR 028 section b). The
// real issuer is driven end to end in internal/app/software_credential_test.go.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
)

// packCredentialLife is how long a credential packCredentials issues lives.
const packCredentialLife = time.Minute

// packGrant is one credential packCredentials issued.
type packGrant struct {
	call    domain.CallContract
	tool    capability.CapabilityID
	expires time.Time
	revoked bool
}

// packCredentials issues opaque tokens for one call and tool and verifies them
// as delegation.Issuer.VerifyCall does: present, known, live, unexpired, and
// for exactly the call's contract and the tool asked for.
type packCredentials struct {
	clock *packClock

	mu       sync.Mutex
	grants   map[string]*packGrant
	verified int
}

var _ domain.CredentialVerifier = (*packCredentials)(nil)

func newPackCredentials() *packCredentials {
	return &packCredentials{
		clock:  &packClock{t: time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)},
		grants: map[string]*packGrant{},
	}
}

// issue returns call carrying a fresh credential for it and tool.
func (p *packCredentials) issue(call domain.CallContract, tool capability.CapabilityID) domain.CallContract {
	p.mu.Lock()
	defer p.mu.Unlock()
	call.Credential = ""
	token := fmt.Sprintf("planted.pack-call-token-%d.signature-do-not-leak", len(p.grants)+1)
	p.grants[token] = &packGrant{call: call, tool: tool, expires: p.clock.now().Add(packCredentialLife)}
	call.Credential = token
	return call
}

func (p *packCredentials) revoke(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if g, ok := p.grants[token]; ok {
		g.revoked = true
	}
}

func (p *packCredentials) calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.verified
}

func (p *packCredentials) VerifyCall(_ context.Context, call domain.CallContract, tool capability.CapabilityID) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.verified++
	if call.Credential == "" {
		return errors.New("the call carries no credential")
	}
	g, ok := p.grants[call.Credential]
	switch {
	case !ok:
		return errors.New("unknown credential")
	case g.revoked:
		return errors.New("credential revoked")
	case !p.clock.now().Before(g.expires):
		return errors.New("credential expired")
	case g.tool != tool:
		return errors.New("credential issued for another tool")
	}
	bare := call
	bare.Credential = ""
	if !reflect.DeepEqual(bare, g.call) {
		return errors.New("credential issued for another call")
	}
	return nil
}

// boundsCall is passCall with authority bounds, so a credential is checked
// against them too.
func boundsCall() domain.CallContract {
	c := passCall("obj-1", 1, "write-code")
	c.Bounds = agent.AuthorityBounds{MaxAutonomousActions: 3, ConfidenceThreshold: 0.7}
	return c
}

// unreachedFixture is newPackActingFixture whose agent fails the test if it is
// reached, and whose bindings count how often they are read: the server reads
// them only to build the environment a call runs on.
func unreachedFixture(t *testing.T) (packActingFixture, *int) {
	t.Helper()
	f := newPackActingFixture(t, func(t *testing.T, _ string) {
		t.Error("the coding agent ran for a call the pack should have refused")
	})
	var mu sync.Mutex
	built := 0
	inner := f.srv.bindings
	f.srv.bindings = func(ctx context.Context, call domain.CallContract) map[string]string {
		mu.Lock()
		built++
		mu.Unlock()
		return inner(ctx, call)
	}
	return f, &built
}

// noTree fails the test if the keeper knows a worktree or one is on disk.
func noTree(t *testing.T, f packActingFixture) {
	t.Helper()
	f.ws.mu.Lock()
	known := len(f.ws.known)
	f.ws.mu.Unlock()
	if known != 0 {
		t.Errorf("the keeper holds %d worktrees for a refused call", known)
	}
	if _, err := os.Stat(filepath.Join(f.repo, packWorktreeBase)); err == nil {
		entries, _ := os.ReadDir(filepath.Join(f.repo, packWorktreeBase))
		if len(entries) != 0 {
			t.Errorf("%s holds %d entries after a refused call", packWorktreeBase, len(entries))
		}
	}
}

func TestTheSoftwarePackRefusesAnActingCallWithoutAValidCredential(t *testing.T) {
	const tool capability.CapabilityID = "software.act.write_code"
	cases := []struct {
		name string
		// call is what reaches the server, given the fixture's credentials.
		call func(f packActingFixture) domain.CallContract
	}{
		{"missing", func(packActingFixture) domain.CallContract { return boundsCall() }},
		{"unknown", func(packActingFixture) domain.CallContract {
			c := boundsCall()
			c.Credential = "planted.never-issued.signature"
			return c
		}},
		{"expired", func(f packActingFixture) domain.CallContract {
			c := f.creds.issue(boundsCall(), tool)
			f.creds.clock.advance(packCredentialLife + time.Second)
			return c
		}},
		{"revoked", func(f packActingFixture) domain.CallContract {
			c := f.creds.issue(boundsCall(), tool)
			f.creds.revoke(c.Credential)
			return c
		}},
		{"another twin", func(f packActingFixture) domain.CallContract {
			c := f.creds.issue(boundsCall(), tool)
			c.TwinID = "twin-2"
			return c
		}},
		{"another tenant", func(f packActingFixture) domain.CallContract {
			c := f.creds.issue(boundsCall(), tool)
			c.TenantID = "tenant-2"
			return c
		}},
		{"another objective", func(f packActingFixture) domain.CallContract {
			c := f.creds.issue(boundsCall(), tool)
			c.ObjectiveID = "obj-2"
			return c
		}},
		{"another pass", func(f packActingFixture) domain.CallContract {
			c := f.creds.issue(boundsCall(), tool)
			c.Pass = 2
			return c
		}},
		{"another action", func(f packActingFixture) domain.CallContract {
			c := f.creds.issue(boundsCall(), tool)
			c.ActionID = "write-more"
			return c
		}},
		{"other bounds", func(f packActingFixture) domain.CallContract {
			c := f.creds.issue(boundsCall(), tool)
			c.Bounds.MaxAutonomousActions = 30
			return c
		}},
		{"another tool", func(f packActingFixture) domain.CallContract {
			return f.creds.issue(boundsCall(), "software.act.write_test")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, built := unreachedFixture(t)
			call := tc.call(f)

			res, err := f.srv.CallTool(context.Background(), call, tool, writeCodeParams())
			if err == nil {
				t.Fatalf("an acting call with a %s credential was not refused with an error: %+v", tc.name, res)
			}
			if res.Success {
				t.Errorf("the refused call reports success: %+v", res)
			}
			if f.creds.calls() == 0 {
				t.Error("the server refused without asking its verifier; the refusal is not the credential's")
			}
			if *built != 0 {
				t.Errorf("the server read the twin's bindings %d times; it must refuse before it builds an environment", *built)
			}
			if n := len(f.agent.delegations()); n != 0 {
				t.Errorf("the coding agent ran %d times for a refused call", n)
			}
			noTree(t, f)
			if call.Credential != "" && strings.Contains(err.Error(), call.Credential) {
				t.Error("the refusal's error carries the token")
			}
		})
	}
}

func TestEveryActingToolOfThePacksServerIsGated(t *testing.T) {
	served, err := packWithForge(&vcStub{}).MCPServer(boundTo).ListTools(context.Background())
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	for _, tool := range served {
		if !strings.HasPrefix(string(tool), "software.act.") {
			continue
		}
		t.Run(string(tool), func(t *testing.T) {
			f, built := unreachedFixture(t)
			res, err := f.srv.CallTool(context.Background(), passCall("obj-1", 1, "act"), tool, writeCodeParams())
			if err == nil {
				t.Fatalf("%s with no credential was not refused with an error: %+v", tool, res)
			}
			if *built != 0 || len(f.agent.delegations()) != 0 {
				t.Errorf("%s ran (bindings read %d times, agent %d times) with no credential", tool, *built, len(f.agent.delegations()))
			}
			noTree(t, f)
		})
	}
}

func TestAServerWithNoVerifierRefusesEveryActingCall(t *testing.T) {
	f, built := unreachedFixture(t)
	f.srv.credentials = nil
	// A credential the fixture's issuer would accept: with no verifier the
	// server cannot tell, so it refuses (fail closed).
	call := f.creds.issue(boundsCall(), "software.act.write_code")

	res, err := f.srv.CallTool(context.Background(), call, "software.act.write_code", writeCodeParams())
	if err == nil {
		t.Fatalf("a server with no verifier ran an acting call: %+v", res)
	}
	if *built != 0 || len(f.agent.delegations()) != 0 {
		t.Errorf("the call ran (bindings read %d times, agent %d times) on a server with no verifier", *built, len(f.agent.delegations()))
	}
	noTree(t, f)
}

func TestAValidCredentialLetsWriteCodeRun(t *testing.T) {
	f := newPackActingFixture(t, func(t *testing.T, wt string) {
		writeWork(t, wt, "feature.go", "package feature\n")
	})

	res, err := f.act(boundsCall(), "software.act.write_code", writeCodeParams())
	if err != nil {
		t.Fatalf("write_code with a valid credential: %v", err)
	}
	if !res.Success {
		t.Fatalf("write_code with a valid credential failed: %s", res.Error)
	}
	if n := len(f.agent.delegations()); n != 1 {
		t.Errorf("the coding agent ran %d times, want once", n)
	}
	if f.creds.calls() == 0 {
		t.Error("the server ran an acting call without asking its verifier")
	}
}

func TestObserveToolsVerifiersAndSignalsNeedNoCredential(t *testing.T) {
	f, _ := unreachedFixture(t)

	// A verifier: no worktree holds a bundle, so it runs and finds none; what
	// matters is that it is not refused.
	if _, err := f.srv.CallTool(context.Background(), passCall("obj-1", 1, "measure"), capability.CapabilityID(capWebBundle), map[string]any{"dir": "dist"}); err != nil {
		t.Errorf("a verifier with no credential was refused: %v", err)
	}
	for _, signal := range []capability.CapabilityID{domain.ToolPassEnded, domain.ToolObjectiveEnded} {
		res, err := f.srv.CallTool(context.Background(), passCall("obj-1", 1, ""), signal, nil)
		if err != nil || !res.Success {
			t.Errorf("%s with no credential: err %v, result %+v", signal, err, res)
		}
	}
	served, err := packWithForge(&vcStub{}).MCPServer(boundTo).WithCredentials(newPackCredentials()).
		CallTool(context.Background(), passCall("obj-1", 1, "fetch"), "software.observe.fetch_prs", map[string]any{})
	if err != nil {
		t.Errorf("an observe tool with no credential was refused: %v", err)
	} else if !served.Success {
		t.Errorf("an observe tool with no credential failed: %s", served.Error)
	}
}

func TestTheCallsTokenReachesNoParamsDelegationResultErrorOrLogLine(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	f := newPackActingFixture(t, func(t *testing.T, wt string) {
		writeWork(t, wt, "feature.go", "package feature\n")
	})
	call := f.creds.issue(boundsCall(), "software.act.write_code")
	token := call.Credential
	params := writeCodeParams()

	res, err := f.srv.CallTool(context.Background(), call, "software.act.write_code", params)
	if err != nil || !res.Success {
		t.Fatalf("write_code with a valid credential: err %v, result %+v", err, res)
	}
	// A refused call too: its error must not carry the token.
	f.creds.revoke(token)
	_, refusal := f.srv.CallTool(context.Background(), call, "software.act.write_code", writeCodeParams())

	runs := f.agent.delegations()
	if len(runs) != 1 {
		t.Fatalf("the coding agent ran %d times, want once", len(runs))
	}
	handed, mErr := json.Marshal(runs[0])
	if mErr != nil {
		t.Fatalf("marshal the delegation: %v", mErr)
	}
	places := map[string]string{
		"the delegation (prompt, env, MCP)": string(handed),
		"the call's params":                 fmt.Sprintf("%v", params),
		"the result":                        fmt.Sprintf("%+v", res),
		"the log":                           logs.String(),
	}
	if refusal != nil {
		places["the refusal"] = refusal.Error()
	} else {
		t.Error("a call whose credential was revoked ran")
	}
	sig := token[strings.LastIndex(token, ".")+1:]
	for where, text := range places {
		if strings.Contains(text, token) || strings.Contains(text, sig) {
			t.Errorf("%s carries the call's token", where)
		}
	}
}
