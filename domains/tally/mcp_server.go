package tally

import (
	"context"
	"errors"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// MCPServer serves the pack's tools, inside the binary, behind the gateway.
// The pack has no secret and no workspace, so it reads nothing off a call's
// credential or bounds.
type MCPServer struct{ pack *Pack }

var _ domain.PackServer = (*MCPServer)(nil)

// MCPServer builds the pack's tool server over the value the pack holds.
func (p *Pack) MCPServer() *MCPServer { return &MCPServer{pack: p} }

// ListTools names the tools the server serves.
func (s *MCPServer) ListTools(context.Context) ([]capability.CapabilityID, error) {
	var tools []capability.CapabilityID
	for _, c := range s.pack.Capabilities() {
		tools = append(tools, c.ID)
	}
	return tools, nil
}

// CallTool runs one served tool for the call the gateway sent. The lifecycle
// signals are answered and ignored: the pack keeps nothing per pass or
// objective. A snapshot for a call that names no twin is an error, since there
// is nobody to look for (AGENTS.md rule 10).
func (s *MCPServer) CallTool(_ context.Context, call domain.CallContract, tool capability.CapabilityID, params map[string]any) (environment.ActionResult, error) {
	if tool == domain.ToolPassEnded || tool == domain.ToolObjectiveEnded {
		return environment.ActionResult{Success: true, Trust: environment.TrustOperatorStated}, nil
	}
	if tool == toolSnapshot && call.TwinID == "" {
		return environment.ActionResult{}, errors.New("tally: the call names no twin to take a snapshot for")
	}
	return s.pack.run(tool, params)
}
