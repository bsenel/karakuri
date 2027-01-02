package software

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestACompletedStatusMayCarryANote(t *testing.T) {
	for status, want := range map[string]bool{
		"Completed": true,
		"Completed: the reset is named, verified by tests only": true,
		"Completed; not re-run":                                 true,
		"Completed — see the pull request":                      true,
		"Completed in part":                                     false,
		"Completed (partly)":                                    false,
		"Completed, except the chart":                           false,
		"Partly Completed":                                      false,
		"Planned":                                               false,
	} {
		if got := completedEntries(backlogRoadmap("EB-030", status))["EB-030"]; got != want {
			t.Errorf("completed(%q) = %v, want %v", status, got, want)
		}
	}
}

func TestWhyNothingIsResolvedIsLoggedOnce(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	loggedResolveErrors.Clear()

	done := backlogRoadmap("EB-030", "Completed")
	forge := refForgeWith(done, done, entryMarker("verify_failed", verifyEvidence, "EB-030"))
	for range 3 {
		observeBuilt(t, handedStates(), forge, "")
	}

	if got := strings.Count(logs.String(), "level=WARN"); got != 1 {
		t.Errorf("%d warnings, want 1: %s", got, logs.String())
	}
	if !strings.Contains(logs.String(), "built from is unknown") {
		t.Errorf("log = %q, want the reason", logs.String())
	}

	// A forge error that differs on every read is still one cause: one line,
	// with the reason. Another cause has its own line.
	logs.Reset()
	changing := &changingErrorForge{refForge: forge}
	for range 3 {
		observeBuilt(t, handedStates(), changing, builtCommit)
	}
	if got := strings.Count(logs.String(), "level=WARN"); got != 1 {
		t.Errorf("%d warnings for one cause, want 1: %s", got, logs.String())
	}
	if !strings.Contains(logs.String(), "main's roadmap could not be read: request 1") {
		t.Errorf("log = %q, want the reason", logs.String())
	}
	delete(forge.roadmaps, builtCommit)
	observeBuilt(t, handedStates(), forge, builtCommit)
	if got := strings.Count(logs.String(), "level=WARN"); got != 2 {
		t.Errorf("%d warnings for two causes, want 2: %s", got, logs.String())
	}
}

// changingErrorForge fails every file read with a different error, as a forge
// that puts a request ID in its answer does.
type changingErrorForge struct {
	*refForge
	reads int
}

func (f *changingErrorForge) FileAt(context.Context, string, string, string) (string, error) {
	f.reads++
	return "", fmt.Errorf("request %d failed", f.reads)
}
