package tally

import (
	"context"
	"errors"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
)

var errUnimplemented = errors.New("tally: the pack's MCP server is not implemented")

// MCPServer serves the pack's tools, inside the binary, behind the gateway.
type MCPServer struct{ pack *Pack }

var _ domain.PackServer = (*MCPServer)(nil)

// MCPServer builds the pack's tool server over the value the pack holds.
func (p *Pack) MCPServer() *MCPServer { return &MCPServer{pack: p} }

// ListTools names the tools the server serves.
func (s *MCPServer) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return nil, errUnimplemented
}

// CallTool runs one served tool for the call the gateway sent.
func (s *MCPServer) CallTool(context.Context, domain.CallContract, capability.CapabilityID, map[string]any) (environment.ActionResult, error) {
	return environment.ActionResult{}, errUnimplemented
}
