package objective

import (
	"fmt"
	"path"
)

// Two standing objectives can share one template and so one stream: the same
// branch prefix, the same environments and the same list of the stream's
// pull requests that cannot be merged. Branches says which of those branches
// one of them answers for, so a pull request another objective owns does not
// block it (an objective that may not touch the pull request can only spend
// its attempts on it and stop).

// ValidateBranchPatterns reports the first pattern path.Match cannot read, or
// an empty one. A pattern that never matches would claim nothing and read
// like a claim, so it is refused when declared rather than ignored later.
func ValidateBranchPatterns(patterns []string) error {
	for _, p := range patterns {
		if p == "" {
			return fmt.Errorf("an empty branch pattern claims nothing")
		}
		if _, err := path.Match(p, ""); err != nil {
			return fmt.Errorf("branch pattern %q: %w", p, err)
		}
	}
	return nil
}

// ClaimsBranch reports whether one of the objective's Branches patterns
// matches branch. In a pattern, * matches within one path segment, as in
// path.Match: "karakuri/phase-47-*" matches "karakuri/phase-47-steps-05-07"
// and not "karakuri/phase-4/x". An objective with no Branches claims none.
func (o Objective) ClaimsBranch(branch string) bool {
	for _, p := range o.Branches {
		// Patterns are validated when declared; one that is not still
		// claims nothing rather than everything.
		if ok, err := path.Match(p, branch); err == nil && ok {
			return true
		}
	}
	return false
}

// AnswersForBranch reports whether the objective answers for branch, given the
// other standing objectives: the branches it claims when it claims any, and
// otherwise every branch no other objective claims. The second rule keeps an
// objective that declares nothing working as it did before Branches existed,
// and lets a narrower stream take its branches out of a wider one's view by
// declaring them on itself alone.
func (o Objective) AnswersForBranch(branch string, others []Objective) bool {
	if len(o.Branches) > 0 {
		return o.ClaimsBranch(branch)
	}
	for _, other := range others {
		if other.ID != o.ID && other.ClaimsBranch(branch) {
			return false
		}
	}
	return true
}
