package domain

import "github.com/bsenel/karakuri/internal/core/capability"

// RefPlanner is implemented by a pack whose writes can name a line of work, so
// the pass after a cut-off one can read what that line already holds. Which
// writes do, and under which parameters, is the pack's business. ok is false
// for an action that is not such a write; an empty project is the adapter's
// default.
type RefPlanner interface {
	PlannedRef(id capability.CapabilityID, params map[string]any) (project, base, ref string, ok bool)
}

// CutRefNamer is implemented by a pack whose actions can leave a line of work
// half done when a stop cuts them off. CutRefParam is the name of the action
// parameter that holds that line of work; the loop reads it for the stop's
// audit record and knows no name itself.
type CutRefNamer interface {
	CutRefParam() string
}

// PlannedRef asks the registered packs what line of work a planned action
// names.
func (r *Registry) PlannedRef(id capability.CapabilityID, params map[string]any) (project, base, ref string, ok bool) {
	for _, p := range r.List() {
		if planner, is := p.(RefPlanner); is {
			if project, base, ref, ok = planner.PlannedRef(id, params); ok {
				return project, base, ref, true
			}
		}
	}
	return "", "", "", false
}
