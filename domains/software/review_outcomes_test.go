package software

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

// EB-018, corrections to the reviewer pass: what the planner is told is enough
// to post a review, a run that did not finish is not a failure of the change,
// each package has its own limit, and a nested module is tested as one.

// unreviewedForge is a fakeForge that has no review on any pull request.
type unreviewedForge struct{ *fakeForge }

func (unreviewedForge) ReviewedCommits(context.Context, string, string) ([]string, error) {
	return nil, nil
}

// The planner is given only the observation's lines, so a line alone has to
// carry what software.act.post_review needs: the branch and the full head.
func TestPRsWithoutReviewLineCarriesWhatPostReviewNeeds(t *testing.T) {
	const head = "0123456789abcdef0123456789abcdef01234567"
	pr := draftPR("body")
	pr.Draft, pr.HeadSHA = false, head
	forge := &fakeForge{prs: []versioncontrol.PRSummary{pr}}

	state := map[string]any{}
	observePRsWithoutReview(context.Background(), unreviewedForge{forge}, "acme/widgets", forge.prs, state)
	lines := prReviewLines(t, state)
	if len(lines) != 1 {
		t.Fatalf("prs_without_review_lines = %q, want one line", lines)
	}

	gotHead := regexp.MustCompile(`\b[0-9a-f]{40}\b`).FindString(lines[0])
	gotBranch := strings.TrimRight(regexp.MustCompile("karakuri/[A-Za-z0-9._/-]+").FindString(lines[0]), ".")
	if gotHead == "" || gotBranch == "" {
		t.Fatalf("the line gives branch %q and full head %q, want both: %q", gotBranch, gotHead, lines[0])
	}

	res := actPostReview(t, forge, map[string]any{"branch": gotBranch, "head_sha": gotHead, "body": reviewBody})
	if !res.Success || len(forge.reviews) != 1 || forge.reviews[0].commitID != head {
		t.Errorf("Success = %v (error %q), reviews = %+v, want one on %s from the line's branch and head",
			res.Success, res.Error, forge.reviews, head)
	}
}

const (
	hangTestCmd = "go test -count=1 ./hang"
	// shortTestLimit leaves a small fixture package ample time once built.
	shortTestLimit = 10 * time.Second
)

// hangChange is a package whose test outlives any limit used here.
var hangChange = map[string]string{
	"hang/h.go": "package hang\n",
	"hang/h_test.go": "package hang\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\n" +
		"func TestHang(t *testing.T) { time.Sleep(2 * time.Minute) }\n",
}

var notFinished = regexp.MustCompile(`(?i)not finish`)

// warmBuildCache builds the fixture's tests so that compiling does not count
// against a shortened limit.
func warmBuildCache(p runsPR) {
	warm := exec.Command("go", "test", "-count=1", "-run", "^$", "./...")
	warm.Dir = p.tree
	// lib may be broken on purpose; only the build cache is wanted.
	_, _ = warm.CombinedOutput()
}

// shortenTotalLimit shortens the limit the runs of one review share.
func shortenTotalLimit(t *testing.T, p runsPR) {
	t.Helper()
	warmBuildCache(p)
	was := reviewTotalTimeout
	reviewTotalTimeout = shortTestLimit
	t.Cleanup(func() { reviewTotalTimeout = was })
}

// shortenTestLimit shortens the limit of one test run.
func shortenTestLimit(t *testing.T, p runsPR) {
	t.Helper()
	warmBuildCache(p)
	was := reviewTestTimeout
	reviewTestTimeout = shortTestLimit
	t.Cleanup(func() { reviewTestTimeout = was })
}

// lineWith says whether one line of body holds cmd and matches re.
func lineWith(body, cmd string, re *regexp.Regexp) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, "`"+cmd+"`") && re.MatchString(line) {
			return true
		}
	}
	return false
}

var saysFailed = regexp.MustCompile(`(?i)not ready to merge|failed`)

// A run that hit its limit showed nothing about the change: the review names it
// as not finished, and neither as failed nor as passed.
func TestPostReviewComposedReviewOfARunThatTimesOut(t *testing.T) {
	p := newRunsPR(t, hangChange)
	shortenTestLimit(t, p)
	body := p.posted(t, p.post(t, ""))

	if !lineWith(body, hangTestCmd, notFinished) {
		t.Errorf("the review does not name %q as not finished:\n%s", hangTestCmd, body)
	}
	if lineWith(body, hangTestCmd, saysFailed) {
		t.Errorf("the review lists %q, which did not finish, as a failure of the change:\n%s", hangTestCmd, body)
	}
	lower := strings.ToLower(body)
	if strings.Contains(lower, "runs passed") || strings.Contains(lower, "ready to merge") {
		t.Errorf("the review reads an unfinished run as passed, or gives a merge verdict:\n%s", body)
	}
}

// A given body is held to an unfinished run as to a failed one: it has to name
// the command and cannot say the change is ready.
func TestPostReviewHoldsAGivenBodyToARunThatTimesOut(t *testing.T) {
	named := "`" + hangTestCmd + "` did not finish for hang/h.go."
	for _, tc := range []struct {
		name, body string
		posted     bool
	}{
		{"names it", givenReview(named), true},
		{"leaves it out", givenReview("hang/h.go looks fine."), false},
		{"says ready", givenReview(named + " Ready to merge."), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newRunsPR(t, hangChange)
			shortenTestLimit(t, p)
			res := p.post(t, tc.body)
			if !tc.posted {
				p.refused(t, res)
				return
			}
			appended, _ := strings.CutPrefix(p.posted(t, res), tc.body)
			if !lineWith(appended, hangTestCmd, notFinished) {
				t.Errorf("the appended runs do not name %q as not finished:\n%s", hangTestCmd, appended)
			}
		})
	}
}

// Each changed package is tested on its own limit, so one that times out hides
// neither the pass nor the failure of another.
func TestPostReviewGivesEachPackageItsOwnLimit(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		lib        map[string]string
		failed     bool
	}{
		{"the other passes", "0", libChange, false},
		{"the other fails", "1", brokenLib, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			change := map[string]string{"lib/lib.go": tc.lib["lib/lib.go"]}
			for name, content := range hangChange {
				change[name] = content
			}
			p := newRunsPR(t, change)
			shortenTestLimit(t, p)
			body := p.posted(t, p.post(t, ""))

			if !exitedWith(body, libTestCmd, tc.code) {
				t.Errorf("the review does not give %q as exited %s:\n%s", libTestCmd, tc.code, body)
			}
			if !lineWith(body, hangTestCmd, notFinished) {
				t.Errorf("the review does not name %q as not finished:\n%s", hangTestCmd, body)
			}
			if got := lineWith(body, libTestCmd, saysFailed); got != tc.failed {
				t.Errorf("%q listed as a failure = %v, want %v:\n%s", libTestCmd, got, tc.failed, body)
			}
		})
	}
}

// The runs of one review share a limit, so that the review is posted before the
// gateway gives the call up. A package the limit leaves no time for is not
// started, and the review names it as not finished.
func TestPostReviewStopsStartingPackagesAtTheTotalLimit(t *testing.T) {
	const lastTestCmd = "go test -count=1 ./zed"
	change := map[string]string{"lib/lib.go": libChange["lib/lib.go"], "zed/z.go": "package zed\n"}
	for name, content := range hangChange {
		change[name] = content
	}
	p := newRunsPR(t, change)
	shortenTotalLimit(t, p)
	body := p.posted(t, p.post(t, ""))

	for _, cmd := range []string{hangTestCmd, libTestCmd, lastTestCmd} {
		if !lineWith(body, cmd, notFinished) {
			t.Errorf("the review does not name %q as not finished:\n%s", cmd, body)
		}
		if lineWith(body, cmd, saysFailed) {
			t.Errorf("the review lists %q, which did not finish, as a failure of the change:\n%s", cmd, body)
		}
	}
	for _, run := range p.goRuns(t) {
		if run == "test -count=1 ./lib" || run == "test -count=1 ./zed" {
			t.Errorf("ran %q after the total limit was spent", run)
		}
	}
	lower := strings.ToLower(body)
	if strings.Contains(lower, "runs passed") || strings.Contains(lower, "ready to merge") {
		t.Errorf("the review reads an unfinished run as passed, or gives a merge verdict:\n%s", body)
	}
}

// A directory with its own go.mod is not part of the root module, which refuses
// to test it: its tests run from the nearest go.mod directory.
func TestPostReviewTestsANestedModuleFromItsGoMod(t *testing.T) {
	const testHead = "package token\n\nimport \"testing\"\n\n"
	for _, tc := range []struct {
		name, test, want string
		failed           bool
	}{
		{"passing", testHead + "func TestToken(t *testing.T) {}\n", "ok  \tfixtureauth/token", false},
		{"failing", testHead + "func TestToken(t *testing.T) { t.Fatal(\"the token is wrong\") }\n", "the token is wrong", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newRunsPR(t, map[string]string{
				"auth/go.mod":              "module fixtureauth\n\ngo 1.22\n",
				"auth/token/token.go":      "package token\n",
				"auth/token/token_test.go": tc.test,
			})
			body := p.posted(t, p.post(t, ""))

			if !strings.Contains(body, tc.want) {
				t.Errorf("the review does not hold %q, so auth/'s tests did not run:\n%s", tc.want, body)
			}
			if got := strings.Contains(body, "Not ready to merge"); got != tc.failed {
				t.Errorf("'Not ready to merge' = %v, want %v:\n%s", got, tc.failed, body)
			}
		})
	}
}
