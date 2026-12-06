package software

import (
	"strings"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
)

var _ domain.RefPlanner = (*Pack)(nil)

// PlannedRef implements domain.RefPlanner.
func (p *Pack) PlannedRef(id capability.CapabilityID, params map[string]any) (repo, base, branch string, ok bool) {
	return PlannedRef(id, params)
}

// PlannedRef reads the branch a write ("act") action names: params.branch, its
// base params.base_branch or main, and params.repo. Reads (verify, observe) may
// name other branches and do not count.
func PlannedRef(id capability.CapabilityID, params map[string]any) (repo, base, branch string, ok bool) {
	if !strings.Contains(string(id), ".act.") {
		return "", "", "", false
	}
	branch, _ = params["branch"].(string)
	if branch == "" {
		return "", "", "", false
	}
	base, _ = params["base_branch"].(string)
	if base == "" {
		base = "main"
	}
	repo, _ = params["repo"].(string)
	return repo, base, branch, true
}
