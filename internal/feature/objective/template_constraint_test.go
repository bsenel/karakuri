package objective

import (
	"context"
	"reflect"
	"testing"

	coreobjective "github.com/bsenel/karakuri/internal/core/objective"
)

// EB-026: a template's current rule has to reach the stream that is already
// running, so creation marks which constraints it copied from the template.
// A person's own text carries no mark and is kept.

const constrainedTemplateID = "tmpl.constrained"

func templateConstraints() []coreobjective.Constraint {
	return []coreobjective.Constraint{
		{ID: "no-merge", Description: "never merge", Hard: true},
		{ID: "repairs", Description: "report a failed check", Expression: "checks.failed == 0"},
	}
}

func newConstrainedService(t *testing.T) *Service {
	t.Helper()
	svc := newTestService(t)
	svc.RegisterTemplate(coreobjective.Template{
		ID:              constrainedTemplateID,
		SuccessCriteria: []coreobjective.Criterion{{ID: "done", Description: "it is done"}},
		Constraints:     templateConstraints(),
	})
	return svc
}

// createConstrained creates from the constrained template and returns the
// objective as it was returned and as it was stored.
func createConstrained(t *testing.T, svc *Service, templateID string, own []coreobjective.Constraint) (coreobjective.Objective, coreobjective.Objective) {
	t.Helper()
	req := CreateRequest{Title: "stream", Domain: "software", TemplateID: templateID, Constraints: own}
	if templateID == "" {
		req.SuccessCriteria = []coreobjective.Criterion{{ID: "done", Description: "it is done"}}
	}
	o, err := svc.Create(context.Background(), req)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	stored, err := svc.Get(context.Background(), o.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	return o, stored
}

func onlyConstraint(t *testing.T, cs []coreobjective.Constraint, id string) coreobjective.Constraint {
	t.Helper()
	var found []coreobjective.Constraint
	for _, c := range cs {
		if c.ID == id {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d constraints with ID %q, want 1: %+v", len(found), id, cs)
	}
	return found[0]
}

func TestCreateMarksEveryConstraintItCopiesFromTheTemplate(t *testing.T) {
	svc := newConstrainedService(t)
	o, stored := createConstrained(t, svc, constrainedTemplateID, nil)

	want := templateConstraints()
	for i := range want {
		want[i].FromTemplate = true
	}
	if !reflect.DeepEqual(o.Constraints, want) {
		t.Errorf("returned constraints %+v, want every one marked %+v", o.Constraints, want)
	}
	if !reflect.DeepEqual(stored.Constraints, want) {
		t.Errorf("stored constraints %+v, want every one marked %+v", stored.Constraints, want)
	}
}

// The copy is the objective's own: neither marking it nor editing it may reach
// the registered template.
func TestCreateSharesNoConstraintStorageWithTheTemplate(t *testing.T) {
	svc := newConstrainedService(t)
	o, _ := createConstrained(t, svc, constrainedTemplateID, nil)

	if len(o.Constraints) == 0 {
		t.Fatal("no constraint was copied")
	}
	o.Constraints[0].Description = "edited"

	if got := svc.templates[constrainedTemplateID].Constraints; !reflect.DeepEqual(got, templateConstraints()) {
		t.Errorf("the registered template's constraints changed: %+v", got)
	}
}

func TestCreateKeepsAnOwnConstraintUnmarked(t *testing.T) {
	differing := map[string]coreobjective.Constraint{
		"other description": {ID: "repairs", Description: "repair a failed check", Expression: "checks.failed == 0"},
		"other hardness":    {ID: "repairs", Description: "report a failed check", Hard: true, Expression: "checks.failed == 0"},
		"other expression":  {ID: "repairs", Description: "report a failed check", Expression: "checks.failed < 2"},
	}
	for name, mine := range differing {
		for _, claimed := range []bool{false, true} {
			label := name
			if claimed {
				label += ", claiming the mark"
			}
			t.Run(label, func(t *testing.T) {
				svc := newConstrainedService(t)
				given := mine
				given.FromTemplate = claimed

				o, stored := createConstrained(t, svc, constrainedTemplateID, []coreobjective.Constraint{given})

				for where, cs := range map[string][]coreobjective.Constraint{"returned": o.Constraints, "stored": stored.Constraints} {
					if got := onlyConstraint(t, cs, "repairs"); got != mine {
						t.Errorf("%s: repairs is %+v, want the caller's own, unmarked %+v", where, got, mine)
					}
				}
			})
		}
	}
}

// A given constraint that is exactly the template's is a copy of it, whether or
// not the caller said so.
func TestCreateMarksAGivenConstraintEqualToTheTemplates(t *testing.T) {
	for name, claimed := range map[string]bool{"unmarked": false, "marked": true} {
		t.Run(name, func(t *testing.T) {
			svc := newConstrainedService(t)
			given := templateConstraints()[1]
			given.FromTemplate = claimed

			_, stored := createConstrained(t, svc, constrainedTemplateID, []coreobjective.Constraint{given})

			want := templateConstraints()[1]
			want.FromTemplate = true
			if got := onlyConstraint(t, stored.Constraints, "repairs"); got != want {
				t.Errorf("repairs is %+v, want %+v", got, want)
			}
		})
	}
}

// Only creation can set the mark: an ID the template does not declare, or an
// objective with no template, cannot carry one.
func TestCreateClearsAClaimedConstraintMark(t *testing.T) {
	mine := coreobjective.Constraint{ID: "budget", Description: "stay under budget"}
	claimed := mine
	claimed.FromTemplate = true

	for name, templateID := range map[string]string{
		"ID the template does not declare": constrainedTemplateID,
		"no template":                      "",
	} {
		t.Run(name, func(t *testing.T) {
			svc := newConstrainedService(t)

			_, stored := createConstrained(t, svc, templateID, []coreobjective.Constraint{claimed})

			if got := onlyConstraint(t, stored.Constraints, "budget"); got != mine {
				t.Errorf("budget is %+v, want it unmarked %+v", got, mine)
			}
		})
	}
}

func TestTheConstraintMarkSurvivesTheStore(t *testing.T) {
	svc := newTestService(t)
	want := []coreobjective.Constraint{
		{ID: "no-merge", Description: "never merge", Hard: true, FromTemplate: true},
		{ID: "budget", Description: "stay under budget"},
	}
	obj := coreobjective.Objective{ID: "obj-marked", Domain: "software", Constraints: want}
	if err := svc.store.SaveObjective(context.Background(), obj); err != nil {
		t.Fatalf("save: %v", err)
	}

	got, err := svc.Get(context.Background(), obj.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !reflect.DeepEqual(got.Constraints, want) {
		t.Errorf("read back %+v, want %+v", got.Constraints, want)
	}
}
