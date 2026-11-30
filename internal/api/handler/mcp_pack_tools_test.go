package handler_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	karakuriauth "github.com/bsenel/karakuri/internal/auth"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// Phase 39 step 6, slice S5 (ADR 028 section b): a delegated agent does not
// reach a pack's acting tools. A tools/call on the served MCP surface naming a
// tool the software pack's server serves is refused, and the pack is never
// reached.

// countingPack is a pack's server serving the software pack's tools; it counts
// the tool calls that reach it.
type countingPack struct {
	mu    sync.Mutex
	calls []capability.CapabilityID
}

func (p *countingPack) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{"software.act.write_code", "software.observe.fetch_prs"}, nil
}

func (p *countingPack) CallTool(_ context.Context, _ domain.CallContract, tool capability.CapabilityID, _ map[string]any) (environment.ActionResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, tool)
	return environment.ActionResult{Success: true, Trust: environment.TrustOperator}, nil
}

func (p *countingPack) received() []capability.CapabilityID {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]capability.CapabilityID(nil), p.calls...)
}

// withPack wires the gateway and registers the pack's server on it.
func (f *mcpFixture) withPack(t *testing.T) *countingPack {
	t.Helper()
	f.withGateway(true)
	pack := &countingPack{}
	if err := f.h.Gateway.ServePack(context.Background(), "software", pack); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}
	return pack
}

// A control today: the served surface lists none of the pack's tools, so the
// call is refused as an unknown tool before it reaches the gateway. It pins
// that the refusal holds once the gateway also refuses these calls (S5), and
// that neither door reaches the pack.
func TestAPackToolCalledOverMCPIsRefusedAndNeverReachesThePack(t *testing.T) {
	for _, tool := range []string{"software.act.write_code", "software.observe.fetch_prs"} {
		t.Run(tool, func(t *testing.T) {
			f := newMCPFixture(t, karakuriauth.ActionObjectiveRead, karakuriauth.ActionReportRead, karakuriauth.ActionAuditRead)
			pack := f.withPack(t)

			resp := f.call(t, tool, map[string]any{"repo": "acme/app", "task": "x"})

			refused := resp.Error != nil
			if !refused {
				res := toolResult(t, resp)
				refused = res.IsError
			}
			if !refused {
				t.Errorf("tools/call %s = %+v, want a refusal", tool, resp)
			}
			if got := pack.received(); len(got) != 0 {
				t.Errorf("the pack received %v from the served MCP surface, want none", got)
			}
		})
	}
}

// Served tools that are no pack's keep working with a pack registered.
func TestAServedReadStillAnswersThroughTheGatewayWithAPackRegistered(t *testing.T) {
	f := newMCPFixture(t, karakuriauth.ActionObjectiveRead)
	pack := f.withPack(t)

	res := toolResult(t, f.call(t, "objectives_list", nil))
	if res.IsError || !strings.Contains(res.Text(), "Keep the build green") {
		t.Fatalf("objectives_list with a pack registered = %+v, want the tool's answer", res)
	}
	if got := pack.received(); len(got) != 0 {
		t.Errorf("the pack received %v for a tool it does not serve", got)
	}
	if rows := gatewayRows(t, f.auditRows(t)); len(rows) != 1 || !rows[0].Success {
		t.Errorf("gateway rows = %+v, want one successful row", rows)
	}
}
