package software

// Phase 40 step 14d, rule 3, the software pack's reading: for each handed-over
// kind, whether the Engineering Backlog entry filed for it is Completed on main
// and in the commit the running server was built from. Only then may a subject
// set aside for that kind be taken up again.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/platform/tools/versioncontrol"
)

const builtCommit = "3f9a1c0d5b7e2a4681c9d0e1f2a3b4c5d6e7f809"

// backlogRoadmap is a roadmap whose Engineering Backlog has the given entries,
// as ID and Status pairs.
func backlogRoadmap(entries ...string) string {
	var b strings.Builder
	b.WriteString("## Engineering Backlog\n\n| ID | Title | Evidence | Proposed change | Size | Status |\n|----|---|---|---|---|---|\n")
	for i := 0; i+1 < len(entries); i += 2 {
		fmt.Fprintf(&b, "| %s | a title | the evidence | the change | S | %s |\n", entries[i], entries[i+1])
	}
	return b.String()
}

// refForge is a backlog forge that also serves docs/roadmap.md by ref, and
// records what it was asked for. A ref it has no text for cannot be read.
type refForge struct {
	*backlogForge
	roadmaps map[string]string
	asked    []string
}

func (f *refForge) FileAt(_ context.Context, _, ref, path string) (string, error) {
	f.asked = append(f.asked, ref+":"+path)
	text, ok := f.roadmaps[ref]
	if !ok {
		return "", errors.New("404 no such ref")
	}
	return text, nil
}

// refForgeWith holds one merged backlog pull request with the marker lines, and
// the roadmaps of main and of the running commit.
func refForgeWith(onMain, inBuild string, markers ...string) *refForge {
	return &refForge{
		backlogForge: &backlogForge{fakeForge: &fakeForge{merged: []versioncontrol.PRSummary{
			backlogPR(7, "karakuri/tech-backlog-2026-11-28", true, markers...),
		}}},
		roadmaps: map[string]string{"main": onMain, builtCommit: inBuild},
	}
}

func entryMarker(kind string, evidence time.Time, entry string) string {
	return backlogEntryLine(kind, evidence) + " entry=" + entry
}

func observeBuilt(t *testing.T, states []reconcile.State, forge versioncontrol.VersionControlAdapter, commit string) environment.Observation {
	t.Helper()
	env := NewHandedBlockersEnvironment(EnvHandedBlockers, func(context.Context) ([]reconcile.State, error) { return states, nil }, forge, commit)
	obs, err := env.Observe(context.Background(), environment.ObservationQuery{})
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	return obs
}

func resolvedOf(t *testing.T, obs environment.Observation) map[string]time.Time {
	t.Helper()
	v, present := obs.State["handovers_resolved"]
	if !present {
		return map[string]time.Time{}
	}
	got, ok := v.(map[string]time.Time)
	if !ok {
		t.Fatalf("state[handovers_resolved] = %#v, want map[string]time.Time", v)
	}
	return got
}

func resolvedError(obs environment.Observation) string {
	text, _ := obs.State["handovers_resolved_error"].(string)
	return text
}

func wantResolved(t *testing.T, obs environment.Observation, want map[string]time.Time) {
	t.Helper()
	got := resolvedOf(t, obs)
	if len(got) != len(want) {
		t.Fatalf("handovers_resolved = %v, want %v", got, want)
	}
	for kind, at := range want {
		if !got[kind].Equal(at) {
			t.Errorf("handovers_resolved[%s] = %v, want %v", kind, got[kind], at)
		}
	}
}

func TestAHandoverIsResolvedOnlyWhenItsEntryIsCompletedOnMainAndInTheRunningBuild(t *testing.T) {
	completed := backlogRoadmap("EB-030", "Completed", "EB-031", "Planned")
	planned := backlogRoadmap("EB-030", "Planned", "EB-031", "Completed")
	withoutIt := backlogRoadmap("EB-031", "Completed")
	resolved := map[string]time.Time{"verify_failed": verifyEvidence}
	marker := entryMarker("verify_failed", verifyEvidence, "EB-030")

	for _, tc := range []struct {
		name          string
		onMain, build string
		markers       []string
		want          map[string]time.Time
	}{
		{name: "Completed in both", onMain: completed, build: completed, markers: []string{marker}, want: resolved},
		{name: "Completed on main only", onMain: completed, build: planned, markers: []string{marker}},
		{name: "not yet in the build's roadmap", onMain: completed, build: withoutIt, markers: []string{marker}},
		{name: "Completed in the running commit only", onMain: planned, build: completed, markers: []string{marker}},
		{name: "Planned in both", onMain: planned, build: planned, markers: []string{marker}},
		{name: "a marker with no entry", onMain: completed, build: completed, markers: []string{backlogEntryLine("verify_failed", verifyEvidence)}},
		{name: "the placeholder copied as it is", onMain: completed, build: completed, markers: []string{entryMarker("verify_failed", verifyEvidence, "EB-NNN")}},
		{
			name: "a newer filing whose entry is still Planned", onMain: completed, build: completed,
			markers: []string{marker, entryMarker("verify_failed", verifyEvidence.Add(time.Hour), "EB-031")},
			want:    resolved,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := observeBuilt(t, handedStates(), refForgeWith(tc.onMain, tc.build, tc.markers...), builtCommit)
			wantResolved(t, obs, tc.want)
			if text := resolvedError(obs); text != "" {
				t.Errorf("handovers_resolved_error = %q with both roadmaps readable", text)
			}
		})
	}
}

// Both marker forms retire the handover as filed, as the form without an entry
// always has; only the one naming the entry can be resolved.
func TestBothMarkerFormsFileTheKind(t *testing.T) {
	done := backlogRoadmap("EB-030", "Completed")
	forge := refForgeWith(done, done,
		entryMarker("verify_failed", verifyEvidence, "EB-030"),
		backlogEntryLine("unmergeable_pr", unmergeableEvidence))
	obs := observeBuilt(t, handedStates(), forge, builtCommit)
	if hasWork(obs) || len(linesOf(t, obs)) != 0 {
		t.Errorf("has_work = %v, lines = %q; want both kinds filed", hasWork(obs), linesOf(t, obs))
	}
	for _, h := range handedOf(t, obs) {
		if h.FiledThrough == nil {
			t.Errorf("%s is not filed", h.Kind)
		}
	}
	wantResolved(t, obs, map[string]time.Time{"verify_failed": verifyEvidence})
	want := []string{"main:docs/roadmap.md", builtCommit + ":docs/roadmap.md"}
	for _, read := range want {
		if !strings.Contains(strings.Join(forge.asked, " "), read) {
			t.Errorf("roadmap reads = %v, want %v", forge.asked, want)
		}
	}
}

// The pass is asked to name the entry it files, or the fix can never be seen.
func TestTheBacklogPassIsAskedToNameTheEntryInItsMarker(t *testing.T) {
	text := strings.Join(linesOf(t, observeHanded(t, handedStates())), "\n")
	for _, want := range []string{
		entryMarker("verify_failed", verifyEvidence, "EB-NNN"),
		entryMarker("unmergeable_pr", unmergeableEvidence, "EB-NNN"),
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the lines do not ask for %q:\n%s", want, text)
		}
	}
}

// Blind, not quiet: what cannot be told is said, and filing goes on.
func TestWhatCannotBeReadResolvesNothingAndSaysSo(t *testing.T) {
	done := backlogRoadmap("EB-030", "Completed")
	marker := entryMarker("verify_failed", verifyEvidence, "EB-030")
	for _, tc := range []struct {
		name, commit, unreadable string
	}{
		{name: "the running commit is unknown"},
		{name: "main's roadmap cannot be read", commit: builtCommit, unreadable: "main"},
		{name: "the running commit's roadmap cannot be read", commit: builtCommit, unreadable: builtCommit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forge := refForgeWith(done, done, marker)
			delete(forge.roadmaps, tc.unreadable)
			obs := observeBuilt(t, handedStates(), forge, tc.commit)
			wantResolved(t, obs, nil)
			if resolvedError(obs) == "" {
				t.Error("handovers_resolved_error is empty, want what could not be read")
			}
			lines := linesOf(t, obs)
			if !hasWork(obs) || len(lines) != 1 || !strings.Contains(lines[0], "unmergeable_pr") {
				t.Errorf("has_work = %v, lines = %q; want unmergeable_pr's line still there", hasWork(obs), lines)
			}
		})
	}
}

// A marker that does not count as a filing resolves nothing either.
func TestAPullRequestNotTheBacklogStreamsResolvesNothing(t *testing.T) {
	done := backlogRoadmap("EB-030", "Completed")
	marker := entryMarker("verify_failed", verifyEvidence, "EB-030")
	for name, pr := range map[string]versioncontrol.PRSummary{
		"a stranger's pull request": backlogPR(1, "karakuri/tech-backlog-2026-11-28", false, marker),
		"another stream's branch":   backlogPR(2, "karakuri/ux-2026-11-28", true, marker),
	} {
		t.Run(name, func(t *testing.T) {
			forge := refForgeWith(done, done)
			forge.merged = []versioncontrol.PRSummary{pr}
			obs := observeBuilt(t, handedStates(), forge, builtCommit)
			wantResolved(t, obs, nil)
			if len(linesOf(t, obs)) != 2 {
				t.Errorf("lines = %q, want both kinds unfiled", linesOf(t, obs))
			}
		})
	}
}

// One entry resolves only the evidence it was first filed with. Evidence added
// to it later, as a pass does when the blocker comes back after the fix, is not
// a new fix; a new entry is (review of #403).
func TestEvidenceAddedToAnEntryDoesNotResolveAgain(t *testing.T) {
	done := backlogRoadmap("EB-030", "Completed", "EB-031", "Completed")
	first := entryMarker("verify_failed", verifyEvidence, "EB-030")
	again := entryMarker("verify_failed", verifyEvidence.Add(time.Hour), "EB-030")
	fresh := entryMarker("verify_failed", verifyEvidence.Add(2*time.Hour), "EB-031")

	for _, tc := range []struct {
		name    string
		markers []string
		want    time.Time
	}{
		{"the first filing listed first", []string{first, again}, verifyEvidence},
		{"the first filing listed last", []string{again, first}, verifyEvidence},
		{"a new entry for the kind", []string{again, fresh, first}, verifyEvidence.Add(2 * time.Hour)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// One pull request per marker, in the order the forge lists them.
			forge := refForgeWith(done, done)
			forge.merged = nil
			for i, marker := range tc.markers {
				forge.merged = append(forge.merged, backlogPR(7+i, "karakuri/tech-backlog-2026-11-28", true, marker))
			}
			obs := observeBuilt(t, handedStates(), forge, builtCommit)
			wantResolved(t, obs, map[string]time.Time{"verify_failed": tc.want})
		})
	}
}

// The added evidence still counts as filed, so the backlog stream is not given
// the same work twice.
func TestEvidenceAddedToAnEntryStillFilesIt(t *testing.T) {
	done := backlogRoadmap("EB-030", "Completed")
	forge := refForgeWith(done, done,
		entryMarker("verify_failed", verifyEvidence.Add(-time.Hour), "EB-030"),
		entryMarker("verify_failed", verifyEvidence, "EB-030"),
		backlogEntryLine("unmergeable_pr", unmergeableEvidence))
	obs := observeBuilt(t, handedStates(), forge, builtCommit)
	if hasWork(obs) {
		t.Errorf("lines = %q, want both kinds filed", linesOf(t, obs))
	}
}

// A Completed entry resolves nothing more, so the pass is asked for a new one,
// both for a kind with no entry and for one with newer evidence.
func TestTheBacklogPassIsAskedForANewEntryWhenTheFiledOneIsCompleted(t *testing.T) {
	const want = "Completed in docs/roadmap.md on main"
	forge := refForgeWith("", "", backlogEntryLine("verify_failed", verifyEvidence.Add(-time.Hour)))
	lines := linesOf(t, observeBuilt(t, handedStates(), forge, builtCommit))
	if len(lines) != 2 {
		t.Fatalf("lines = %q, want both kinds", lines)
	}
	for _, line := range lines {
		wanted := 1
		if strings.Contains(line, "covers the evidence up to") {
			wanted = 2
		}
		if got := strings.Count(line, want); got != wanted {
			t.Errorf("%d mentions of %q, want %d: %s", got, want, wanted, line)
		}
	}
	for _, tmpl := range streamTemplates() {
		if tmpl.ID == engineeringBacklogTemplateID && !strings.Contains(tmpl.Description, want) {
			t.Errorf("the stream's description does not say %q: %s", want, tmpl.Description)
		}
	}
}

// The roadmaps are read only when a handed-over kind has a filing with an entry.
func TestTheRoadmapsAreReadOnlyForAFiledEntry(t *testing.T) {
	done := backlogRoadmap("EB-030", "Completed")
	quiet := []reconcile.State{{ObjectiveID: "obj-quiet", TwinID: "twin-1"}}
	for _, tc := range []struct {
		name   string
		states []reconcile.State
		marker string
	}{
		{name: "nothing handed over", states: quiet, marker: entryMarker("verify_failed", verifyEvidence, "EB-030")},
		{name: "nothing filed", states: handedStates()},
		{name: "a filing with no entry", states: handedStates(), marker: backlogEntryLine("verify_failed", verifyEvidence)},
		{name: "an entry for a kind not handed over", states: handedStates(), marker: entryMarker("plan_error", verifyEvidence, "EB-030")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forge := refForgeWith(done, done, tc.marker)
			obs := observeBuilt(t, tc.states, forge, builtCommit)
			wantResolved(t, obs, nil)
			if len(forge.asked) != 0 {
				t.Errorf("roadmap reads = %v, want none", forge.asked)
			}
		})
	}
}

// Resolving is the reconciler's business, not the backlog pass's: it moves
// neither the version, the lines nor has_work.
func TestAResolvedKindDoesNotMoveTheBacklogObservation(t *testing.T) {
	marker := entryMarker("verify_failed", verifyEvidence, "EB-030")
	done, planned := backlogRoadmap("EB-030", "Completed"), backlogRoadmap("EB-030", "Planned")
	before := observeBuilt(t, handedStates(), refForgeWith(planned, planned, marker), builtCommit)
	after := observeBuilt(t, handedStates(), refForgeWith(done, done, marker), builtCommit)
	wantResolved(t, after, map[string]time.Time{"verify_failed": verifyEvidence})
	if before.Version != after.Version {
		t.Errorf("versions %q and %q, want the same", before.Version, after.Version)
	}
	if !reflect.DeepEqual(linesOf(t, before), linesOf(t, after)) || hasWork(before) != hasWork(after) {
		t.Errorf("lines or has_work moved: %q / %q", linesOf(t, before), linesOf(t, after))
	}
}
