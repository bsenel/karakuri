package software

import (
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/objective"
)

// EB-021: the review template limits software.act.shell_exec to
// reviewShellCommands and refuses reviewRefusedCapabilities, and one action
// outside the limits refuses the whole plan. The planner reads the objective's
// constraints, not its limits, so a constraint has to say them.

// The expectations loop over the two variables the limits are built from, so a
// command or capability added to one has to appear in the sentence too.
func TestPullRequestReviewTemplateTellsThePlannerItsLimits(t *testing.T) {
	byID := map[string][]objective.Constraint{}
	for _, c := range reviewTemplate(t).Constraints {
		byID[c.ID] = append(byID[c.ID], c)
	}
	for _, id := range []string{"no-merge", "prs-without-review"} {
		if len(byID[id]) != 1 {
			t.Errorf("%s holds %d %s constraints, want 1", reviewTemplateID, len(byID[id]), id)
		}
	}
	if n := len(byID["action-limits"]); n != 1 {
		t.Fatalf("%s holds %d action-limits constraints, want 1", reviewTemplateID, n)
	}
	limits := byID["action-limits"][0]
	if !limits.Hard {
		t.Error("action-limits is not a hard constraint")
	}
	desc := limits.Description
	for _, cmd := range reviewShellCommands {
		if !strings.Contains(desc, cmd) {
			t.Errorf("action-limits does not name the admitted command %q:\n%s", cmd, desc)
		}
	}
	for _, id := range reviewRefusedCapabilities {
		if !strings.Contains(desc, string(id)) {
			t.Errorf("action-limits does not name the refused capability %s:\n%s", id, desc)
		}
	}
	if !strings.Contains(desc, "software.act.shell_exec") {
		t.Errorf("action-limits does not name software.act.shell_exec:\n%s", desc)
	}
	// Either spelling of the capability satisfies the phrases below.
	said := strings.ReplaceAll(strings.ToLower(desc), "software.act.shell_exec", "shell_exec")
	for _, want := range []string{
		"exactly",
		"refuses the whole plan",
		"query to the forge",
		"not a shell_exec command",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("action-limits does not say %q:\n%s", want, desc)
		}
	}
}

// Telling the planner changes no limit. TestPullRequestReviewShellCannotPushOrMerge
// and TestPullRequestReviewRefusesAnyPush already refuse pushing commands and
// capabilities; this adds a forge query, a push chained onto an admitted
// command, and that each admitted command still passes.
func TestPullRequestReviewShellLimitsAdmitOnlyTheListedCommands(t *testing.T) {
	bounds := reviewBounds(t)
	refused := func(cmd string) bool {
		a := reviewAction("software.act.shell_exec", map[string]any{"cmd": cmd, "workdir": "."})
		return decideReview(bounds, a).Refuse
	}
	for _, cmd := range []string{"gh pr list", "go test ./... ; git push"} {
		if !refused(cmd) {
			t.Errorf("shell command %q is not refused", cmd)
		}
	}
	for _, cmd := range reviewShellCommands {
		if refused(cmd) {
			t.Errorf("admitted shell command %q is refused", cmd)
		}
	}
}
