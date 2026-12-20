package cliagent

import (
	"context"

	"github.com/bsenel/karakuri/internal/core/providerquota"
)

var _ providerquota.Reader = (*ClaudeCode)(nil)

// Windows returns the quota windows the CLI's stream has reported. No event is
// read from the stream yet, so it has seen nothing.
func (c *ClaudeCode) Windows(context.Context) ([]providerquota.Window, error) {
	return nil, providerquota.ErrUnsupported
}
