package objective

import (
	"context"
	"reflect"
	"testing"

	coreobjective "github.com/bsenel/karakuri/internal/core/objective"
)

// EB-026: an objective created from a template marks the constraints it copied,
// so that the template's current text can later be told from the objective's
// own. The registered template is not changed by the marking.
func TestCreateMarksTheConstraintsItCopiesFromTheTemplate(t *testing.T) {
	svc := newTestService(t)
	declared := []coreobjective.Constraint{
		{ID: "no-merge", Description: "a human merges", Hard: true, Expression: "no_merge"},
		{ID: "budget", Description: "stay under budget"},
	}
	svc.RegisterTemplate(coreobjective.Template{
		ID:              "tmpl.constrained",
		SuccessCriteria: []coreobjective.Criterion{{ID: "done", Description: "it is done"}},
		Constraints:     append([]coreobjective.Constraint(nil), declared...),
	})

	o, err := svc.Create(context.Background(), CreateRequest{
		Title: "constrained", Domain: "software", TemplateID: "tmpl.constrained",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	saved, err := svc.Get(context.Background(), o.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}

	want := append([]coreobjective.Constraint(nil), declared...)
	for i := range want {
		want[i].FromTemplate = true
	}
	if !reflect.DeepEqual(o.Constraints, want) {
		t.Errorf("created constraints %+v, want the template's, each marked: %+v", o.Constraints, want)
	}
	if !reflect.DeepEqual(saved.Constraints, want) {
		t.Errorf("stored constraints %+v, want the template's, each marked: %+v", saved.Constraints, want)
	}

	registered := svc.ListTemplates()
	if len(registered) != 1 {
		t.Fatalf("%d templates registered, want 1", len(registered))
	}
	if !reflect.DeepEqual(registered[0].Constraints, declared) {
		t.Errorf("the registered template's constraints are now %+v, want %+v", registered[0].Constraints, declared)
	}
}

func TestCreateWithoutATemplateHasNoConstraints(t *testing.T) {
	svc := newTestService(t)

	o, err := svc.Create(context.Background(), CreateRequest{
		Title: "hand-written", Domain: "software",
		SuccessCriteria: []coreobjective.Criterion{{ID: "done", Description: "it is done", Kind: coreobjective.KindJudged, Evidence: "the change"}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	saved, err := svc.Get(context.Background(), o.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(o.Constraints) != 0 || len(saved.Constraints) != 0 {
		t.Errorf("constraints %+v, stored %+v, want none", o.Constraints, saved.Constraints)
	}
}
