package loop

import (
	"context"
	"reflect"
	"testing"

	"github.com/bsenel/karakuri/internal/core/objective"
)

// EB-021: a review objective declared before its template said its limits is
// told them all the same, because withTemplateConstraints reads the template.

const pullRequestReviewTemplateID = "software.objective.pull_request_review"

func TestAReviewObjectiveStoredWithOnlyNoMergeIsToldItsTemplatesActionLimits(t *testing.T) {
	tmpl := softwareTemplate(t, pullRequestReviewTemplateID)
	noMerge, n := constraintByID(tmpl.Constraints, "no-merge")
	if n != 1 {
		t.Fatalf("the review template holds %d no-merge constraints, want 1", n)
	}
	want, n := constraintByID(tmpl.Constraints, "action-limits")
	if n != 1 {
		t.Fatalf("the review template holds %d action-limits constraints, want 1", n)
	}
	obj := objective.Objective{
		ID:          "obj-review-before-eb-021",
		Title:       "review pull requests",
		Domain:      "software",
		TwinID:      "twin-1",
		Mode:        objective.ModeStanding,
		TemplateID:  pullRequestReviewTemplateID,
		Constraints: []objective.Constraint{noMerge},
	}
	agent := &inputRecorder{replies: reflexionReplies()}
	sc, store := constraintContext(t, obj, agent)

	for call, in := range everyAgentInput(t, sc, agent) {
		if got, n := constraintByID(in.Constraints, "action-limits"); n != 1 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: action-limits is %+v (%d held), the template's is %+v", call, got, n, want)
		}
	}

	stored, err := store.GetObjective(context.Background(), obj.ID)
	if err != nil {
		t.Fatalf("read the objective back: %v", err)
	}
	if !reflect.DeepEqual(stored.Constraints, []objective.Constraint{noMerge}) {
		t.Errorf("the stored objective now holds %v, want only no-merge", constraintIDs(stored.Constraints))
	}
}
