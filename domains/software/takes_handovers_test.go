package software

import "testing"

// Phase 40 step 14d, rule 2, "Handed over at once": the stream that files what
// the others hand over is engineering_backlog, and only its template says so.
func TestOnlyTheBacklogStreamTakesHandovers(t *testing.T) {
	declared := 0
	for _, tpl := range New().ObjectiveTemplates() {
		want := tpl.ID == engineeringBacklogTemplateID
		if want {
			declared++
		}
		if tpl.TakesHandovers != want {
			t.Errorf("%s: TakesHandovers = %t, want %t", tpl.ID, tpl.TakesHandovers, want)
		}
	}
	if declared != 1 {
		t.Errorf("the pack returns %s %d times, want 1", engineeringBacklogTemplateID, declared)
	}
}
