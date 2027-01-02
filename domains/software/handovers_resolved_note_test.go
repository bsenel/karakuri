package software

import (
	"bytes"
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
}
