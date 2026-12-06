package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/bsenel/karakuri/internal/app"
)

// Phase 47 step 3: every mounted route answers 401 to a caller with no
// credential, except the ones listed below. A route that has to answer without a
// login is added to this list on purpose, with its reason.

// anyMethod marks an exception that holds whatever the method is.
const anyMethod = "*"

var anonymousRoutes = []struct {
	method  string
	pattern string // a trailing "/" before "…" covers everything under it
	reason  string
}{
	{http.MethodGet, "/api/v1/health", "a load balancer and the login screen reach a server they cannot authenticate against"},
	{http.MethodPost, "/api/v1/auth/token", "logging in: the credential is the request"},
	{http.MethodPost, "/api/v1/auth/refresh", "the refresh token in the request is the credential"},
	{anyMethod, "/api/v1/auth/sso/…", "federated login happens before there is a session"},
	{anyMethod, "/api/v1/auth/saml/…", "SAML login happens before there is a session"},
	{anyMethod, "/*", "the web interface's catch-all serves the login screen and its assets"},
}

func answersAnonymously(method, route string) bool {
	return slices.ContainsFunc(anonymousRoutes, func(e struct {
		method  string
		pattern string
		reason  string
	}) bool {
		if e.method != anyMethod && e.method != method {
			return false
		}
		if prefix, ok := strings.CutSuffix(e.pattern, "…"); ok {
			return strings.HasPrefix(route, prefix)
		}
		return route == e.pattern
	})
}

var urlParameter = regexp.MustCompile(`\{[^}]*\}|\*`)

// sweepAnonymous sends every route mounted on router, other than the listed
// exceptions, with no Authorization header and no cookie. It returns the
// "METHOD pattern" of each route it sent and, for each that did not answer 401,
// that name with the status it did answer.
func sweepAnonymous(t *testing.T, router chi.Router) (swept, offending []string) {
	t.Helper()
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route != "/" {
			route = strings.TrimSuffix(route, "/")
		}
		if answersAnonymously(method, route) {
			return nil
		}
		// The deadline ends a stream that was wrongly opened to nobody, so it
		// is reported instead of hanging the test.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		path := urlParameter.ReplaceAllString(route, "placeholder")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, path, nil).WithContext(ctx))

		name := method + " " + route
		swept = append(swept, name)
		if rec.Code != http.StatusUnauthorized {
			offending = append(offending, fmt.Sprintf("%s answered %d", name, rec.Code))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk router: %v", err)
	}
	slices.Sort(offending)
	return swept, offending
}

// sweepTarget starts the server with the Prometheus exporter enabled and its
// scrape token set, so that /metrics is mounted and swept too.
func sweepTarget(t *testing.T) *app.Bootstrap {
	t.Helper()
	t.Setenv(scrapeTokenVar, scrapeToken)
	b, err := bootstrapWithPrometheus(t, "      scrape_token_env: "+scrapeTokenVar)
	if err != nil {
		t.Fatalf("BootstrapServer: %v", err)
	}
	return b
}

func TestEveryRouteRefusesAnAnonymousCaller(t *testing.T) {
	swept, offending := sweepAnonymous(t, sweepTarget(t).App.Router)

	// Without these the sweep could pass by having walked nothing.
	for _, want := range []string{"GET /metrics", "GET /api/v1/health/details", "GET /api/v1/twins/{id}"} {
		if !slices.Contains(swept, want) {
			t.Errorf("the sweep did not reach %q", want)
		}
	}
	for _, route := range offending {
		t.Errorf("without a credential %s, want 401; if it must answer without a login, add it to anonymousRoutes with the reason", route)
	}
}

func TestAnonymousSweepReportsAnUnauthenticatedRoute(t *testing.T) {
	router := sweepTarget(t).App.Router
	// Mounted on the root router, outside the authenticated group.
	router.Get("/api/v1/test-only/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	_, offending := sweepAnonymous(t, router)
	want := "GET /api/v1/test-only/{id} answered 200"
	if !slices.Contains(offending, want) {
		t.Errorf("sweep reported %q, want it to include %q", offending, want)
	}
}
