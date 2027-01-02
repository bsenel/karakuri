package loop

import (
	"context"
	"reflect"
	"testing"

	"github.com/bsenel/karakuri/internal/core/objective"
)

// EB-026: an objective's constraints are copied from its template when it is
// created, so a template whose text changes afterwards left a running stream
// showing its planner the old rule. A constraint marked FromTemplate is a copy
// and is shown with the template's current one; an unmarked constraint is the
// objective's own text and is kept.

const olderRule = "An older text of this rule: report it, make no repair."

// templateCopy is the delivery template's constraint id as Create copies it
// onto an objective, and the template's own.
func templateCopy(t *testing.T, id string) (marked, current objective.Constraint) {
	t.Helper()
	current, n := constraintByID(softwareTemplate(t, deliveryTemplateID).Constraints, id)
	if n != 1 {
		t.Fatalf("the delivery template holds %d %s constraints, want 1", n, id)
	}
	marked = current
	marked.FromTemplate = true
	return marked, current
}

func deliveryObjective(id string, constraints ...objective.Constraint) objective.Objective {
	return objective.Objective{
		ID:          objective.ObjectiveID(id),
		Title:       "deliver the roadmap",
		Domain:      "software",
		TwinID:      "twin-1",
		Mode:        objective.ModeStanding,
		TemplateID:  deliveryTemplateID,
		Constraints: constraints,
	}
}

// (a) A marked constraint with an older text is shown with the template's
// current one, where the objective holds it, and nothing is written.
func TestAMarkedConstraintIsShownWithTheTemplatesCurrentText(t *testing.T) {
	stale, current := templateCopy(t, "unmergeable-prs")
	stale.Description = olderRule
	noMerge, _ := templateCopy(t, "no-merge")
	// Not the template's order, so the stored position can be told apart.
	obj := deliveryObjective("obj-older-text", stale, noMerge)

	agent := &inputRecorder{replies: reflexionReplies()}
	sc, store := constraintContext(t, obj, agent)

	for call, in := range everyAgentInput(t, sc, agent) {
		got, n := constraintByID(in.Constraints, "unmergeable-prs")
		if n != 1 {
			t.Errorf("%s: %d unmergeable-prs constraints, want exactly 1", call, n)
			continue
		}
		if got.Description != current.Description {
			t.Errorf("%s: unmergeable-prs shows %q, want the template's current %q", call, got.Description, current.Description)
		}
		if in.Constraints[0].ID != "unmergeable-prs" || in.Constraints[1].ID != "no-merge" {
			t.Errorf("%s: constraints %v, want the stored ones first, in their stored positions", call, constraintIDs(in.Constraints))
		}
	}

	want := []objective.Constraint{stale, noMerge}
	if !reflect.DeepEqual(sc.obj.Constraints, want) {
		t.Errorf("the step context's constraints are now %+v, want %+v", sc.obj.Constraints, want)
	}
	stored, err := store.GetObjective(context.Background(), obj.ID)
	if err != nil {
		t.Fatalf("read the objective back: %v", err)
	}
	if !reflect.DeepEqual(stored.Constraints, want) {
		t.Errorf("the stored constraints are now %+v, want the older text and the mark: %+v", stored.Constraints, want)
	}
}

// (b) An unmarked constraint under a template's ID is the objective's own.
func TestAnUnmarkedConstraintKeepsItsOwnText(t *testing.T) {
	mine := objective.Constraint{ID: "unmergeable-prs", Description: "Leave conflicting pull requests to me.", Hard: false}
	obj := deliveryObjective("obj-own-text", mine)

	shown := withTemplateConstraints(softwareRegistry(t), obj)

	got, n := constraintByID(shown.Constraints, "unmergeable-prs")
	if n != 1 || !reflect.DeepEqual(got, mine) {
		t.Errorf("unmergeable-prs is %+v (%d held), want the objective's own %+v", got, n, mine)
	}
}

// (c) A constraint whose ID the template does not declare is shown as stored,
// marked or not, apart from the cleared mark.
func TestAConstraintTheTemplateDoesNotDeclareIsUnchanged(t *testing.T) {
	for name, marked := range map[string]bool{"marked": true, "unmarked": false} {
		t.Run(name, func(t *testing.T) {
			retired := objective.Constraint{
				ID:           "retired-rule",
				Description:  "a rule the template no longer declares",
				Hard:         true,
				Expression:   "retired",
				FromTemplate: marked,
			}
			obj := deliveryObjective("obj-retired", retired)

			shown := withTemplateConstraints(softwareRegistry(t), obj)

			want := retired
			want.FromTemplate = false
			got, n := constraintByID(shown.Constraints, "retired-rule")
			if n != 1 || !reflect.DeepEqual(got, want) {
				t.Errorf("retired-rule is %+v (%d held), want %+v", got, n, want)
			}
			if shown.Constraints[0].ID != "retired-rule" {
				t.Errorf("constraints %v, want the stored one first", constraintIDs(shown.Constraints))
			}
		})
	}
}

// (d) The whole constraint is the template's current one, not only its text.
func TestAMarkedConstraintTakesTheTemplatesCurrentHardAndExpression(t *testing.T) {
	for name, age := range map[string]func(*objective.Constraint){
		"older hard":       func(c *objective.Constraint) { c.Hard = !c.Hard },
		"older expression": func(c *objective.Constraint) { c.Expression = "an_older_expression" },
	} {
		t.Run(name, func(t *testing.T) {
			stale, current := templateCopy(t, "no-merge")
			age(&stale)
			obj := deliveryObjective("obj-older-fields", stale)

			shown := withTemplateConstraints(softwareRegistry(t), obj)

			got, n := constraintByID(shown.Constraints, "no-merge")
			if n != 1 || !reflect.DeepEqual(got, current) {
				t.Errorf("no-merge is %+v (%d held), want the template's current %+v", got, n, current)
			}
		})
	}
}

// (e) The planner is never shown the mark, so an objective whose texts are all
// current is shown exactly the template's constraints.
func TestTheShownConstraintsCarryNoMark(t *testing.T) {
	tmpl := softwareTemplate(t, deliveryTemplateID)
	var copies []objective.Constraint
	for _, c := range tmpl.Constraints {
		c.FromTemplate = true
		copies = append(copies, c)
	}
	obj := deliveryObjective("obj-current-texts", copies...)

	agent := &inputRecorder{replies: reflexionReplies()}
	sc, _ := constraintContext(t, obj, agent)

	for call, in := range everyAgentInput(t, sc, agent) {
		for _, c := range in.Constraints {
			if c.FromTemplate {
				t.Errorf("%s: %s is shown with the mark", call, c.ID)
			}
		}
		if !reflect.DeepEqual(in.Constraints, tmpl.Constraints) {
			t.Errorf("%s: constraints %+v, want the template's own %+v", call, in.Constraints, tmpl.Constraints)
		}
	}
}

// (f) The shown constraints share no storage with the objective's or the
// template's.
func TestEditingTheShownConstraintsChangesNeitherSource(t *testing.T) {
	reg := softwareRegistry(t)
	stale, _ := templateCopy(t, "unmergeable-prs")
	stale.Description = olderRule
	noMerge, _ := templateCopy(t, "no-merge")
	obj := deliveryObjective("obj-edit-shown", stale, noMerge)
	tmpl := softwareTemplate(t, deliveryTemplateID)

	shown := withTemplateConstraints(reg, obj)
	for i := range shown.Constraints {
		shown.Constraints[i].Description = "edited"
	}

	if want := []objective.Constraint{stale, noMerge}; !reflect.DeepEqual(obj.Constraints, want) {
		t.Errorf("the objective's constraints are now %+v, want %+v", obj.Constraints, want)
	}
	again, ok := FindTemplate(reg, deliveryTemplateID)
	if !ok {
		t.Fatalf("the registry holds no %s", deliveryTemplateID)
	}
	if !reflect.DeepEqual(again.Constraints, tmpl.Constraints) {
		t.Errorf("the template's constraints are now %+v", again.Constraints)
	}
}
