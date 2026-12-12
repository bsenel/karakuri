// Package release_test pins what a release tag publishes (Phase 47 step 6):
// the workflow and the chart's image default (the notes: scripts/releasenotes).
package release_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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

// The published chart and ArgoCD have to pull; only a local cluster, which
// loads its own build, overrides this.
func TestChartPullsByDefault(t *testing.T) {
	var values struct {
		Image struct {
			PullPolicy string `yaml:"pullPolicy"`
		} `yaml:"image"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, "deploy/values.yaml")), &values); err != nil {
		t.Fatalf("deploy/values.yaml does not parse: %v", err)
	}
	if values.Image.PullPolicy != "IfNotPresent" {
		t.Errorf("deploy/values.yaml image.pullPolicy = %q, want IfNotPresent", values.Image.PullPolicy)
	}
}

func TestMakefileLocalImageSetKeepsTheBuiltImage(t *testing.T) {
	var assignment string
	for _, line := range strings.Split(readFile(t, "Makefile"), "\n") {
		if strings.HasPrefix(line, "LOCAL_IMAGE_SET") {
			assignment = line
		}
	}
	if assignment == "" {
		t.Fatalf("Makefile does not assign LOCAL_IMAGE_SET")
	}
	for _, want := range []string{
		"--set image.repository=karakuri",
		"--set image.tag=latest",
		"--set image.pullPolicy=Never",
	} {
		if !strings.Contains(assignment, want) {
			t.Errorf("Makefile LOCAL_IMAGE_SET is missing %q", want)
		}
	}
}

func TestMakefileHelmTemplateRendersTheLocalImage(t *testing.T) {
	_, rest, found := strings.Cut(readFile(t, "Makefile"), "\nhelm-template:")
	if !found {
		t.Fatalf("Makefile has no helm-template target")
	}
	recipe, _, _ := strings.Cut(rest, "\n\n")
	if !strings.Contains(recipe, "$(LOCAL_IMAGE_SET)") {
		t.Errorf("Makefile helm-template does not use $(LOCAL_IMAGE_SET)")
	}
}

// The README sends a local install through the make targets, so that the image
// overrides are written down in one place.
func TestReadmeHelmCommandsUseTheMakeTargets(t *testing.T) {
	readme := readFile(t, "README.md")
	joined := strings.ReplaceAll(readme, "\\\n", " ")
	for _, line := range strings.Split(joined, "\n") {
		if !strings.Contains(line, "helm template") && !strings.Contains(line, "helm upgrade --install") {
			continue
		}
		for _, field := range strings.Fields(line) {
			if field == "deploy" {
				t.Errorf("README.md runs helm on the chart directory without the local image overrides: %q", line)
			}
		}
	}
	_, section, found := strings.Cut(readme, "\n### Helm chart\n")
	if !found {
		t.Fatalf("README.md has no \"### Helm chart\" section")
	}
	section, _, _ = strings.Cut(section, "\n### ")
	for _, want := range []string{"make helm-template", "make helm-up"} {
		if !strings.Contains(section, want) {
			t.Errorf("README.md's Helm chart section is missing %q", want)
		}
	}
}

// The Application tracks HEAD, whose appVersion need not name a published tag,
// so it has to state the image it runs.
func TestArgoCDApplicationStatesItsImage(t *testing.T) {
	var app struct {
		Spec struct {
			Source struct {
				Helm struct {
					Parameters []struct {
						Name  string `yaml:"name"`
						Value string `yaml:"value"`
					} `yaml:"parameters"`
				} `yaml:"helm"`
			} `yaml:"source"`
		} `yaml:"spec"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, "deploy/argocd/application.yaml")), &app); err != nil {
		t.Fatalf("deploy/argocd/application.yaml does not parse: %v", err)
	}
	set := map[string]string{}
	for _, p := range app.Spec.Source.Helm.Parameters {
		set[p.Name] = p.Value
	}
	for name, want := range map[string]string{
		"image.repository": "karakuri",
		"image.tag":        "latest",
		"image.pullPolicy": "Never",
	} {
		if set[name] != want {
			t.Errorf("deploy/argocd/application.yaml helm parameter %s = %q, want %q", name, set[name], want)
		}
	}
}

// localReplaceTargets returns the cleaned local paths that go.mod replaces
// modules with (auth, quota/sql, ...).
func localReplaceTargets(t *testing.T) []string {
	t.Helper()
	var targets []string
	for _, line := range strings.Split(readFile(t, "go.mod"), "\n") {
		_, target, ok := strings.Cut(line, "=>")
		if !ok {
			continue
		}
		target = strings.TrimSpace(target)
		if strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") {
			targets = append(targets, filepath.Clean(target))
		}
	}
	return targets
}

// copiedBeforeDownload returns the cleaned paths (relative to the WORKDIR) that
// COPY instructions bring into the builder stage before `RUN go mod download`;
// "." means the whole context.
func copiedBeforeDownload(t *testing.T) []string {
	t.Helper()
	var copied []string
	workdir := "/"
	for _, line := range strings.Split(readFile(t, "Dockerfile"), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "WORKDIR":
			workdir = fields[1]
		case "RUN":
			if strings.Contains(line, "go mod download") {
				return copied
			}
		case "COPY":
			var args []string
			for _, f := range fields[1:] {
				if !strings.HasPrefix(f, "--") {
					args = append(args, f)
				}
			}
			if len(args) < 2 {
				continue
			}
			rawDest := args[len(args)-1]
			dest := filepath.Clean(strings.TrimPrefix(rawDest, workdir+"/"))
			for _, src := range args[:len(args)-1] {
				src = filepath.Clean(src)
				// Copying "." lands the whole context at the WORKDIR; copying
				// auth to dest "." would land only its files, not the directory.
				if src == "." && (dest == "." || rawDest == workdir) {
					copied = append(copied, ".")
				} else if dest == src {
					copied = append(copied, src)
				}
			}
		}
	}
	t.Fatalf("Dockerfile has no `RUN go mod download` line")
	return nil
}

func TestDockerfileCopiesLocalModulesBeforeDownload(t *testing.T) {
	targets := localReplaceTargets(t)
	if len(targets) == 0 {
		t.Fatalf("go.mod has no local replace target; the test would pin nothing")
	}
	copied := copiedBeforeDownload(t)
	for _, target := range targets {
		covered := false
		for _, c := range copied {
			if c == "." || target == c || strings.HasPrefix(target, c+"/") {
				covered = true
			}
		}
		if !covered {
			t.Errorf("Dockerfile does not COPY ./%s (a go.mod replace target) into the builder before `RUN go mod download`", target)
		}
	}
}

var (
	toolchainLine  = regexp.MustCompile(`(?m)^toolchain go(\d+)\.(\d+)\.(\d+)\s*$`)
	builderComment = regexp.MustCompile(`(?m)^#.*\(go(\d+)\.(\d+)\.(\d+)\)`)
)

func goVersion(t *testing.T, m []string, from string) [3]int {
	t.Helper()
	if m == nil {
		t.Fatalf("%s does not name a Go version", from)
	}
	var v [3]int
	for i := range v {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			t.Fatalf("%s: %v", from, err)
		}
		v[i] = n
	}
	return v
}

// The builder stage must build with its own Go; one below go.mod's toolchain
// line makes GOTOOLCHAIN=auto download another at build time.
func TestDockerfileBuilderGoIsAtOrAboveToolchain(t *testing.T) {
	want := goVersion(t, toolchainLine.FindStringSubmatch(readFile(t, "go.mod")), "go.mod toolchain line")
	got := goVersion(t, builderComment.FindStringSubmatch(readFile(t, "Dockerfile")), "Dockerfile builder comment")
	for i := range want {
		if got[i] > want[i] {
			return
		}
		if got[i] < want[i] {
			t.Fatalf("Dockerfile builder is go%d.%d.%d, below go.mod's toolchain go%d.%d.%d",
				got[0], got[1], got[2], want[0], want[1], want[2])
		}
	}
}
