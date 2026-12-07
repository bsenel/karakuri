// Package release_test pins what a release tag publishes (Phase 47 step 6):
// the workflow, the release notes script and the chart's image default.
package release_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const root = "../.."

func readFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatalf("%s is missing or unreadable: %v", rel, err)
	}
	return string(b)
}

type workflow struct {
	On   map[string]any `yaml:"on"`
	Jobs map[string]struct {
		If    string `yaml:"if"`
		Steps []step `yaml:"steps"`
	} `yaml:"jobs"`
	raw string
}

type step struct {
	Name string         `yaml:"name"`
	If   string         `yaml:"if"`
	Uses string         `yaml:"uses"`
	Run  string         `yaml:"run"`
	With map[string]any `yaml:"with"`
}

func loadWorkflow(t *testing.T) workflow {
	t.Helper()
	raw := readFile(t, ".github/workflows/release.yml")
	var w workflow
	if err := yaml.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatalf(".github/workflows/release.yml does not parse: %v", err)
	}
	w.raw = raw
	return w
}

func requireText(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("release.yml is missing %q", want)
		}
	}
}

func TestReleaseWorkflowTriggers(t *testing.T) {
	w := loadWorkflow(t)
	push, ok := w.On["push"].(map[string]any)
	if !ok {
		t.Fatalf("release.yml: on.push is missing")
	}
	tags, _ := push["tags"].([]any)
	found := false
	for _, tag := range tags {
		if tag == "v*.*.*" {
			found = true
		}
	}
	if !found {
		t.Errorf("release.yml: on.push.tags does not contain \"v*.*.*\" (has %v)", tags)
	}
	if _, ok := w.On["workflow_dispatch"]; !ok {
		t.Errorf("release.yml: on.workflow_dispatch is missing")
	}
}

func TestReleaseWorkflowBuildsEveryTarget(t *testing.T) {
	w := loadWorkflow(t)
	requireText(t, w.raw,
		"./cmd/server", "./cmd/krk",
		"linux", "darwin", "amd64", "arm64",
		"CGO_ENABLED=0", "-ldflags",
		"-X github.com/bsenel/karakuri/internal/version.Version=",
		"SHA256SUMS",
	)
}

func TestReleaseWorkflowImage(t *testing.T) {
	w := loadWorkflow(t)
	requireText(t, w.raw, "docker/build-push-action", "linux/amd64", "linux/arm64", "VERSION=")
	if !strings.Contains(w.raw, "ghcr.io/${{ github.repository_owner }}/karakuri") &&
		!strings.Contains(w.raw, "ghcr.io/bsenel/karakuri") {
		t.Errorf("release.yml does not push to ghcr.io/<owner>/karakuri")
	}
	mentionsPrerelease := false
	for name, job := range w.Jobs {
		for _, s := range job.Steps {
			blob, _ := yaml.Marshal(s)
			text := string(blob)
			if strings.Contains(text, "latest") && !strings.Contains(text, "prerelease") {
				t.Errorf("job %s, step %q mentions latest without a condition on the prerelease output", name, s.Name)
			}
			if strings.Contains(text, "prerelease") {
				mentionsPrerelease = true
			}
		}
	}
	if !mentionsPrerelease {
		t.Errorf("release.yml never computes or tests a prerelease output (a tag with '-' must not get latest)")
	}
}

func publishes(s step) bool {
	return strings.HasPrefix(s.Uses, "docker/build-push-action") ||
		strings.HasPrefix(s.Uses, "softprops/action-gh-release") ||
		strings.HasPrefix(s.Uses, "actions/upload-release-asset") ||
		strings.Contains(s.Run, "gh release")
}

func TestReleaseWorkflowPublishesOnlyOnTag(t *testing.T) {
	w := loadWorkflow(t)
	count := 0
	for name, job := range w.Jobs {
		for _, s := range job.Steps {
			if !publishes(s) {
				continue
			}
			count++
			guard := job.If + " " + s.If
			if s.With != nil {
				guard += fmt.Sprint(s.With["push"])
			}
			for _, want := range []string{"github.event_name == 'push'", "refs/tags/"} {
				if !strings.Contains(guard, want) {
					t.Errorf("job %s, publishing step %q is not guarded by %q (a workflow_dispatch run must publish nothing)", name, s.Name, want)
				}
			}
		}
	}
	if count == 0 {
		t.Errorf("release.yml has no publishing step (image push, release creation or asset upload)")
	}
	requireText(t, w.raw, "anchore/sbom-action", "cyclonedx-json")
	hasPrerelease := false
	for _, job := range w.Jobs {
		for _, s := range job.Steps {
			if publishes(s) && !strings.HasPrefix(s.Uses, "docker/") &&
				(strings.Contains(fmt.Sprint(s.With["prerelease"]), "-") || strings.Contains(s.Run, "--prerelease")) {
				hasPrerelease = true
			}
		}
	}
	if !hasPrerelease {
		t.Errorf("the release step does not mark a tag containing '-' as a prerelease")
	}
}

func TestReleaseNotesGroupsConventionalTitles(t *testing.T) {
	script, err := filepath.Abs(filepath.Join(root, "scripts/release_notes.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("scripts/release_notes.sh is missing: %v", err)
	}
	repo := t.TempDir()
	env := []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env = repo, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "chore(repo): init")
	git("tag", "base")
	for _, subject := range []string{
		"feat(cli): add x (#1)",
		"fix(api)!: y (#2)",
		"perf(loop): z",
		"docs(roadmap): w",
		"not conventional",
		"feat(web): second feature",
	} {
		git("commit", "-q", "--allow-empty", "-m", subject)
	}
	git("tag", "head")

	run := func(from, to string) string {
		t.Helper()
		// #nosec G204 -- the test runs a fixed script on a temporary repository
		cmd := exec.Command("sh", script, from, to)
		cmd.Dir, cmd.Env = repo, env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("release_notes.sh %q %q: %v\n%s", from, to, err, out)
		}
		return string(out)
	}

	// Commits are listed oldest first within a heading.
	want := "## Features\n\n- feat(cli): add x (#1)\n- feat(web): second feature\n\n" +
		"## Fixes\n\n- fix(api)!: y (#2)\n\n" +
		"## Performance\n\n- perf(loop): z\n\n" +
		"## Other changes\n\n- docs(roadmap): w\n- not conventional\n"
	if got := run("base", "head"); got != want {
		t.Errorf("notes for base..head:\n got: %q\nwant: %q", got, want)
	}

	wantAll := strings.Replace(want, "- docs(roadmap): w\n", "- chore(repo): init\n- docs(roadmap): w\n", 1)
	// The init commit is the oldest, so it leads the "Other changes" list.
	if got := run("", "head"); got != wantAll {
		t.Errorf("notes for an empty from-ref:\n got: %q\nwant: %q", got, wantAll)
	}
}

func TestChartImageFollowsAppVersion(t *testing.T) {
	var values struct {
		Image struct {
			Repository string `yaml:"repository"`
			Tag        string `yaml:"tag"`
		} `yaml:"image"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, "deploy/values.yaml")), &values); err != nil {
		t.Fatalf("deploy/values.yaml does not parse: %v", err)
	}
	if values.Image.Repository != "ghcr.io/bsenel/karakuri" {
		t.Errorf("deploy/values.yaml image.repository = %q, want ghcr.io/bsenel/karakuri", values.Image.Repository)
	}
	if values.Image.Tag != "" {
		t.Errorf("deploy/values.yaml image.tag = %q, want empty so the chart's appVersion is used", values.Image.Tag)
	}
	deployment := readFile(t, "deploy/templates/deployment.yaml")
	if !strings.Contains(deployment, "default .Chart.AppVersion") {
		t.Errorf("deploy/templates/deployment.yaml does not render the image tag with `default .Chart.AppVersion`")
	}
}
