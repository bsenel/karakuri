package loop

import (
	"testing"
	"time"

	"github.com/bsenel/karakuri/auth"
	"github.com/bsenel/karakuri/auth/jwt"
	"github.com/bsenel/karakuri/domains/software"
	"github.com/bsenel/karakuri/internal/feature/delegation"
	"github.com/bsenel/karakuri/internal/feature/gateway"
)

// withPackCredentials sets both sides of the credential of a pack call (Phase
// 39 step 6) as bootstrap sets them: a real delegation.Issuer on the gateway,
// which signs every call it routes, and on the software pack's server, which
// refuses an acting call without one. Every loop test that sends an acting
// call to the pack's server builds the server with it.
func withPackCredentials(t *testing.T, gw *gateway.Gateway, server *software.MCPServer) *software.MCPServer {
	t.Helper()
	key, err := jwt.NewHMACKey("k1", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	keys, err := jwt.NewKeyring(key)
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	issuer := delegation.NewIssuer(auth.NewMemoryStore(), keys, auth.TokenConfig{Issuer: "karakuri", Audience: "karakuri-api"}, nil)
	gw.WithCredentials(issuer, 10*time.Minute)
	return server.WithCredentials(issuer)
}
