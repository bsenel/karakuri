package loop

// Phase 40 step 14d, the loop's half: the planner is told what the stream set
// aside and not to plan for it. The loop only shows what the request holds
// (AGENTS.md rule 8). With nothing set aside the prompt is the one it has
// always been.

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	coreloop "github.com/bsenel/karakuri/internal/core/loop"
)

var asideAt = time.Date(2026, 3, 4, 13, 0, 0, 0, time.UTC)

func aside(kind, subject string) coreloop.SetAside {
	return coreloop.SetAside{Kind: kind, Subject: subject, At: asideAt}
}

// promptWith is the planner's prompt for a request with this blocker briefed
// and these set aside.
func promptWith(t *testing.T, unblock *coreloop.Unblock, set []coreloop.SetAside) string {
	t.Helper()
	return stampedAt.ReplaceAllString(firstPrompt(t, func(r *coreloop.Request) {
		r.Unblock = unblock
		r.SetAside = set
	}), "")
}

// The objective in the prompt is stamped when its fixture is made.
var stampedAt = regexp.MustCompile(`"(created|updated)_at":"[^"]*"`)

// addedLines are the lines with holds and base does not, where with is base
// with one block of lines put in. It fails when anything else differs.
func addedLines(t *testing.T, base, with string) []string {
	t.Helper()
	b, w := strings.Split(base, "\n"), strings.Split(with, "\n")
	head := 0
	for head < len(b) && head < len(w) && b[head] == w[head] {
		head++
	}
	tail := 0
	for tail < len(b)-head && tail < len(w)-head && b[len(b)-1-tail] == w[len(w)-1-tail] {
		tail++
	}
	if head+tail != len(b) {
		t.Fatalf("the prompt changed other than by an added block: %q", b[head:len(b)-tail])
	}
	added := w[head : len(w)-tail]
	if len(added) == 0 {
		t.Fatal("the prompt carries no notice of what is set aside")
	}
	return added
}

// notice is what setting these aside adds to the prompt.
func notice(t *testing.T, set ...coreloop.SetAside) []string {
	t.Helper()
	return addedLines(t, promptWith(t, nil, nil), promptWith(t, nil, set))
}

func linesNaming(lines []string, subject string) []string {
	var out []string
	for _, l := range lines {
		if strings.Contains(l, subject) {
			out = append(out, l)
		}
	}
	return out
}

func requireSaid(t *testing.T, lines []string, phrases ...string) {
	t.Helper()
	text := strings.ToLower(strings.Join(lines, " "))
	for _, p := range phrases {
		if !strings.Contains(text, p) {
			t.Errorf("the notice does not say %q: %q", p, text)
		}
	}
}

func TestThePlannerIsToldWhatIsSetAsideAndNotToPlanForIt(t *testing.T) {
	const first, second = "karakuri/phase-90-a", "karakuri/phase-90-b"
	got := notice(t, aside("unmergeable_pr", first), aside("unmergeable_pr", second))

	for _, subject := range []string{first, second} {
		lines := linesNaming(got, subject)
		if len(lines) != 1 || !strings.Contains(lines[0], "unmergeable_pr") {
			t.Errorf("lines naming %s = %q, want one, with its kind", subject, lines)
		}
	}
	if slices.Equal(linesNaming(got, first), linesNaming(got, second)) {
		t.Error("both subjects are on one line, want one line each")
	}
	requireSaid(t, got,
		"set aside", "handed over", "attempts",
		"no action", "repair",
		"takes the place", "this subject only",
		"next independent item",
		"no limit", "test", "check", "review", "lifted")
	// internal/feature names no domain.
	text := strings.ToLower(strings.Join(got, " "))
	for _, banned := range []string{"pull request", "branch"} {
		if strings.Contains(text, banned) {
			t.Errorf("the notice says %q: %q", banned, text)
		}
	}
}

func TestASubjectSetAsideForTwoKindsHasOneLine(t *testing.T) {
	const subject = "karakuri/phase-90-a"
	got := notice(t, aside("unmergeable_pr", subject), aside("pushed_refs_violation", subject))
	lines := linesNaming(got, subject)
	if len(lines) != 1 {
		t.Fatalf("lines naming %s = %q, want one", subject, lines)
	}
	for _, kind := range []string{"unmergeable_pr", "pushed_refs_violation"} {
		if !strings.Contains(lines[0], kind) {
			t.Errorf("the line does not name %s: %q", kind, lines[0])
		}
	}
}

// A criterion set aside is not a criterion dropped.
func TestACriterionSetAsideStillHasToBeMetByNewWork(t *testing.T) {
	got := notice(t, aside("verify_failed", "tests-pass"))
	if len(linesNaming(got, "tests-pass")) != 1 {
		t.Errorf("the notice does not name tests-pass on one line: %q", got)
	}
	requireSaid(t, got, "new work", "still has to meet")
}

func TestTheNoticeDoesNotDependOnTheOrderOfTheList(t *testing.T) {
	set := []coreloop.SetAside{
		aside("verify_failed", "style-clean"),
		aside("unmergeable_pr", "karakuri/phase-90-b"),
		aside("unmergeable_pr", "karakuri/phase-90-a"),
	}
	reversed := slices.Clone(set)
	slices.Reverse(reversed)
	one, two := promptWith(t, nil, set), promptWith(t, nil, reversed)
	if !strings.Contains(one, "karakuri/phase-90-a") {
		t.Fatal("the prompt carries no notice of what is set aside")
	}
	if one != two {
		t.Errorf("the same state gave two prompts:\n%s\n---\n%s", one, two)
	}
}

func TestWithNothingSetAsideThePromptIsUnchanged(t *testing.T) {
	base := promptWith(t, nil, nil)
	if got := promptWith(t, nil, []coreloop.SetAside{}); got != base {
		t.Errorf("an empty list changed the prompt:\n%s", got)
	}
	if strings.Contains(strings.ToLower(base), "set aside") {
		t.Errorf("a pass with nothing set aside was told of it:\n%s", base)
	}
}

func TestTheBriefedBlockerAndTheSetAsideOneAreBothShown(t *testing.T) {
	const briefed, setAside = "style-clean", "karakuri/phase-90-a"
	unblock := &coreloop.Unblock{Kind: "verify_failed", Subject: briefed, Count: 2}
	base := promptWith(t, unblock, nil)
	got := addedLines(t, base, promptWith(t, unblock, []coreloop.SetAside{aside("unmergeable_pr", setAside)}))

	if !strings.Contains(base, "This stream is blocked: verify_failed on "+briefed) {
		t.Errorf("the briefed blocker is not shown:\n%s", base)
	}
	if strings.Contains(base, setAside) {
		t.Errorf("the notice of the briefed blocker names the set-aside subject %s", setAside)
	}
	if len(linesNaming(got, setAside)) != 1 {
		t.Errorf("the notice does not name %s on one line: %q", setAside, got)
	}
	if lines := linesNaming(got, briefed); len(lines) != 0 {
		t.Errorf("the set-aside notice names the briefed subject: %q", lines)
	}
}
