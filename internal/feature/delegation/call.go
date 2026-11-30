package delegation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/bsenel/karakuri/auth/jwt"
	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
)

// The credential of one pack call (Phase 39 step 6, ADR 028 section b) is not
// the Phase 34 access token: its own type and audience keep the API's
// TokenService from accepting it.
const (
	TokenTypePackCall = "pack_call"
	AudiencePack      = "karakuri-pack"
)

// Private claims of a pack call token. The twin is the subject and the
// credential ID the jti.
const (
	attrTenant    = "tenant"
	attrObjective = "objective"
	attrLoop      = "loop"
	attrPass      = "pass"
	attrAction    = "action"
	attrTool      = "tool"
	attrBounds    = "bounds_sha256"
)

// callLeeway is the clock skew a call token is verified with. jwt.Validation
// reads zero as DefaultLeeway (60 s), so one nanosecond is "none": a credential
// lives as long as its action, not as long as a skew allowance.
const callLeeway = time.Nanosecond

// IssueCall mints the credential for one call of tool, expiring no later than
// timeout from now. It writes nothing: no principal, no binding and no audit
// row; the ID is held as live until RevokeCall or expiry.
func (i *Issuer) IssueCall(ctx context.Context, call domain.CallContract, tool capability.CapabilityID, timeout time.Duration) (domain.CallCredential, error) {
	if err := ctx.Err(); err != nil {
		return domain.CallCredential{}, fmt.Errorf("delegation: issue call credential: %w", err)
	}
	if call.TwinID == "" {
		return domain.CallCredential{}, errors.New("delegation: a call credential needs a twin to be scoped to")
	}
	if tool == "" {
		return domain.CallCredential{}, errors.New("delegation: a call credential needs a tool")
	}
	if timeout <= 0 {
		return domain.CallCredential{}, fmt.Errorf("delegation: timeout %s is not positive", timeout)
	}
	now := i.now()
	// exp is whole seconds: truncating keeps it at or before now+timeout.
	expiresAt := now.Add(timeout).Truncate(time.Second).UTC()
	if !expiresAt.After(now) {
		return domain.CallCredential{}, fmt.Errorf("delegation: timeout %s is too short to issue a token for", timeout)
	}
	boundsHash, err := hashBounds(call.Bounds)
	if err != nil {
		return domain.CallCredential{}, err
	}
	key, err := i.keys.Active()
	if err != nil {
		return domain.CallCredential{}, fmt.Errorf("delegation: signing key: %w", err)
	}
	id, err := randomHex()
	if err != nil {
		return domain.CallCredential{}, err
	}

	attrs := callAttrs(call, tool)
	attrs[attrBounds] = boundsHash
	token, err := jwt.Sign(jwt.Claims{
		Issuer:    i.cfg.Issuer,
		Subject:   call.TwinID,
		Audience:  AudiencePack,
		ExpiresAt: expiresAt.Unix(),
		IssuedAt:  now.Unix(),
		NotBefore: now.Unix(),
		ID:        id,
		Type:      TokenTypePackCall,
		Attrs:     attrs,
	}, key)
	if err != nil {
		return domain.CallCredential{}, fmt.Errorf("delegation: sign call token: %w", err)
	}

	i.mu.Lock()
	if i.live == nil {
		i.live = make(map[string]time.Time)
	}
	for liveID, exp := range i.live {
		if !exp.After(now) {
			delete(i.live, liveID)
		}
	}
	i.live[id] = expiresAt
	i.mu.Unlock()

	return domain.CallCredential{ID: id, Token: token, ExpiresAt: expiresAt}, nil
}

// VerifyCall checks call.Credential against the call and the tool: signature,
// issuer, audience, type and expiry with no leeway, then every signed claim,
// then that the ID is still live. Errors name what did not match and never
// carry the token.
func (i *Issuer) VerifyCall(ctx context.Context, call domain.CallContract, tool capability.CapabilityID) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("delegation: verify call credential: %w", err)
	}
	if call.Credential == "" {
		return errors.New("delegation: the call carries no credential")
	}
	claims, err := jwt.Parse(call.Credential, i.keys, jwt.Validation{
		Issuer:   i.cfg.Issuer,
		Audience: AudiencePack,
		Type:     TokenTypePackCall,
		Leeway:   callLeeway,
		Now:      i.now,
	})
	if err != nil {
		// jwt errors describe the claims or the format, never the token itself.
		return fmt.Errorf("delegation: call credential refused: %w", err)
	}
	if claims.ID == "" {
		return errors.New("delegation: call credential has no ID")
	}
	if claims.Subject != call.TwinID {
		return errors.New("delegation: call credential was issued for another twin")
	}
	want := callAttrs(call, tool)
	for _, name := range []string{attrTenant, attrObjective, attrLoop, attrPass, attrAction, attrTool} {
		if claims.Attrs[name] != want[name] {
			return fmt.Errorf("delegation: call credential was issued for another %s", name)
		}
	}
	boundsHash, err := hashBounds(call.Bounds)
	if err != nil {
		return err
	}
	if claims.Attrs[attrBounds] != boundsHash {
		return errors.New("delegation: call credential was issued under other authority bounds")
	}

	i.mu.Lock()
	_, live := i.live[claims.ID]
	i.mu.Unlock()
	if !live {
		return fmt.Errorf("delegation: call credential %q is not live", claims.ID)
	}
	return nil
}

// RevokeCall ends the credential with this ID. Revoking an ID that is not
// live does nothing.
func (i *Issuer) RevokeCall(id string) {
	i.mu.Lock()
	delete(i.live, id)
	i.mu.Unlock()
}

// liveCalls is how many call credentials the issuer holds as live.
func (i *Issuer) liveCalls() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.live)
}

// callAttrs is the private claims of a call, without the bounds hash.
func callAttrs(call domain.CallContract, tool capability.CapabilityID) map[string]string {
	return map[string]string{
		attrTenant:    call.TenantID,
		attrObjective: call.ObjectiveID,
		attrLoop:      call.LoopID,
		attrPass:      strconv.Itoa(call.Pass),
		attrAction:    call.ActionID,
		attrTool:      string(tool),
	}
}

// hashBounds is the SHA-256 hex of the JSON of the bounds. encoding/json writes
// struct fields in declaration order and sorts map keys, so equal bounds hash
// equal.
func hashBounds(b agent.AuthorityBounds) (string, error) {
	raw, err := json.Marshal(b)
	if err != nil {
		return "", fmt.Errorf("delegation: encode authority bounds: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
