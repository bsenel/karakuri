package auth_test

import (
	"net/http"
	"strings"
	"testing"

	extauth "github.com/bsenel/karakuri/auth"
	karakuriauth "github.com/bsenel/karakuri/internal/auth"
)

// Phase 47 step 1: the health details sit behind a permission every built-in
// role holds, and the bare health probe stays public.
func TestHealthRoutes(t *testing.T) {
	byPattern := map[string]karakuriauth.Route{}
	for _, route := range karakuriauth.Routes() {
		if route.Method == http.MethodGet {
			byPattern[route.Pattern] = route
		}
	}

	public, ok := byPattern["/health"]
	if !ok {
		t.Fatal("Routes() does not list GET /health")
	}
	if !public.Public || public.Action != "" {
		t.Errorf("GET /health = %+v, want public and without a permission", public)
	}

	details, ok := byPattern["/health/details"]
	if !ok {
		t.Fatal("Routes() does not list GET /health/details")
	}
	if details.Public || details.Action == "" {
		t.Fatalf("GET /health/details = %+v, want a permission and not public", details)
	}

	authz, roles := builtinAuthorizer(t)
	// The action's own resource type, e.g. "health" for "health:read".
	typ, _, _ := strings.Cut(string(details.Action), ":")
	for _, role := range roles {
		if !allowed(t, authz, role, details.Action, extauth.Collection(typ)) {
			t.Errorf("%s does not hold %s", role, details.Action)
		}
	}
}
