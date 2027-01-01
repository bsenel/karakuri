package software

import (
	"slices"
	"testing"

	"github.com/bsenel/karakuri/internal/core/capability"
)

// EB-029: the review template declares how much one pass may do, so that a
// pass that did all of it reads as progress and not as one that did nothing.
func TestTheReviewTemplateDeclaresItsAllowancePerPass(t *testing.T) {
	a := pullRequestReviewTemplate().PassAllowance
	if a == nil {
		t.Fatal("the review template declares no allowance per pass")
	}
	if a.Verifier != CapPRsReviewed {
		t.Errorf("verifier = %q, want %q", a.Verifier, CapPRsReviewed)
	}
	// The two actions that post a review, and no other.
	want := []capability.CapabilityID{CapJudgeDiff, CapPostReview}
	got := slices.Clone(a.Capabilities)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("capabilities = %v, want %v", got, want)
	}
	// The three reviews a pass of EB-029's stream may post.
	if a.Limit != 3 {
		t.Errorf("limit = %d, want 3", a.Limit)
	}
}

// Control: a stream that reviews nothing declares nothing.
func TestTheOtherStreamsDeclareNoAllowance(t *testing.T) {
	for _, tmpl := range streamTemplates() {
		if tmpl.PassAllowance != nil {
			t.Errorf("%s declares an allowance", tmpl.ID)
		}
	}
}
