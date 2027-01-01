package auth_test

import (
	"net/http"
	"testing"

	karakuriauth "github.com/bsenel/karakuri/internal/auth"
)

// The RBAC suite walks the route table, so a route missing from it is never
// asked for by each role, or without a token.
func TestModelCallSumsRouteIsGatedOnCostRead(t *testing.T) {
	for _, r := range karakuriauth.Routes() {
		if r.Pattern == "/cost/calls" && r.Method == http.MethodGet {
			if r.Action != karakuriauth.ActionCostRead || r.Public {
				t.Fatalf("GET /cost/calls = %+v, want cost:read and not public", r)
			}
			return
		}
	}
	t.Fatal("GET /cost/calls is not in the route table")
}
