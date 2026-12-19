package objective

import "testing"

func TestValidateRefPatterns(t *testing.T) {
	cases := []struct {
		name     string
		patterns []string
		wantErr  bool
	}{
		{"none", nil, false},
		{"glob", []string{"karakuri/phase-47-*"}, false},
		{"exact", []string{"karakuri/eb-010-sqlite"}, false},
		{"empty pattern", []string{"karakuri/phase-47-*", ""}, true},
		{"unreadable pattern", []string{"karakuri/[phase"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := ValidateRefPatterns(c.patterns); (err != nil) != c.wantErr {
				t.Errorf("ValidateRefPatterns(%q) error = %v, want error %v", c.patterns, err, c.wantErr)
			}
		})
	}
}

func TestClaimsRef(t *testing.T) {
	o := Objective{Refs: []string{"karakuri/phase-47-*", "karakuri/eb-010-sqlite"}}
	cases := []struct {
		branch string
		want   bool
	}{
		{"karakuri/phase-47-steps-05-07-release", true},
		{"karakuri/eb-010-sqlite", true},
		{"karakuri/phase-42-mcp", false},
		// * stays within one path segment.
		{"karakuri/phase-47-a/b", false},
		{"", false},
	}
	for _, c := range cases {
		if got := o.ClaimsRef(c.branch); got != c.want {
			t.Errorf("ClaimsRef(%q) = %v, want %v", c.branch, got, c.want)
		}
	}
	if (Objective{}).ClaimsRef("karakuri/phase-47-x") {
		t.Error("an objective with no Refs claims a branch")
	}
	if (Objective{Refs: []string{"karakuri/[phase"}}).ClaimsRef("karakuri/[phase") {
		t.Error("an unreadable pattern claims a branch; it must claim none")
	}
}

func TestAnswersForRef(t *testing.T) {
	wide := Objective{ID: "wide"}
	narrow := Objective{ID: "narrow", Refs: []string{"karakuri/phase-47-*"}}
	others := []Objective{wide, narrow}
	cases := []struct {
		name   string
		obj    Objective
		branch string
		want   bool
	}{
		{"claiming none, branch claimed by another", wide, "karakuri/phase-47-x", false},
		{"claiming none, branch nobody claims", wide, "karakuri/phase-42-x", true},
		{"claiming, own branch", narrow, "karakuri/phase-47-x", true},
		{"claiming, branch nobody claims", narrow, "karakuri/phase-42-x", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.obj.AnswersForRef(c.branch, others); got != c.want {
				t.Errorf("AnswersForRef(%q) = %v, want %v", c.branch, got, c.want)
			}
		})
	}
	// Its own claim, listed among the others, does not take a branch from it.
	self := Objective{ID: "self", Refs: []string{"karakuri/x-*"}}
	if !(Objective{ID: "self"}).AnswersForRef("karakuri/y", []Objective{self}) {
		t.Error("an objective listed among the others was counted as another objective")
	}
}
