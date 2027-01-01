package command

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// EB-027: a draft that waits is listed with its number and reason. The listing
// prints any kind of block, so this pins what already holds.
func TestReportOversightPrintsAWaitingDraft(t *testing.T) {
	var d oversightView
	if err := json.Unmarshal([]byte(`{"objectives":[{"title":"UX","status":"active","blocks":[
		{"kind":"waiting_draft","subject":"#384","reason":"run the claude command","at":"2026-12-28T10:00:00Z"}]}]}`), &d); err != nil {
		t.Fatalf("decode digest: %v", err)
	}
	var out bytes.Buffer
	printOversight(&out, d)
	if want := "  blocked: waiting_draft #384: run the claude command\n"; !strings.Contains(out.String(), want) {
		t.Errorf("listing lacks %q:\n%s", want, out.String())
	}
}

// EB-027: the help names waiting_draft among the blocked kinds and says what it
// means.
func TestReportOversightHelpExplainsWaitingDraft(t *testing.T) {
	long := strings.Join(strings.Fields(reportOversightCmd().Long), " ")
	at := strings.Index(long, "blocked:")
	if at < 0 || !strings.Contains(long[at:], "waiting_draft") {
		t.Fatalf("Long does not name waiting_draft among the blocked kinds:\n%s", long)
	}
	meaning := strings.ReplaceAll(long[at:], "waiting_draft", "")
	for _, want := range []string{"draft", "green"} {
		if !strings.Contains(meaning, want) {
			t.Errorf("Long does not say what waiting_draft means, it lacks %q", want)
		}
	}
}
