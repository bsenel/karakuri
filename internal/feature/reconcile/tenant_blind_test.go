package reconcile

import (
	"context"
	"slices"
	"testing"

	corecontainer "github.com/bsenel/karakuri/internal/core/container"
	"github.com/bsenel/karakuri/internal/core/objective"
	featurecontainer "github.com/bsenel/karakuri/internal/feature/container"
)

// Phase 39 step 5, slice S2, reconcile's side: the environments of a twin
// whose tenant cannot be told (its membership reaches two orgs) are blind, not
// absent. Left out, they would read as drift, since compare counts an
// environment that disappeared since the last convergence as a change, and the
// supervisor would run a pass on a world that did not move. Blind, they
// contribute no SHA, are named in Fingerprint.Blind, and the drift says it
// cannot tell (AGENTS.md rule 10).
func TestTheEnvironmentsOfATwinWhoseTenantCannotBeToldAreSensedBlind(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, Config{})
	f.use(t, map[string]string{"git": "g1", "ticket": "t1"})

	containers := featurecontainer.NewService(f.store)
	mk := func(name string) corecontainer.Container {
		c, err := containers.Create(ctx, featurecontainer.CreateRequest{Kind: corecontainer.KindOrg, Name: name})
		if err != nil {
			t.Fatalf("create org %s: %v", name, err)
		}
		return c
	}
	acme, globex := mk("acme"), mk("globex")

	// The baseline: the twin in one org, its environments seen and hashed.
	if err := containers.SetResourceContainers(ctx, "twin", "twin-split", []string{acme.ID}); err != nil {
		t.Fatalf("declare: %v", err)
	}
	obj := objective.Objective{ID: "obj-split", Domain: "test", TwinID: "twin-split"}
	baseline := fingerprint(ctx, f.svc.envsFor(ctx, obj))
	if baseline.SHA == "" {
		t.Fatalf("baseline fingerprint %+v has no SHA; a twin with one tenant sees its environments", baseline)
	}

	// Then the twin joins a second org: no tenant can be named for it.
	if err := containers.SetResourceContainers(ctx, "twin", "twin-split", []string{acme.ID, globex.ID}); err != nil {
		t.Fatalf("declare: %v", err)
	}
	next := fingerprint(ctx, f.svc.envsFor(ctx, obj))

	for _, id := range []string{"git", "ticket"} {
		if !slices.Contains(next.Blind, id) {
			t.Errorf("Blind = %v, want %s named: an environment the twin's tenant cannot be told for cannot see", next.Blind, id)
		}
		if sha, ok := next.Environments[id]; ok {
			t.Errorf("environment %s contributed SHA %q for a twin whose tenant cannot be told", id, sha)
		}
	}
	if next.SHA != "" {
		t.Errorf("fingerprint SHA = %q, want none: blind is not still", next.SHA)
	}

	drift := compare(baseline, next)
	if !drift.Blind {
		t.Errorf("drift = %+v, want blind: the supervisor cannot tell whether the world moved", drift)
	}
	if drift.Changed {
		t.Errorf("drift = %+v reports a change; environments that cannot see did not move, and left out they would read as drift", drift)
	}
}
