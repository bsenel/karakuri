package container

import (
	"context"
	"fmt"

	"github.com/bsenel/karakuri/internal/core/container"
	coreerrors "github.com/bsenel/karakuri/internal/core/errors"
)

// ErrAmbiguousTenant is a twin whose declared membership reaches more than one
// organisation, so no single tenant can be named for its calls.
var ErrAmbiguousTenant = fmt.Errorf("%w: membership reaches more than one organisation", coreerrors.ErrConflict)

// TenantStore is the slice of persistence TenantOf reads.
type TenantStore interface {
	GetContainer(ctx context.Context, id string) (container.Container, error)
	GetResourceScopes(ctx context.Context, resourceType, resourceID string) (container.ResourceScopes, error)
}

// TenantOf names the tenant of a twin: the nearest organisation its declared
// membership reaches (Phase 39 step 5).
//
// Each declared container walks ParentID up to the first org; a project
// reaches none. Exactly one distinct org is the tenant, named by its container
// ID. No org is the empty tenant. More than one org, or a read that fails, is
// an error and names no tenant: the empty tenant is served with the
// deployment's own secret, so the rule never falls back to it.
func TenantOf(ctx context.Context, store TenantStore, twinID string) (string, error) {
	scopes, err := store.GetResourceScopes(ctx, "twin", twinID)
	if err != nil {
		return "", fmt.Errorf("read the membership of twin %q: %w", twinID, err)
	}
	var tenant string
	// Direct holds labels ("kind:id"); the walk reads containers by ID.
	for _, id := range labelsToIDs(scopes.Direct) {
		org, err := nearestOrg(ctx, store, id)
		if err != nil {
			return "", err
		}
		if org == "" || org == tenant {
			continue
		}
		if tenant != "" {
			return "", fmt.Errorf("twin %q: %w", twinID, ErrAmbiguousTenant)
		}
		tenant = org
	}
	return tenant, nil
}

// nearestOrg walks from id up its ParentID chain and returns the first org, or
// the empty string when the chain reaches none.
func nearestOrg(ctx context.Context, store TenantStore, id string) (string, error) {
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			return "", fmt.Errorf("%w: container %q is its own ancestor", coreerrors.ErrConflict, id)
		}
		seen[id] = true
		c, err := store.GetContainer(ctx, id)
		if err != nil {
			return "", fmt.Errorf("read container %q: %w", id, err)
		}
		if c.Kind == container.KindOrg {
			return c.ID, nil
		}
		id = c.ParentID
	}
	return "", nil
}
