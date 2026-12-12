package reconcile

import (
	"context"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/objective"
)

// The loop's result says whether the run read third-party text; the pass's
// outcome carries that on to whoever reads the pass back (Phase 46 step 2).
func TestOutcomeCarriesTheLoopsReadThirdPartyMark(t *testing.T) {
	for _, mark := range []bool{true, false} {
		name := "unmarked"
		if mark {
			name = "marked"
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, Config{})
			f.use(t, map[string]string{"git": "aaa"})
			obj := f.declare(t, objective.Objective{Cadence: &objective.Cadence{Every: "1h"}})
			f.loops.readThirdParty = mark

			f.clock = f.clock.Add(time.Hour)
			f.pass(t, obj.ID, "")

			outcomes, err := f.store.ListReconcileOutcomes(context.Background(), obj.ID, 10)
			if err != nil {
				t.Fatalf("list outcomes: %v", err)
			}
			if len(outcomes) == 0 || outcomes[0].LoopID == "" {
				t.Fatalf("no pass ran a loop: outcomes = %+v", outcomes)
			}
			if got := outcomes[0].ReadThirdParty; got != mark {
				t.Errorf("outcome read_third_party = %v, want %v", got, mark)
			}
		})
	}
}
