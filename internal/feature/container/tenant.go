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
// Scaffolding for slice S2's tests; the rule lands in slice S3.
func TenantOf(ctx context.Context, store TenantStore, twinID string) (string, error) {
	return "", nil
}
