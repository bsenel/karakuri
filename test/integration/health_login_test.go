package integration_test

import (
	"net/http"
	"testing"

	karakuriauth "github.com/bsenel/karakuri/internal/auth"
)

// Phase 47 step 1: without a login, health says only that the server is up.
// The rest of the body is behind GET /api/v1/health/details, which every
// built-in role may read.
func TestHealthWithoutLoginSaysOnlyStatus(t *testing.T) {
	baseURL, adminToken, cleanup := startServer(t)
	defer cleanup()

	t.Run("public body is only the status", func(t *testing.T) {
		resp := doJSON(t, "", http.MethodGet, baseURL+"/api/v1/health", nil)
		assertStatus(t, resp, http.StatusOK)
		body := decodeJSON(t, resp)
		if len(body) != 1 || body["status"] != "ok" {
			t.Errorf(`body = %v, want exactly {"status":"ok"}`, body)
		}
	})

	t.Run("details without a credential", func(t *testing.T) {
		resp := doJSON(t, "", http.MethodGet, baseURL+"/api/v1/health/details", nil)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", resp.StatusCode)
		}
	})

	tokens := map[string]string{karakuriauth.RoleAdmin: adminToken}
	for _, role := range karakuriauth.BuiltinRoles() {
		if role.Name != karakuriauth.RoleAdmin {
			tokens[role.Name] = createUser(t, baseURL, adminToken, "health-"+role.Name, role.Name)
		}
	}

	for role, token := range tokens {
		t.Run("details as "+role, func(t *testing.T) {
			resp := doJSON(t, token, http.MethodGet, baseURL+"/api/v1/health/details", nil)
			if resp.StatusCode != http.StatusOK {
				resp.Body.Close()
				t.Fatalf("status = %d, want 200", resp.StatusCode)
			}
			body := decodeJSON(t, resp)
			if body["status"] != "ok" {
				t.Errorf("status = %v, want ok", body["status"])
			}
			for _, k := range []string{"providers", "adapters", "mcp", "exporters", "git"} {
				if _, ok := body[k]; !ok {
					t.Errorf("details has no %q field: %v", k, body)
				}
			}
			git, ok := body["git"].(map[string]any)
			if !ok {
				t.Fatalf("git = %#v, want an object", body["git"])
			}
			if _, ok := git["repo_path"]; !ok {
				t.Errorf("details has no git.repo_path: %v", git)
			}
		})
	}
}
