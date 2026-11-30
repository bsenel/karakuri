package delegation

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/auth"
	"github.com/bsenel/karakuri/auth/jwt"
	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
)

// The issuer is the port a pack verifies through.
var _ domain.CredentialVerifier = (*Issuer)(nil)

const actTool capability.CapabilityID = "software.act.write_file"

func aCall() domain.CallContract {
	return domain.CallContract{
		TenantID:    "tenant-a",
		TwinID:      ownTwin,
		ObjectiveID: "objective-1",
		LoopID:      "loop-1",
		Pass:        2,
		ActionID:    "action-1",
		Bounds: agent.AuthorityBounds{
			MaxAutonomousActions: 3,
			RequiresApprovalFor:  []capability.CapabilityID{"software.act.merge"},
			ConfidenceThreshold:  0.7,
		},
	}
}

// issueCall mints a credential for call and returns the call carrying it.
func (h *harness) issueCall(t *testing.T, call domain.CallContract, tool capability.CapabilityID, timeout time.Duration) (domain.CallContract, domain.CallCredential) {
	t.Helper()
	c, err := h.issuer.IssueCall(context.Background(), call, tool, timeout)
	if err != nil {
		t.Fatalf("IssueCall: %v", err)
	}
	if c.Token == "" || c.ID == "" {
		t.Fatalf("IssueCall returned an empty credential: ID %q, token empty %t", c.ID, c.Token == "")
	}
	call.Credential = c.Token
	return call, c
}

// refused asserts a real refusal, not the scaffold's, and that the error text
// carries neither the token nor its signature.
func refused(t *testing.T, err error, token, what string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: accepted, want a refusal", what)
		return
	}
	if errors.Is(err, ErrNotImplemented) {
		t.Errorf("%s: %v, want a real refusal", what, err)
	}
	noToken(t, err, token, what)
}

func noToken(t *testing.T, err error, token, what string) {
	t.Helper()
	if err == nil || token == "" {
		return
	}
	msg := err.Error()
	if strings.Contains(msg, token) {
		t.Errorf("%s: error text contains the token", what)
	}
	if sig := token[strings.LastIndex(token, ".")+1:]; sig != "" && strings.Contains(msg, sig) {
		t.Errorf("%s: error text contains the token's signature", what)
	}
}

func TestCallCredentialVerifiesForItsOwnCallAndTool(t *testing.T) {
	h := newHarness(t)
	call, c := h.issueCall(t, aCall(), actTool, time.Minute)

	if err := h.issuer.VerifyCall(context.Background(), call, actTool); err != nil {
		t.Fatalf("VerifyCall on its own call = %v, want nil", err)
	}

	claims, err := jwt.Parse(c.Token, h.keys, jwt.Validation{
		Issuer:   h.cfg.Issuer,
		Audience: AudiencePack,
		Type:     TokenTypePackCall,
		Leeway:   time.Nanosecond,
		Now:      func() time.Time { return h.now },
	})
	if err != nil {
		t.Fatalf("parse the call token as a pack_call for karakuri-pack: %v", err)
	}
	if claims.Subject != ownTwin {
		t.Errorf("sub = %q, want the twin %q", claims.Subject, ownTwin)
	}
	if claims.ID != c.ID {
		t.Errorf("jti = %q, want the credential ID %q", claims.ID, c.ID)
	}
	if len(claims.Roles) != 0 || len(claims.Scopes) != 0 {
		t.Errorf("roles %v scopes %v, want none: a pack call reads nothing of the API", claims.Roles, claims.Scopes)
	}
	if !claims.Expiry().Equal(c.ExpiresAt.UTC()) {
		t.Errorf("exp = %s, credential ExpiresAt = %s", claims.Expiry(), c.ExpiresAt)
	}
}

func TestCallCredentialIsRefusedForAnythingElse(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	call, c := h.issueCall(t, aCall(), actTool, time.Minute)

	// A token for the same call, signed by a keyring with the same key ID and
	// another secret.
	otherKey, err := jwt.NewHMACKey("k1", []byte("fedcba9876543210fedcba9876543210"))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	otherKeys, err := jwt.NewKeyring(otherKey)
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	foreign, err := NewIssuer(h.store, otherKeys, h.cfg, &recorder{}).
		WithClock(func() time.Time { return h.now }).
		IssueCall(ctx, aCall(), actTool, time.Minute)
	if err != nil {
		t.Fatalf("IssueCall on the other keyring: %v", err)
	}

	cases := []struct {
		name string
		edit func(*domain.CallContract)
		tool capability.CapabilityID
	}{
		{"empty token", func(k *domain.CallContract) { k.Credential = "" }, actTool},
		{"malformed token", func(k *domain.CallContract) { k.Credential = "not.a.token" }, actTool},
		{"another keyring", func(k *domain.CallContract) { k.Credential = foreign.Token }, actTool},
		{"another tenant", func(k *domain.CallContract) { k.TenantID = "tenant-b" }, actTool},
		{"another twin", func(k *domain.CallContract) { k.TwinID = otherTwin }, actTool},
		{"another objective", func(k *domain.CallContract) { k.ObjectiveID = "objective-2" }, actTool},
		{"another loop", func(k *domain.CallContract) { k.LoopID = "loop-2" }, actTool},
		{"another pass", func(k *domain.CallContract) { k.Pass = 3 }, actTool},
		{"another action", func(k *domain.CallContract) { k.ActionID = "action-2" }, actTool},
		{"another tool", func(*domain.CallContract) {}, "software.act.open_pull_request"},
		{"changed bounds", func(k *domain.CallContract) { k.Bounds.MaxAutonomousActions = agent.UnlimitedActions }, actTool},
		{"bounds lose an approval", func(k *domain.CallContract) { k.Bounds.RequiresApprovalFor = nil }, actTool},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			k := call
			tc.edit(&k)
			refused(t, h.issuer.VerifyCall(ctx, k, tc.tool), c.Token, tc.name)
		})
	}
	// The unchanged call still verifies: the cases above refused for their edit.
	if err := h.issuer.VerifyCall(ctx, call, actTool); err != nil {
		t.Fatalf("VerifyCall on the unchanged call = %v", err)
	}
}

func TestCallCredentialExpiresWithTheTimeoutAndNoLeeway(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	// A clock off the whole second, so truncation matters.
	h.now = h.now.Add(300 * time.Millisecond)
	issuedAt := h.now
	timeout := 90 * time.Second
	call, c := h.issueCall(t, aCall(), actTool, timeout)

	if c.ExpiresAt.After(issuedAt.Add(timeout)) {
		t.Fatalf("ExpiresAt = %s, later than now+timeout %s", c.ExpiresAt, issuedAt.Add(timeout))
	}
	if !c.ExpiresAt.After(issuedAt) {
		t.Fatalf("ExpiresAt = %s, not after issue time %s", c.ExpiresAt, issuedAt)
	}
	if c.ExpiresAt.Truncate(time.Second) != c.ExpiresAt {
		t.Errorf("ExpiresAt = %s, want whole seconds", c.ExpiresAt)
	}

	h.now = c.ExpiresAt.Add(-time.Millisecond)
	if err := h.issuer.VerifyCall(ctx, call, actTool); err != nil {
		t.Fatalf("VerifyCall just before expiry = %v, want nil", err)
	}
	for _, past := range []time.Duration{time.Millisecond, time.Second, jwt.DefaultLeeway / 2} {
		h.now = c.ExpiresAt.Add(past)
		refused(t, h.issuer.VerifyCall(ctx, call, actTool), c.Token, "verify "+past.String()+" past expiry")
	}
}

func TestCallCredentialExpiryIsNeverPastTheTimeout(t *testing.T) {
	h := newHarness(t)
	base := h.now
	for _, off := range []time.Duration{0, time.Nanosecond, 499 * time.Millisecond, 999 * time.Millisecond} {
		for _, timeout := range []time.Duration{time.Second, 1500 * time.Millisecond, 10 * time.Minute} {
			h.now = base.Add(off)
			c, err := h.issuer.IssueCall(context.Background(), aCall(), actTool, timeout)
			if err != nil {
				// A timeout that leaves no whole second ahead is refused (see below).
				if errors.Is(err, ErrNotImplemented) {
					t.Fatalf("IssueCall(offset %s, timeout %s): %v", off, timeout, err)
				}
				continue
			}
			if c.ExpiresAt.After(h.now.Add(timeout)) {
				t.Errorf("offset %s timeout %s: ExpiresAt %s after now+timeout %s", off, timeout, c.ExpiresAt, h.now.Add(timeout))
			}
		}
	}
}

func TestRevokedCallCredentialIsRefused(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	call, c := h.issueCall(t, aCall(), actTool, time.Minute)
	if err := h.issuer.VerifyCall(ctx, call, actTool); err != nil {
		t.Fatalf("VerifyCall before revoke = %v", err)
	}

	h.issuer.RevokeCall(c.ID)
	refused(t, h.issuer.VerifyCall(ctx, call, actTool), c.Token, "verify after revoke")
	// Revoking twice, or an ID never issued, is harmless.
	h.issuer.RevokeCall(c.ID)
	h.issuer.RevokeCall("never-issued")
	h.issuer.RevokeCall("")
	refused(t, h.issuer.VerifyCall(ctx, call, actTool), c.Token, "verify after a second revoke")

	// Revoking one credential leaves another live.
	other, oc := h.issueCall(t, aCall(), actTool, time.Minute)
	if err := h.issuer.VerifyCall(ctx, other, actTool); err != nil {
		t.Fatalf("VerifyCall on a second credential after revoking the first = %v", err)
	}
	if oc.ID == c.ID {
		t.Fatalf("two credentials share the ID %q", c.ID)
	}
}

func TestCallCredentialDoesNotSurviveARestart(t *testing.T) {
	h := newHarness(t)
	call, c := h.issueCall(t, aCall(), actTool, time.Minute)

	restarted := NewIssuer(h.store, h.keys, h.cfg, &recorder{}).WithClock(func() time.Time { return h.now })
	refused(t, restarted.VerifyCall(context.Background(), call, actTool), c.Token, "verify on a restarted issuer")
}

func TestIssueCallRefusesWhatItCannotScope(t *testing.T) {
	h := newHarness(t)
	noTwin := aCall()
	noTwin.TwinID = ""
	cases := []struct {
		name    string
		call    domain.CallContract
		timeout time.Duration
	}{
		{"no twin", noTwin, time.Minute},
		{"zero timeout", aCall(), 0},
		{"negative timeout", aCall(), -time.Second},
		{"shorter than a whole second", aCall(), 999 * time.Millisecond},
		{"a nanosecond", aCall(), time.Nanosecond},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := h.issuer.IssueCall(context.Background(), tc.call, actTool, tc.timeout)
			if err == nil || errors.Is(err, ErrNotImplemented) {
				t.Fatalf("IssueCall = %v, want a real refusal", err)
			}
			if c.Token != "" || c.ID != "" {
				t.Errorf("a refused IssueCall returned a credential: ID %q, token empty %t", c.ID, c.Token == "")
			}
		})
	}
	if n := h.issuer.liveCalls(); n != 0 {
		t.Errorf("live calls after only refusals = %d, want 0", n)
	}
}

func TestCallTokenAndAccessTokenAreNotInterchangeable(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	call, c := h.issueCall(t, aCall(), actTool, time.Minute)

	// The API refuses the pack's token: it is not an access token for the API.
	if p, err := h.tokens.Verify(ctx, c.Token); err == nil {
		t.Fatalf("TokenService accepted a pack call token as principal %q", p.ID)
	} else {
		noToken(t, err, c.Token, "TokenService.Verify")
	}

	// The pack refuses a Phase 34 access token, even one scoped to the call's twin.
	access := h.issue(t, time.Minute)
	withAccess := call
	withAccess.Credential = access.Token
	refused(t, h.issuer.VerifyCall(ctx, withAccess, actTool), access.Token, "verify a Phase 34 access token")
}

func TestIssueCallWritesNothing(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	principals, err := h.store.ListPrincipals(ctx)
	if err != nil {
		t.Fatalf("ListPrincipals: %v", err)
	}
	bindings, err := h.store.ListBindings(ctx, "")
	if err != nil {
		t.Fatalf("ListBindings: %v", err)
	}

	call, c := h.issueCall(t, aCall(), actTool, time.Minute)
	if err := h.issuer.VerifyCall(ctx, call, actTool); err != nil {
		t.Fatalf("VerifyCall = %v", err)
	}
	h.issuer.RevokeCall(c.ID)

	if after, err := h.store.ListPrincipals(ctx); err != nil || len(after) != len(principals) {
		t.Errorf("principals after a call = %d (%v), want %d", len(after), err, len(principals))
	}
	if after, err := h.store.ListBindings(ctx, ""); err != nil || len(after) != len(bindings) {
		t.Errorf("bindings after a call = %d (%v), want %d", len(after), err, len(bindings))
	}
	if len(h.events.events) != 0 {
		t.Errorf("IssueCall recorded %d tool events, want none", len(h.events.events))
	}
}

func TestCallCredentialIsSafeUnderConcurrency(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	const workers, rounds = 16, 25

	var wg sync.WaitGroup
	errs := make(chan error, workers*rounds*3)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := 0; r < rounds; r++ {
				call := aCall()
				c, err := h.issuer.IssueCall(ctx, call, actTool, time.Minute)
				if err != nil {
					errs <- err
					return
				}
				call.Credential = c.Token
				if err := h.issuer.VerifyCall(ctx, call, actTool); err != nil {
					errs <- err
					return
				}
				h.issuer.RevokeCall(c.ID)
				if err := h.issuer.VerifyCall(ctx, call, actTool); err == nil {
					errs <- errors.New("a revoked credential verified")
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if n := h.issuer.liveCalls(); n != 0 {
		t.Errorf("live calls after every credential was revoked = %d, want 0", n)
	}
}

func TestExpiredCallCredentialsDoNotAccumulate(t *testing.T) {
	h := newHarness(t)
	const n = 50
	for range n {
		h.issueCall(t, aCall(), actTool, 10*time.Second)
	}
	if got := h.issuer.liveCalls(); got != n {
		t.Fatalf("live calls = %d, want %d", got, n)
	}

	// Every one of them has expired by the next issue, which drops them.
	h.now = h.now.Add(11 * time.Second)
	h.issueCall(t, aCall(), actTool, 10*time.Second)
	if got := h.issuer.liveCalls(); got != 1 {
		t.Errorf("live calls after the others expired = %d, want 1", got)
	}
}

// A sanity check on the fixture: the harness config is the API's, so a pack
// call token that verified there would be a real leak, not a test artefact.
func TestHarnessUsesTheAPIConfig(t *testing.T) {
	h := newHarness(t)
	if h.cfg.Audience == AudiencePack || h.cfg.Audience == "" {
		t.Fatalf("harness audience %q, want the API's", h.cfg.Audience)
	}
	if auth.TokenTypeAccess == TokenTypePackCall {
		t.Fatal("pack call token type equals the access token type")
	}
}
