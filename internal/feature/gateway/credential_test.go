package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// Phase 39 step 6, slice S2, the gateway's half: every call the gateway routes
// to a pack's server, reads included, carries one credential minted for that
// call's contract, tool and timeout, revoked when the call ends however it
// ends. A call that goes nowhere mints none, a lifecycle signal carries none,
// and the call's audit row names the credential by ID, never by token.

// credTimeout is the timeout the gateway is handed with its issuer.
const credTimeout = 90 * time.Second

// issued is one IssueCall the fake issuer took.
type issued struct {
	call    domain.CallContract
	tool    capability.CapabilityID
	timeout time.Duration
	cred    domain.CallCredential
}

// fakeIssuer mints credentials with a token no other value holds, and fails
// every issue with err when err is set.
type fakeIssuer struct {
	err error

	mu      sync.Mutex
	issues  []issued
	revokes []string
}

func (f *fakeIssuer) IssueCall(_ context.Context, call domain.CallContract, tool capability.CapabilityID, timeout time.Duration) (domain.CallCredential, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return domain.CallCredential{}, f.err
	}
	n := len(f.issues) + 1
	c := domain.CallCredential{
		ID:        fmt.Sprintf("cred-%d", n),
		Token:     fmt.Sprintf("planted.pack-call-token.%d-do-not-leak", n),
		ExpiresAt: time.Date(2026, 11, 29, 12, 0, n, 0, time.UTC),
	}
	f.issues = append(f.issues, issued{call: call, tool: tool, timeout: timeout, cred: c})
	return c, nil
}

func (f *fakeIssuer) RevokeCall(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revokes = append(f.revokes, id)
}

func (f *fakeIssuer) snapshot() ([]issued, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]issued(nil), f.issues...), append([]string(nil), f.revokes...)
}

var _ CallCredentials = (*fakeIssuer)(nil)

// credServer is a pack's server serving tools. It records the contract of
// every call and every signal, and while a call runs it asks the issuer
// whether the call's credential was already revoked. It fails every tool call
// with fail, or panics, when told to.
type credServer struct {
	tools  []capability.CapabilityID
	issuer *fakeIssuer
	fail   error
	panics bool

	mu              sync.Mutex
	calls           []packCall
	signals         []packCall
	revokedInFlight []string
}

func (s *credServer) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return s.tools, nil
}

func (s *credServer) CallTool(_ context.Context, c domain.CallContract, tool capability.CapabilityID, params map[string]any) (environment.ActionResult, error) {
	s.mu.Lock()
	if tool == domain.ToolPassEnded || tool == domain.ToolObjectiveEnded {
		s.signals = append(s.signals, packCall{contract: c, tool: tool, params: params})
		s.mu.Unlock()
		return environment.ActionResult{Success: true, Trust: environment.TrustOperator}, nil
	}
	s.calls = append(s.calls, packCall{contract: c, tool: tool, params: params})
	s.mu.Unlock()
	if s.issuer != nil {
		_, revoked := s.issuer.snapshot()
		s.mu.Lock()
		s.revokedInFlight = append(s.revokedInFlight, revoked...)
		s.mu.Unlock()
	}
	if s.panics {
		panic("the pack fell over")
	}
	if s.fail != nil {
		return environment.ActionResult{Success: false, Error: s.fail.Error()}, s.fail
	}
	return environment.ActionResult{Success: true, Trust: environment.TrustOperator}, nil
}

func (s *credServer) received() []packCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]packCall(nil), s.calls...)
}

func (s *credServer) receivedSignals() []packCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]packCall(nil), s.signals...)
}

const (
	credReadTool capability.CapabilityID = "software.observe.fetch_prs"
	credActTool  capability.CapabilityID = "software.act.write_code"
)

// credentialed is a harness whose gateway holds a fake issuer and serves one
// credServer for a read and an acting tool.
func credentialed(t *testing.T, allow bool) (harness, *fakeIssuer, *credServer) {
	t.Helper()
	h := newHarness(allow)
	issuer := &fakeIssuer{}
	server := &credServer{tools: []capability.CapabilityID{credReadTool, credActTool}, issuer: issuer}
	h.gw.WithCredentials(issuer, credTimeout)
	if err := h.gw.ServePack(context.Background(), "software", server); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}
	return h, issuer, server
}

// withoutCredential is c with its Credential cleared, the contract an issuer
// signs.
func withoutCredential(c domain.CallContract) domain.CallContract {
	c.Credential = ""
	return c
}

func TestEveryCallRoutedToAPackCarriesOneCredentialForItsContractToolAndTimeout(t *testing.T) {
	for _, tool := range []capability.CapabilityID{credReadTool, credActTool} {
		t.Run(string(tool), func(t *testing.T) {
			h, issuer, server := credentialed(t, true)
			call := contractCall()
			call.Capability = string(tool)

			if _, err := h.gw.Call(context.Background(), call, notInProcess(t)); err != nil {
				t.Fatalf("call: %v", err)
			}

			issues, revokes := issuer.snapshot()
			if len(issues) != 1 {
				t.Fatalf("the issuer minted %d credentials for one routed call, want exactly one", len(issues))
			}
			want := domain.CallContract{
				TenantID: call.TenantID, TwinID: call.TwinID, ObjectiveID: call.ObjectiveID,
				LoopID: call.LoopID, Pass: call.Pass, ActionID: call.ActionID, Bounds: call.Bounds,
			}
			if !reflect.DeepEqual(issues[0].call, want) {
				t.Errorf("the credential was minted for %+v, want the call's contract %+v", issues[0].call, want)
			}
			if issues[0].tool != tool {
				t.Errorf("the credential was minted for tool %q, want %q", issues[0].tool, tool)
			}
			if issues[0].timeout != credTimeout {
				t.Errorf("the credential was minted for %s, want the gateway's timeout %s", issues[0].timeout, credTimeout)
			}

			got := server.received()
			if len(got) != 1 {
				t.Fatalf("the pack received %d calls, want one", len(got))
			}
			if got[0].contract.Credential != issues[0].cred.Token {
				t.Errorf("the pack saw credential %q, want the token minted for the call", got[0].contract.Credential)
			}
			if !reflect.DeepEqual(withoutCredential(got[0].contract), want) {
				t.Errorf("beside its credential the pack saw %+v, want %+v", got[0].contract, want)
			}
			if !reflect.DeepEqual(revokes, []string{issues[0].cred.ID}) {
				t.Errorf("revoked %v after the call, want exactly the call's credential %q", revokes, issues[0].cred.ID)
			}
			if inFlight := server.revokedInFlight; len(inFlight) != 0 {
				t.Errorf("the credential was revoked while the pack was still running the call: %v", inFlight)
			}
		})
	}
}

func TestEachRoutedCallGetsItsOwnCredential(t *testing.T) {
	h, issuer, server := credentialed(t, true)
	first := contractCall()
	second := contractCall()
	second.ActionID = "action-10"
	second.Capability = string(credActTool)

	for _, call := range []Call{first, second} {
		if _, err := h.gw.Call(context.Background(), call, notInProcess(t)); err != nil {
			t.Fatalf("call %s: %v", call.ActionID, err)
		}
	}

	issues, revokes := issuer.snapshot()
	if len(issues) != 2 {
		t.Fatalf("the issuer minted %d credentials for two calls, want two", len(issues))
	}
	got := server.received()
	if len(got) != 2 || got[0].contract.Credential == got[1].contract.Credential {
		t.Errorf("two calls carried %d contracts and the same credential; each call needs its own", len(got))
	}
	if len(revokes) != 2 || revokes[0] != issues[0].cred.ID || revokes[1] != issues[1].cred.ID {
		t.Errorf("revoked %v, want each call's credential once, in order", revokes)
	}
}

func TestTheCredentialIsRevokedWhenThePackFails(t *testing.T) {
	h, issuer, server := credentialed(t, true)
	server.fail = errors.New("the pack could not act")
	call := contractCall()
	call.Capability = string(credActTool)

	_, err := h.gw.Call(context.Background(), call, notInProcess(t))
	if err == nil {
		t.Fatal("a call the pack failed succeeded")
	}

	issues, revokes := issuer.snapshot()
	if len(issues) != 1 {
		t.Fatalf("issued %d credentials, want one", len(issues))
	}
	if !reflect.DeepEqual(revokes, []string{issues[0].cred.ID}) {
		t.Errorf("revoked %v after a failed call, want exactly its credential %q", revokes, issues[0].cred.ID)
	}
}

func TestTheCredentialIsRevokedWhenThePackPanics(t *testing.T) {
	h, issuer, server := credentialed(t, true)
	server.panics = true
	call := contractCall()
	call.Capability = string(credActTool)

	func() {
		defer func() { _ = recover() }()
		_, _ = h.gw.Call(context.Background(), call, notInProcess(t))
	}()

	issues, revokes := issuer.snapshot()
	if len(issues) != 1 {
		t.Fatalf("issued %d credentials, want one", len(issues))
	}
	if !reflect.DeepEqual(revokes, []string{issues[0].cred.ID}) {
		t.Errorf("revoked %v after the pack panicked, want exactly the call's credential %q", revokes, issues[0].cred.ID)
	}
}

func TestACallWhoseCredentialCannotBeIssuedFailsWithThatErrorAndNeverReachesThePack(t *testing.T) {
	h, issuer, server := credentialed(t, true)
	issueErr := errors.New("the keyring has no active key")
	issuer.err = issueErr
	call := contractCall()
	call.Capability = string(credActTool)

	result, err := h.gw.Call(context.Background(), call, notInProcess(t))
	if !errors.Is(err, issueErr) {
		t.Errorf("err = %v, want the issue failure %v", err, issueErr)
	}
	if result.Success {
		t.Errorf("result = %+v; a call with no credential must fail", result)
	}
	if got := server.received(); len(got) != 0 {
		t.Errorf("the pack received %d calls though no credential could be issued", len(got))
	}
	if _, revokes := issuer.snapshot(); len(revokes) != 0 {
		t.Errorf("revoked %v, but nothing was issued", revokes)
	}
}

func TestACallTheQuotaRefusesIssuesNoCredential(t *testing.T) {
	h, issuer, server := credentialed(t, false)
	call := contractCall()
	call.Capability = string(credActTool)

	_, err := h.gw.Call(context.Background(), call, notInProcess(t))
	var refusal *QuotaRefusal
	if !errors.As(err, &refusal) {
		t.Fatalf("err = %v, want the quota's refusal", err)
	}
	if issues, _ := issuer.snapshot(); len(issues) != 0 {
		t.Errorf("issued %d credentials for a call the quota refused", len(issues))
	}
	if got := server.received(); len(got) != 0 {
		t.Errorf("the pack received %d calls the quota refused", len(got))
	}
}

func TestACallWhoseTenantCannotBeToldIssuesNoCredential(t *testing.T) {
	h, issuer, server := credentialed(t, true)
	call := contractCall()
	call.Capability = string(credActTool)
	call.TenantErr = errors.New("the twin's membership could not be read")

	if _, err := h.gw.Call(context.Background(), call, notInProcess(t)); err == nil {
		t.Fatal("a call whose tenant cannot be told succeeded")
	}
	if issues, _ := issuer.snapshot(); len(issues) != 0 {
		t.Errorf("issued %d credentials for a call that goes nowhere", len(issues))
	}
	if got := server.received(); len(got) != 0 {
		t.Errorf("the pack received %d calls whose tenant cannot be told", len(got))
	}
}

func TestACallOnTheInProcessPathIssuesNoCredential(t *testing.T) {
	h, issuer, _ := credentialed(t, true)
	call := contractCall()
	call.Capability = "software.act.send_message"

	if _, err := h.gw.Call(context.Background(), call, func(context.Context) (environment.ActionResult, error) {
		return environment.ActionResult{Success: true}, nil
	}); err != nil {
		t.Fatalf("call: %v", err)
	}
	if issues, _ := issuer.snapshot(); len(issues) != 0 {
		t.Errorf("issued %d credentials for a call no pack serves", len(issues))
	}
}

func TestLifecycleSignalsCarryNoCredential(t *testing.T) {
	h, issuer, server := credentialed(t, true)
	call := contractCall()
	call.Capability = string(credActTool)
	if _, err := h.gw.Call(context.Background(), call, notInProcess(t)); err != nil {
		t.Fatalf("call: %v", err)
	}
	pass := domain.CallContract{TenantID: call.TenantID, TwinID: call.TwinID, ObjectiveID: call.ObjectiveID, LoopID: call.LoopID, Pass: call.Pass}

	h.gw.PassEnded(context.Background(), pass)
	h.gw.ObjectiveEnded(context.Background(), pass)

	signals := server.receivedSignals()
	if len(signals) != 2 {
		t.Fatalf("the pack received %d signals, want pass ended and objective ended", len(signals))
	}
	for _, s := range signals {
		if s.contract.Credential != "" {
			t.Errorf("%s carried a credential; a lifecycle signal acts on nothing and carries none", s.tool)
		}
	}
	if issues, _ := issuer.snapshot(); len(issues) != 1 {
		t.Errorf("issued %d credentials, want only the call's one; signals mint none", len(issues))
	}
}

func TestAGatewayWithNoIssuerSendsNoCredential(t *testing.T) {
	h := newHarness(true)
	server := &credServer{tools: []capability.CapabilityID{credActTool}}
	if err := h.gw.ServePack(context.Background(), "software", server); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}
	call := contractCall()
	call.Capability = string(credActTool)

	if _, err := h.gw.Call(context.Background(), call, notInProcess(t)); err != nil {
		t.Fatalf("call: %v", err)
	}
	got := server.received()
	if len(got) != 1 {
		t.Fatalf("the pack received %d calls, want one", len(got))
	}
	if got[0].contract.Credential != "" {
		t.Errorf("a gateway with no issuer sent credential %q", got[0].contract.Credential)
	}
}

func TestTheCallsAuditRowNamesItsCredentialByIDAndNeverByToken(t *testing.T) {
	h, issuer, _ := credentialed(t, true)
	call := contractCall()
	call.Capability = string(credActTool)

	if _, err := h.gw.Call(context.Background(), call, notInProcess(t)); err != nil {
		t.Fatalf("call: %v", err)
	}

	issues, _ := issuer.snapshot()
	if len(issues) != 1 {
		t.Fatalf("issued %d credentials, want one", len(issues))
	}
	cred := issues[0].cred
	rows := h.store.saved()
	if len(rows) != 1 {
		t.Fatalf("audit rows = %d, want exactly one for the call", len(rows))
	}
	var payload struct {
		Credential *struct {
			ID        string    `json:"id"`
			ExpiresAt time.Time `json:"expires_at"`
		} `json:"credential"`
	}
	if err := json.Unmarshal([]byte(rows[0].PayloadJSON), &payload); err != nil {
		t.Fatalf("audit payload %s: %v", rows[0].PayloadJSON, err)
	}
	if payload.Credential == nil {
		t.Fatalf("the audit row's payload %s names no credential", rows[0].PayloadJSON)
	}
	if payload.Credential.ID != cred.ID {
		t.Errorf("the audit row names credential %q, want %q", payload.Credential.ID, cred.ID)
	}
	if !payload.Credential.ExpiresAt.Equal(cred.ExpiresAt) {
		t.Errorf("the audit row says the credential expires at %s, want %s", payload.Credential.ExpiresAt, cred.ExpiresAt)
	}
	if row := fmt.Sprintf("%+v", rows[0]); strings.Contains(row, cred.Token) {
		t.Error("the audit row carries the credential's token")
	}
}

// captureLogs sends slog's default output to a buffer for the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestTheCredentialsTokenReachesNoParamsAuditRowOrLogLine(t *testing.T) {
	logs := captureLogs(t)
	h, issuer, server := credentialed(t, true)
	call := contractCall()
	call.Capability = string(credActTool)

	if _, err := h.gw.Call(context.Background(), call, notInProcess(t)); err != nil {
		t.Fatalf("call: %v", err)
	}
	// A pack that fails its signals logs a warning; it must not name a token
	// either.
	server.fail = errors.New("down")
	h.gw.PassEnded(context.Background(), domain.CallContract{TwinID: call.TwinID, ObjectiveID: call.ObjectiveID, LoopID: call.LoopID, Pass: call.Pass})

	issues, _ := issuer.snapshot()
	if len(issues) != 1 {
		t.Fatalf("issued %d credentials, want one", len(issues))
	}
	token := issues[0].cred.Token
	got := server.received()
	if len(got) != 1 {
		t.Fatalf("the pack received %d calls, want one", len(got))
	}
	if strings.Contains(fmt.Sprintf("%v", got[0].params), token) {
		t.Error("the call's params carry the credential's token; it travels on the contract only")
	}
	if strings.Contains(fmt.Sprintf("%v", call.Params), token) {
		t.Error("the caller's params gained the credential's token")
	}
	for _, row := range h.store.saved() {
		if strings.Contains(row.PayloadJSON, token) {
			t.Errorf("audit row %s carries the token", row.ID)
		}
	}
	if strings.Contains(logs.String(), token) {
		t.Error("a log line carries the credential's token")
	}
}

// A call made for no twin gets no credential: the issuer refuses an empty twin,
// and a read must not fail for want of one. The gateway still calls the pack,
// whose acting tools refuse a call with no credential on their own.
func TestACallWithNoTwinIssuesNoCredentialAndStillReachesThePack(t *testing.T) {
	for _, tool := range []capability.CapabilityID{credReadTool, credActTool} {
		t.Run(string(tool), func(t *testing.T) {
			h, issuer, server := credentialed(t, true)
			call := contractCall()
			call.TwinID = ""
			call.Capability = string(tool)

			if _, err := h.gw.Call(context.Background(), call, notInProcess(t)); err != nil {
				t.Fatalf("call: %v", err)
			}
			issues, revokes := issuer.snapshot()
			if len(issues) != 0 || len(revokes) != 0 {
				t.Errorf("issued %d and revoked %d credentials for a call with no twin, want none", len(issues), len(revokes))
			}
			got := server.received()
			if len(got) != 1 {
				t.Fatalf("the pack received %d calls, want one", len(got))
			}
			if got[0].contract.Credential != "" {
				t.Errorf("a call with no twin carried credential %q", got[0].contract.Credential)
			}
			rows := h.store.saved()
			if len(rows) != 1 {
				t.Fatalf("audit rows = %d, want exactly one", len(rows))
			}
			var payload map[string]any
			if err := json.Unmarshal([]byte(rows[0].PayloadJSON), &payload); err != nil {
				t.Fatalf("audit payload %s: %v", rows[0].PayloadJSON, err)
			}
			if _, ok := payload["credential"]; ok {
				t.Errorf("the audit row %s names a credential for a call that had none", rows[0].PayloadJSON)
			}
		})
	}
}

// The control: with a twin, an issue failure still fails the call before the
// pack.
func TestACallWithATwinWhoseCredentialCannotBeIssuedStillNeverReachesThePack(t *testing.T) {
	h, issuer, server := credentialed(t, true)
	issuer.err = errors.New("the keyring has no active key")
	call := contractCall()
	if call.TwinID == "" {
		t.Fatal("the control needs a call with a twin")
	}
	call.Capability = string(credReadTool)

	if _, err := h.gw.Call(context.Background(), call, notInProcess(t)); err == nil {
		t.Error("a call whose credential could not be issued succeeded")
	}
	if got := server.received(); len(got) != 0 {
		t.Errorf("the pack received %d calls though no credential could be issued", len(got))
	}
}
