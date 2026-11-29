package delegation

import (
	"context"
	"time"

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

// IssueCall mints the credential for one call of tool, expiring no later than
// timeout from now. Scaffold: the code is the next action's.
func (i *Issuer) IssueCall(ctx context.Context, call domain.CallContract, tool capability.CapabilityID, timeout time.Duration) (domain.CallCredential, error) {
	return domain.CallCredential{}, ErrNotImplemented
}

// VerifyCall checks call.Credential against the call and the tool. Scaffold:
// it fails closed until the code lands.
func (i *Issuer) VerifyCall(ctx context.Context, call domain.CallContract, tool capability.CapabilityID) error {
	return ErrNotImplemented
}

// RevokeCall ends the credential with this ID. Scaffold.
func (i *Issuer) RevokeCall(id string) {}

// liveCalls is how many call credentials the issuer holds as live. Scaffold.
func (i *Issuer) liveCalls() int { return 0 }
