package container_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	corecontainer "github.com/bsenel/karakuri/internal/core/container"
	"github.com/bsenel/karakuri/internal/feature/container"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// Phase 39 step 5, slice S2: the tenant of a twin is the nearest organisation
// its declared membership reaches. Each declared container walks ParentID to
// the first org; a project reaches none. Exactly one distinct org names the
// tenant, none names the empty tenant, and more than one, or a membership that
// cannot be read, is an error: an empty tenant would be served with the
// deployment's own secret, so the rule never guesses one.

// failingTenantStore fails the read named by failOn and passes the rest.
type failingTenantStore struct {
	storage.StorageAdapter
	failOn string
}

var errReadFailed = errors.New("the database is unreachable")

func (s failingTenantStore) GetResourceScopes(ctx context.Context, resourceType, resourceID string) (corecontainer.ResourceScopes, error) {
	if s.failOn == "scopes" {
		return corecontainer.ResourceScopes{}, errReadFailed
	}
	return s.StorageAdapter.GetResourceScopes(ctx, resourceType, resourceID)
}

func (s failingTenantStore) GetContainer(ctx context.Context, id string) (corecontainer.Container, error) {
	if s.failOn == "container" {
		return corecontainer.Container{}, errReadFailed
	}
	return s.StorageAdapter.GetContainer(ctx, id)
}

func newTenantFixture(t *testing.T) (*container.Service, storage.StorageAdapter) {
	t.Helper()
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "tenant.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	store := storage.NewGORMStorage(db)
	return container.NewService(store), store
}

func TestTheTenantOfATwinIsTheNearestOrganisationItsMembershipReaches(t *testing.T) {
	const twin = "twin-tenant"
	type tree struct {
		holding, acme, globex, acmeEng, acmeEngPlatform, subsidiary, subsidiaryOps, crossOrg corecontainer.Container
	}
	// holding
	// ├── subsidiary (org)
	// │   └── subsidiaryOps (team)
	// acme
	// └── acmeEng (team)
	//     └── acmeEngPlatform (team)
	// globex
	// crossOrg (project, no parent)
	build := func(t *testing.T, s *container.Service) tree {
		var tr tree
		tr.holding = mustCreate(t, s, corecontainer.KindOrg, "holding", "")
		tr.subsidiary = mustCreate(t, s, corecontainer.KindOrg, "subsidiary", tr.holding.ID)
		tr.subsidiaryOps = mustCreate(t, s, corecontainer.KindTeam, "Ops", tr.subsidiary.ID)
		tr.acme = mustCreate(t, s, corecontainer.KindOrg, "acme", "")
		tr.acmeEng = mustCreate(t, s, corecontainer.KindTeam, "Engineering", tr.acme.ID)
		tr.acmeEngPlatform = mustCreate(t, s, corecontainer.KindTeam, "Platform", tr.acmeEng.ID)
		tr.globex = mustCreate(t, s, corecontainer.KindOrg, "globex", "")
		tr.crossOrg = mustCreate(t, s, corecontainer.KindProject, "cross-org", "")
		return tr
	}

	cases := []struct {
		name string
		// members is the twin's declared membership; nil leaves the twin
		// without a scopes row at all.
		members func(tree) []string
		failOn  string
		want    func(tree) string
		wantErr bool
		// wantIs is the error the result must wrap, when it names one.
		wantIs error
	}{
		{
			name:    "no membership: the empty tenant",
			members: nil,
			want:    func(tree) string { return "" },
		},
		{
			name:    "an org",
			members: func(tr tree) []string { return []string{tr.acme.ID} },
			want:    func(tr tree) string { return tr.acme.ID },
		},
		{
			name:    "a team under an org",
			members: func(tr tree) []string { return []string{tr.acmeEng.ID} },
			want:    func(tr tree) string { return tr.acme.ID },
		},
		{
			name:    "a team under a team under an org",
			members: func(tr tree) []string { return []string{tr.acmeEngPlatform.ID} },
			want:    func(tr tree) string { return tr.acme.ID },
		},
		{
			name:    "nested orgs: the nearest one",
			members: func(tr tree) []string { return []string{tr.subsidiary.ID} },
			want:    func(tr tree) string { return tr.subsidiary.ID },
		},
		{
			name:    "a team in a nested org: the nearest org above it",
			members: func(tr tree) []string { return []string{tr.subsidiaryOps.ID} },
			want:    func(tr tree) string { return tr.subsidiary.ID },
		},
		{
			name:    "a team and its own org: one tenant",
			members: func(tr tree) []string { return []string{tr.acmeEng.ID, tr.acme.ID} },
			want:    func(tr tree) string { return tr.acme.ID },
		},
		{
			name:    "a project only: none",
			members: func(tr tree) []string { return []string{tr.crossOrg.ID} },
			want:    func(tree) string { return "" },
		},
		{
			name:    "a team and a project: the team's org",
			members: func(tr tree) []string { return []string{tr.acmeEng.ID, tr.crossOrg.ID} },
			want:    func(tr tree) string { return tr.acme.ID },
		},
		{
			name:    "two orgs: an error",
			members: func(tr tree) []string { return []string{tr.acme.ID, tr.globex.ID} },
			wantErr: true,
			wantIs:  container.ErrAmbiguousTenant,
		},
		{
			name:    "teams of two orgs: an error",
			members: func(tr tree) []string { return []string{tr.acmeEng.ID, tr.subsidiaryOps.ID} },
			wantErr: true,
			wantIs:  container.ErrAmbiguousTenant,
		},
		{
			name:    "a nested org and its parent: two tenants, an error",
			members: func(tr tree) []string { return []string{tr.subsidiary.ID, tr.holding.ID} },
			wantErr: true,
			wantIs:  container.ErrAmbiguousTenant,
		},
		{
			name:    "the membership cannot be read: an error",
			members: func(tr tree) []string { return []string{tr.acmeEng.ID} },
			failOn:  "scopes",
			wantErr: true,
			wantIs:  errReadFailed,
		},
		{
			name:    "a container on the way up cannot be read: an error",
			members: func(tr tree) []string { return []string{tr.acmeEng.ID} },
			failOn:  "container",
			wantErr: true,
			wantIs:  errReadFailed,
		},
		{
			name:    "an unreadable membership of a twin in no container is still an error",
			members: nil,
			failOn:  "scopes",
			wantErr: true,
			wantIs:  errReadFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, store := newTenantFixture(t)
			tr := build(t, s)
			if tc.members != nil {
				if err := s.SetResourceContainers(ctx, "twin", twin, tc.members(tr)); err != nil {
					t.Fatalf("declare the twin's membership: %v", err)
				}
			}

			got, err := container.TenantOf(ctx, failingTenantStore{StorageAdapter: store, failOn: tc.failOn}, twin)

			if tc.wantErr {
				if err == nil {
					t.Fatalf("TenantOf = %q with no error; a tenant that cannot be told is an error, never a guess and never the empty tenant", got)
				}
				if got != "" {
					t.Errorf("TenantOf returned tenant %q beside its error; an error names no tenant", got)
				}
				if tc.wantIs != nil && !errors.Is(err, tc.wantIs) {
					t.Errorf("TenantOf error = %v, want one wrapping %v", err, tc.wantIs)
				}
				return
			}
			if err != nil {
				t.Fatalf("TenantOf: %v", err)
			}
			if want := tc.want(tr); got != want {
				t.Errorf("TenantOf = %q, want %q", got, want)
			}
		})
	}
}

// The rule reads the declaration, not the closure: a twin declared in a team is
// named by the team's org even when the closure written beside it also lists
// the org's own parent, and the label's kind prefix is never taken for the ID.
func TestTheTenantIsAContainerIDNotALabel(t *testing.T) {
	ctx := context.Background()
	s, store := newTenantFixture(t)
	acme := mustCreate(t, s, corecontainer.KindOrg, "acme", "")
	eng := mustCreate(t, s, corecontainer.KindTeam, "Engineering", acme.ID)
	if err := s.SetResourceContainers(ctx, "twin", "twin-label", []string{eng.ID}); err != nil {
		t.Fatalf("declare: %v", err)
	}

	got, err := container.TenantOf(ctx, store, "twin-label")
	if err != nil {
		t.Fatalf("TenantOf: %v", err)
	}
	if got != acme.ID {
		t.Errorf("TenantOf = %q, want the org's container ID %q (not its label %q)", got, acme.ID, acme.Label())
	}
}
