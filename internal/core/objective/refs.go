package objective

import (
	"fmt"
	"path"
)

// Two standing objectives can share one template and so one stream: the same
// ref prefix, the same environments and the same list of the stream's refs
// whose proposal cannot be merged. Refs says which of those refs one of them
// answers for, so a proposal another objective owns does not block it (an
// objective that may not touch that proposal can only spend its attempts on
// it and stop).

// ValidateRefPatterns reports the first pattern path.Match cannot read, or an
// empty one. A pattern that never matches would claim nothing and read like a
// claim, so it is refused when declared rather than ignored later.
func ValidateRefPatterns(patterns []string) error {
	for _, p := range patterns {
		if p == "" {
			return fmt.Errorf("an empty ref pattern claims nothing")
		}
		if _, err := path.Match(p, ""); err != nil {
			return fmt.Errorf("ref pattern %q: %w", p, err)
		}
	}
	return nil
}

// ClaimsRef reports whether one of the objective's Refs patterns matches ref.
// In a pattern, * matches within one path segment, as in path.Match:
// "karakuri/phase-47-*" matches "karakuri/phase-47-steps-05-07" and not
// "karakuri/phase-4/x". An objective with no Refs claims none.
func (o Objective) ClaimsRef(ref string) bool {
	for _, p := range o.Refs {
		// Patterns are validated when declared; one that is not still
		// claims nothing rather than everything.
		if ok, err := path.Match(p, ref); err == nil && ok {
			return true
		}
	}
	return false
}

// AnswersForRef reports whether the objective answers for ref, given the other
// standing objectives: the refs it claims when it claims any, and otherwise
// every ref no other objective claims. The second rule keeps an objective that
// declares nothing working as it did before Refs existed, and lets a narrower
// stream take its refs out of a wider one's view by declaring them on itself
// alone.
func (o Objective) AnswersForRef(ref string, others []Objective) bool {
	if len(o.Refs) > 0 {
		return o.ClaimsRef(ref)
	}
	for _, other := range others {
		if other.ID != o.ID && other.ClaimsRef(ref) {
			return false
		}
	}
	return true
}
