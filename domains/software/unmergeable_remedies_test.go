package software

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// EB-017: a pull request cannot merge for one of three reasons, and each has
// its own instruction. The constraint, the observation line and the
// unmergeable_pr remedy are rendered into the same prompt, so for each reason
// the three must give the same one.

// reasonMarkers are how the remedy text names each reason, so that the planner
// can match its case to the reason on the observation line.
var reasonMarkers = []string{"conflicts with main", "check failed", "no check reported"}

// remedyCase is the part of remedy that speaks of marker: from each mention of
// it up to the next mention of another reason. "" when marker is not named.
func remedyCase(remedy, marker string) string {
	type mention struct {
		at     int
		marker string
	}
	var mentions []mention
	for _, m := range reasonMarkers {
		for from := 0; ; {
			i := strings.Index(remedy[from:], m)
			if i < 0 {
				break
			}
			mentions = append(mentions, mention{from + i, m})
			from += i + len(m)
		}
	}
	slices.SortFunc(mentions, func(a, b mention) int { return a.at - b.at })
	var parts []string
	for i, m := range mentions {
		if m.marker != marker {
			continue
		}
		end := len(remedy)
		for _, next := range mentions[i+1:] {
			if next.marker != marker {
				end = next.at
				break
			}
		}
		parts = append(parts, remedy[m.at:end])
	}
	return strings.Join(parts, " ")
}

func requirePhrases(t *testing.T, where, text string, phrases ...string) {
	t.Helper()
	lower := strings.ToLower(text)
	for _, p := range phrases {
		if !strings.Contains(lower, p) {
			t.Errorf("%s does not say %q: %q", where, p, text)
		}
	}
}

func TestOneInstructionPerUnmergeableReason(t *testing.T) {
	const (
		branch = "karakuri/ux-2026-12-27"
		sha    = "sha460"
	)
	cases := []struct {
		name string
		// The forge's answers that produce the reason.
		mergeState string
		checks     []versioncontrol.CheckRun
		marker     string
		// Short phrases each of the three texts must hold.
		constraint, line, remedy []string
		// lineNever are instructions the line must not give.
		lineNever []string
	}{
		{
			name:       "conflicts with main",
			mergeState: "conflicting",
			checks:     greenCheck(sha),
			marker:     "conflicts with main",
			constraint: []string{"conflicts with main", "merge main into the branch", "keeping both sides", "never rebase", "never force-push"},
			line:       []string{"repair it before any other work"},
			remedy:     []string{"merge main into the branch", "keeping both sides"},
		},
		{
			name:       "check failed",
			mergeState: "clean",
			checks: []versioncontrol.CheckRun{
				{ID: 1, Name: "go test", HeadSHA: sha, Status: "completed", Conclusion: "failure"},
			},
			marker:     "check failed",
			constraint: []string{"failed check", "reported as a blocker"},
			line:       []string{"check failed: go test", "report", "blocker"},
			remedy:     []string{"report", "job", "first error line", "log", "head", "do not merge main"},
			lineNever:  []string{"repair", "merge main"},
		},
		{
			name:       "no check reported",
			mergeState: "clean",
			marker:     "no check reported",
			constraint: []string{"checks still missing after a clean merge", "reported as a blocker"},
			line:       []string{"merge main", "once", "report", "still missing"},
			remedy:     []string{"merge main", "once", "report", "still missing"},
			lineNever:  []string{"repair it before any other work"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forge := &unmergeableForge{
				branchForge: branchForge{vcStub: vcStub{prs: []versioncontrol.PRSummary{openPR(460, branch, sha, time.Hour)}}},
				mergeStates: map[string]string{"460": tc.mergeState},
				checks:      map[string][]versioncontrol.CheckRun{sha: tc.checks},
			}
			line, ok := lineNaming(unmergeableLines(t, observeUnmergeable(forge)), branch, tc.marker)
			if !ok {
				t.Fatalf("no planner line names %s and %q", branch, tc.marker)
			}

			requirePhrases(t, "the constraint", unmergeablePRsConstraint.Description, tc.constraint...)

			requirePhrases(t, "the observation line", line, tc.line...)
			// A line may forbid what it must not ask for.
			asked := strings.ToLower(line)
			for _, negated := range []string{"do not repair", "no repair", "do not merge main"} {
				asked = strings.ReplaceAll(asked, negated, "")
			}
			for _, never := range tc.lineNever {
				if strings.Contains(asked, never) {
					t.Errorf("the observation line asks to %q: %q", never, line)
				}
			}

			remedy := streamTemplate(t, roadmapDeliveryTemplateID).BlockerRemedies["unmergeable_pr"]
			part := remedyCase(remedy, tc.marker)
			// The conflict is the remedy's original case, so a text that names no
			// reason at all still reads as its instruction.
			if part == "" && tc.marker == "conflicts with main" {
				part = remedy
			}
			if part == "" {
				t.Fatalf("the remedy has no case for %q: %q", tc.marker, remedy)
			}
			requirePhrases(t, "the remedy's case", part, tc.remedy...)
			// These hold for every case, wherever in the text they stand.
			requirePhrases(t, "the remedy", remedy, "never rebase", "force-push")
		})
	}
}
