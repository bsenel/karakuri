package software

// EB-027: the line the engineering_backlog stream reads about a waiting_draft
// handover names each branch and what it waits for.

import (
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/reconcile"
)

func TestTheLineOfAWaitingDraftNamesTheBranchAndWhatItWaitsFor(t *testing.T) {
	const first, second = "karakuri/phase-99-draft", "karakuri/phase-99-draft-2"
	lines := handedBlockerLines(handedBlockers([]reconcile.State{{
		ObjectiveID: "obj-delivery",
		Handovers: []reconcile.Handover{{
			Kind: reconcile.BlockerWaitingDraft, Subject: second, At: handedAt,
			Diagnosis: first + " waits: unticked: run the command by hand; " + second + " waits: mark_ready was refused",
		}},
	}}), nil)

	if len(lines) != 1 {
		t.Fatalf("lines = %v, want one", lines)
	}
	for _, want := range []string{"waiting_draft", first, "run the command by hand", second, "mark_ready was refused"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("line %q does not say %q", lines[0], want)
		}
	}
}
