package gateway

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// Phase 39 step 6, slice S5 (ADR 028 section b, "A delegated agent does not
// reach a pack's acting tools"): a tool a pack's server serves is reached by
// the reasoning loop only. A call for one on the served MCP surface is refused
// in the gateway, before the pack, perform or the issuer is reached, and is
// audited as the failed call it is. The loop's call for the same tool still
// reaches the pack.

const credVerifyTool capability.CapabilityID = "software.verify.run_tests"

// servedSurfaceHarness is credentialed with a verifier served as well, so the
// table covers each kind of tool a pack serves.
func servedSurfaceHarness(t *testing.T) (harness, *fakeIssuer, *credServer) {
	t.Helper()
	h := newHarness(true)
	issuer := &fakeIssuer{}
	server := &credServer{tools: []capability.CapabilityID{credReadTool, credActTool, credVerifyTool}, issuer: issuer}
	h.gw.WithCredentials(issuer, credTimeout)
	if err := h.gw.ServePack(context.Background(), "software", server); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}
	return h, issuer, server
}

var packToolKinds = []struct {
	name string
	tool capability.CapabilityID
}{
	{"acting tool", credActTool},
	{"read", credReadTool},
	{"verifier", credVerifyTool},
}

func TestAPackToolCalledOnTheServedMCPSurfaceIsRefusedInTheGateway(t *testing.T) {
	for _, tc := range packToolKinds {
		t.Run(tc.name, func(t *testing.T) {
			h, issuer, server := servedSurfaceHarness(t)
			call := callFrom(CallerMCP)
			call.Capability = string(tc.tool)
			call.EnvID = string(CallerMCP)
			performed := 0

			result, err := h.gw.Call(context.Background(), call, func(context.Context) (environment.ActionResult, error) {
				performed++
				return environment.ActionResult{Success: true}, nil
			})

			if err == nil {
				t.Fatalf("a served MCP call for the pack's tool %s returned no error; it must be refused", tc.tool)
			}
			msg := err.Error()
			if !strings.Contains(msg, string(tc.tool)) || !strings.Contains(strings.ToLower(msg), "mcp") {
				t.Errorf("the refusal says %q; it must name the tool %s and the served MCP surface", msg, tc.tool)
			}
			if result.Success {
				t.Errorf("result = %+v; a refused call is a failed one", result)
			}
			if got := server.received(); len(got) != 0 {
				t.Errorf("the pack received %+v; a served MCP call must never reach it", got)
			}
			if performed != 0 {
				t.Errorf("perform ran %d times; a pack's tool has no in-process path to fall back to", performed)
			}
			if issues, _ := issuer.snapshot(); len(issues) != 0 {
				t.Errorf("issued %d credentials for a refused call, want none", len(issues))
			}
			rows := h.store.saved()
			if len(rows) != 1 {
				t.Fatalf("audit rows = %d, want exactly one for the refused call", len(rows))
			}
			if rows[0].Success {
				t.Errorf("the audit row says the refused call succeeded: %+v", rows[0])
			}
			if rows[0].Capability != string(tc.tool) {
				t.Errorf("the audit row names %q, want the refused tool %s", rows[0].Capability, tc.tool)
			}
		})
	}
}

// The control: the loop's call for the same tools still reaches the pack, so
// the refusal above is the door's, not the tool's.
func TestTheLoopsCallForAPackToolStillReachesThePack(t *testing.T) {
	for _, tc := range packToolKinds {
		t.Run(tc.name, func(t *testing.T) {
			h, issuer, server := servedSurfaceHarness(t)
			call := callFrom(CallerLoop)
			call.Capability = string(tc.tool)

			result, err := h.gw.Call(context.Background(), call, notInProcess(t))
			if err != nil {
				t.Fatalf("the loop's call for %s: %v", tc.tool, err)
			}
			if !result.Success {
				t.Errorf("result = %+v, want the pack's success", result)
			}
			if got := server.received(); len(got) != 1 || got[0].tool != tc.tool {
				t.Errorf("the pack received %+v, want the one call for %s", got, tc.tool)
			}
			if issues, _ := issuer.snapshot(); len(issues) != 1 {
				t.Errorf("issued %d credentials for the loop's call, want one", len(issues))
			}
		})
	}
}

// A loop call no environment of the objective took stays on perform, which
// states the unrouted failure, although a pack's server lists the capability:
// the pack is not called and no credential is issued.
func TestAnUnroutedLoopCallGetsNoCredentialAndNeverReachesThePack(t *testing.T) {
	h, issuer, server := servedSurfaceHarness(t)
	call := callFrom(CallerLoop)
	call.Capability = string(credActTool)
	call.EnvID = ""
	call.Unrouted = true
	if call.TwinID == "" {
		t.Fatal("the test needs a call with a twin, which is what gets a credential")
	}
	unrouted := environment.ActionResult{
		Success:    false,
		Error:      "no environment matches the action",
		StateDelta: map[string]any{"status": "unrouted"},
	}
	performed := 0

	result, err := h.gw.Call(context.Background(), call, func(context.Context) (environment.ActionResult, error) {
		performed++
		return unrouted, nil
	})
	if err != nil {
		t.Errorf("err = %v, want perform's nil", err)
	}

	if got := server.received(); len(got) != 0 {
		t.Errorf("the pack received %d calls for an unrouted action, want none", len(got))
	}
	if issues, _ := issuer.snapshot(); len(issues) != 0 {
		t.Errorf("IssueCall ran %d times for an unrouted action, want never", len(issues))
	}
	if performed != 1 {
		t.Errorf("perform ran %d times, want once", performed)
	}
	if !reflect.DeepEqual(result, unrouted) {
		t.Errorf("result = %+v, want perform's failure %+v", result, unrouted)
	}
	if rows := h.store.saved(); len(rows) != 1 {
		t.Errorf("audit rows = %d, want exactly one", len(rows))
	}
}

// A served MCP tool that is no pack's keeps running on its own path with a
// pack registered: the refusal is for the pack's tools only.
func TestAServedMCPToolNoPackServesStillRunsWithAPackRegistered(t *testing.T) {
	h, issuer, server := servedSurfaceHarness(t)
	call := callFrom(CallerMCP)
	call.Capability = "objectives_list"
	call.EnvID = string(CallerMCP)
	performed := 0

	result, err := h.gw.Call(context.Background(), call, func(context.Context) (environment.ActionResult, error) {
		performed++
		return environment.ActionResult{Success: true}, nil
	})
	if err != nil || !result.Success {
		t.Fatalf("objectives_list = %+v, %v; a served tool no pack serves must still run", result, err)
	}
	if performed != 1 {
		t.Errorf("perform ran %d times, want once", performed)
	}
	if got := server.received(); len(got) != 0 {
		t.Errorf("the pack received %+v for a tool it does not serve", got)
	}
	if issues, _ := issuer.snapshot(); len(issues) != 0 {
		t.Errorf("issued %d credentials for an in-process call, want none", len(issues))
	}
	if rows := h.store.saved(); len(rows) != 1 || !rows[0].Success {
		t.Errorf("audit rows = %+v, want one successful row", rows)
	}
}
