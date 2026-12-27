package cliagent

import (
	"context"
	"testing"
)

// A tool's outcome arrives after its call, in another line that names the call.
// judge_diff takes a Read that is OK for a diff that was read, so a failed
// result marks its own use and no other. The use stays in the list: it was
// still made (EB-018).
func TestClaudeCode_AFailedToolResultMarksItsOwnUse(t *testing.T) {
	bin := newPrintingStubCLI(t,
		`{"type":"assistant","message":{"content":[`+
			`{"type":"tool_use","id":"toolu_a","name":"Read","input":{"file_path":"a"}},`+
			`{"type":"tool_use","id":"toolu_b","name":"Read","input":{"file_path":"b"}}]}}`+"\n"+
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_b","content":"text"}]}}`+"\n"+
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_a","is_error":true,"content":"too large"}]}}`, 0)

	out, err := NewClaudeCode(bin).Delegate(context.Background(), DelegateInput{Prompt: "p", WorktreePath: t.TempDir()})
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	if len(out.ToolUses) != 2 {
		t.Fatalf("ToolUses = %+v, want both", out.ToolUses)
	}
	for i, want := range []bool{false, true} {
		if got := out.ToolUses[i].OK; got != want {
			t.Errorf("use of %v: OK = %t, want %t", out.ToolUses[i].Input["file_path"], got, want)
		}
	}
}
