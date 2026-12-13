package loop

import (
	"fmt"
	"regexp"
	"strconv"
)

// parallelGroupsLine is the owner's allowance in an objective's brief: a line
// "parallel_groups: N" with N a whole number (Phase 48 step 5).
var parallelGroupsLine = regexp.MustCompile(`(?m)^\s*parallel_groups:\s*(\d+)\s*$`)

// actionsAtOnce is how many of a plan's actions may run together: the
// deployment's ceiling, lowered to the brief's parallel_groups when the brief
// carries the line. A brief never raises the ceiling.
func actionsAtOnce(brief string, ceiling int) int {
	ceiling = max(ceiling, 1)
	m := parallelGroupsLine.FindStringSubmatch(brief)
	if m == nil {
		return ceiling
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 1
	}
	return min(ceiling, max(n, 1))
}

// parallelGroupsNotice tells the planner how many groups it may plan at once;
// empty unless the brief carries the line, allows more than one, and the
// ceiling is above 1.
func parallelGroupsNotice(brief string, ceiling int) string {
	if !parallelGroupsLine.MatchString(brief) {
		return ""
	}
	n := actionsAtOnce(brief, ceiling)
	if n <= 1 {
		return ""
	}
	return fmt.Sprintf("This objective's brief allows parallel groups: you may plan at most %d groups at once. "+
		"They are the first groups of the owner's order that are independent of each other, "+
		"each on its own branch with depends_on [] and declared paths; plan the rest in a later pass.\n\n", n)
}
