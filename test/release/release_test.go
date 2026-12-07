// Package release_test pins what a release tag publishes (Phase 47 step 6):
// the workflow and the chart's image default (the notes: scripts/releasenotes).
package release_test

import (
	"fmt"
	"os"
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
		"for bin in server krk", `"./cmd/${bin}"`,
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
		!strings.Contains(w.raw, "ghcr.io/${GITHUB_REPOSITORY_OWNER,,}/karakuri") &&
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
