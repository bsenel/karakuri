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

			remedy := streamTemplate(t, uxImprovementTemplateID).BlockerRemedies["unmergeable_pr"]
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

// The owner's decision of 2027-01-01: the delivery stream repairs a failed
// check on its own pull requests; every other stream still only reports it.
// As above, the constraint, the line and the remedy must say the same.
func TestOnlyDeliveryIsToldToRepairAFailedCheck(t *testing.T) {
	const sha = "sha461"
	streams := []struct {
		template, branch string
		repairs          bool
	}{
		{roadmapDeliveryTemplateID, "karakuri/phase-54-model-call-records", true},
		{roadmapDeliveryTemplateID, "karakuri/eb-020-handover-audit-evidence", true},
		{uxImprovementTemplateID, "karakuri/ux-2026-12-27", false},
		{engineeringBacklogTemplateID, "karakuri/tech-backlog-2026-12-27", false},
		{marketDiscoveryTemplateID, "karakuri/discovery-2026-12-27", false},
	}
	for _, s := range streams {
		t.Run(s.branch, func(t *testing.T) {
			forge := &unmergeableForge{
				branchForge: branchForge{vcStub: vcStub{prs: []versioncontrol.PRSummary{openPR(461, s.branch, sha, time.Hour)}}},
				mergeStates: map[string]string{"461": "clean"},
				checks: map[string][]versioncontrol.CheckRun{sha: {
					{ID: 1, Name: "lint", HeadSHA: sha, Status: "completed", Conclusion: "failure"},
				}},
			}
			line, ok := lineNaming(unmergeableLines(t, observeUnmergeable(forge)), s.branch, "check failed")
			if !ok {
				t.Fatalf("no planner line names %s and its failed check", s.branch)
			}
			tpl := streamTemplate(t, s.template)
			var rule string
			for _, c := range tpl.Constraints {
				if c.ID == unmergeablePRsConstraint.ID {
					rule += c.Description
				}
			}
			remedy := remedyCase(tpl.BlockerRemedies["unmergeable_pr"], "check failed")
			texts := map[string]string{"the constraint": rule, "the observation line": line, "the remedy's case": remedy}

			const repair = "fix the cause on that branch"
			for where, text := range texts {
				if got := strings.Contains(strings.ToLower(text), repair); got != s.repairs {
					t.Errorf("%s says %q: %v, want %v: %q", where, repair, got, s.repairs, text)
				}
			}
			if !s.repairs {
				return
			}
			for _, where := range []string{"the constraint", "the remedy's case"} {
				requirePhrases(t, where, texts[where],
					"log",
					"never skip, delete or weaken a test or a check",
					"inherited from an earlier group's branch",
					"a cause that is not on the stream's own branches",
					"report")
			}
		})
	}
}

// Phase 40 step 14d: the line can call a failed check main's own, so every
// stream's constraint and remedy, in the same prompt, say it is not repaired
// on the branch. Only the delivery stream's refs are handed over; every other
// stream is told to report it to the owner.
func TestTheConstraintAndTheRemedyExceptMainsDefect(t *testing.T) {
	for _, s := range []struct {
		template, branch string
		handsOver        bool
	}{
		{roadmapDeliveryTemplateID, "karakuri/phase-54-model-call-records", true},
		{uxImprovementTemplateID, "karakuri/ux-2026-12-27", false},
		{engineeringBacklogTemplateID, "karakuri/tech-backlog-2026-12-27", false},
		{marketDiscoveryTemplateID, "karakuri/discovery-2026-12-27", false},
	} {
		t.Run(s.template, func(t *testing.T) {
			forge := newMainForge(mainRun(1, mainCheck, mainSHA, "failure"))
			forge.addPR(502, s.branch, map[string]string{mainCheck: "failure"})
			tpl := streamTemplate(t, s.template)
			var rule string
			for _, c := range tpl.Constraints {
				if c.ID == unmergeablePRsConstraint.ID {
					rule += c.Description
				}
			}
			for where, text := range map[string]string{
				"the observation line": lineFor(t, observeMain(forge), s.branch),
				"the constraint":       rule,
				"the remedy's case":    remedyCase(tpl.BlockerRemedies["unmergeable_pr"], "check failed"),
			} {
				part := mainDefectPart(t, where, text)
				requirePhrases(t, where, part, "not repair", "merge", "job's name")
				if got := strings.Contains(part, "handed over"); got != s.handsOver {
					t.Errorf("%s says handed over: %v, want %v: %q", where, got, s.handsOver, part)
				}
				if got := strings.Contains(part, "report it to the owner as a blocker"); got == s.handsOver {
					t.Errorf("%s says to report to the owner: %v, want %v: %q", where, got, !s.handsOver, part)
				}
			}
		})
	}
}

// mainDefectPart is what text says of main's defect: from the first "main's" to
// the job's name that closes it.
func mainDefectPart(t *testing.T, where, text string) string {
	t.Helper()
	const closing = "job's name"
	lower := strings.ToLower(text)
	i := strings.Index(lower, "main's")
	if i < 0 {
		t.Fatalf("%s says nothing of main's defect: %q", where, text)
	}
	j := strings.Index(lower[i:], closing)
	if j < 0 {
		t.Fatalf("%s does not name the job: %q", where, text)
	}
	return lower[i : i+j+len(closing)]
}
