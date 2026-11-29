package loop

import (
	"context"
	"fmt"

	"github.com/bsenel/karakuri/internal/core/environment"
	featurecontainer "github.com/bsenel/karakuri/internal/feature/container"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// tenantOfTwin names the tenant of the twin's calls and environments (Phase 39
// step 5): the nearest org its membership reaches. A twin with no ID, or a
// loop with no store, has the empty tenant and reads nothing. An error names
// no tenant and says the tenant cannot be told; the caller must not fall back
// to the empty tenant, which is served with the deployment's own secret.
func tenantOfTwin(ctx context.Context, store storage.StorageAdapter, twinID string) (string, error) {
	if twinID == "" || store == nil {
		return "", nil
	}
	tenant, err := featurecontainer.TenantOf(ctx, store, twinID)
	if err != nil {
		return "", fmt.Errorf("the tenant of twin %s cannot be told: %w", twinID, err)
	}
	return tenant, nil
}

// blindEnv stands in for an environment that could not be built because the
// twin's tenant cannot be told. It keeps the factory's ID and domain, so
// reconcile reads it as blind rather than gone, and it cannot see: every call
// returns the error (AGENTS.md rule 10).
type blindEnv struct {
	id     environment.EnvironmentID
	domain string
	err    error
}

func (e *blindEnv) ID() environment.EnvironmentID { return e.id }
func (e *blindEnv) Domain() string                { return e.domain }

func (e *blindEnv) Observe(context.Context, environment.ObservationQuery) (environment.Observation, error) {
	return environment.Observation{}, e.err
}

func (e *blindEnv) Act(context.Context, environment.Action) (environment.ActionResult, error) {
	return environment.ActionResult{Success: false, Error: e.err.Error()}, e.err
}

func (e *blindEnv) Subscribe(context.Context, environment.EventFilter) (<-chan environment.EnvironmentEvent, error) {
	return nil, e.err
}

func (e *blindEnv) Snapshot(context.Context) (environment.EnvironmentSnapshot, error) {
	return environment.EnvironmentSnapshot{EnvID: e.id}, e.err
}
