package loop

import (
	"context"
	"errors"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/objective"
)

// EB-029: a verifier skipped behind a failed action did not run, and its record
// has to tell that from a verifier that ran and could not be carried out, as
// only the second says the check itself is broken.

// splitEnv fails the write and cannot carry out the verifier.
type splitEnv struct{ provEnv }

func (e *splitEnv) Act(_ context.Context, a environment.Action) (environment.ActionResult, error) {
	if string(a.CapabilityID) == insideCap {
		return environment.ActionResult{}, errors.New("the forge cannot be read")
	}
	return environment.ActionResult{Success: false, Error: "refused"}, nil
}

func TestASkippedVerifierDidNotRunAndAnErroredOneDid(t *testing.T) {
	const envID = "software.env.communication"
	for _, tc := range []struct {
		name       string
		dependsOn  []int
		reason     objective.InconclusiveReason
		settlement objective.Settlement
	}{
		{"skipped behind a failed action", []int{0}, objective.ReasonNotRun, objective.SettledVerifierNeverRan},
		{"ran and could not read", []int{}, objective.ReasonVerifierError, objective.SettledVerifierRan},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sc := outcomeFixture(t, &splitEnv{provEnv{id: envID}})
			sc.obj.SuccessCriteria = []objective.Criterion{{ID: "checked", Verifier: insideCap}}
			p := plan{Confidence: 0.9, Actions: []plannedAction{
				{CapabilityID: outsideCap, EnvID: envID},
				{CapabilityID: insideCap, EnvID: envID, DependsOn: depsOf(tc.dependsOn...)},
			}}

			stepVerify(context.Background(), sc, stepAct(context.Background(), sc, p))

			got := sc.obj.SuccessCriteria[0]
			if got.State != objective.CriterionInconclusive || got.Reason != tc.reason || got.Settlement != tc.settlement {
				t.Errorf("criterion = %s (%s, %s), want inconclusive (%s, %s)",
					got.State, got.Reason, got.Settlement, tc.reason, tc.settlement)
			}
		})
	}
}
