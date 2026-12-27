package cliagent

import (
	"context"
	"testing"
)

// The closing result line repeats the last assistant text. judge_diff counts the
// reviews marked in the summary, so the summary holds each thing said once, on
// lines of its own (EB-018).
func TestClaudeCode_SummaryHoldsEachTextOnceOnItsOwnLines(t *testing.T) {
	bin := newPrintingStubCLI(t,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"I read the diff."}]}}`+"\n"+
			`{"type":"assistant","message":{"content":[{"type":"text","text":"BEGIN REVIEW\nfine\nEND REVIEW"}]}}`+"\n"+
			`{"type":"result","subtype":"success","result":"BEGIN REVIEW\nfine\nEND REVIEW"}`, 0)

	out, err := NewClaudeCode(bin).Delegate(context.Background(), DelegateInput{Prompt: "p", WorktreePath: t.TempDir()})
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	if want := "I read the diff.\nBEGIN REVIEW\nfine\nEND REVIEW"; out.Summary != want {
		t.Errorf("Summary = %q, want %q", out.Summary, want)
	}
}
