package providerquota

import "context"

// The two values of Status.State.
const (
	StateKnown   = "known"
	StateUnknown = "unknown"
)

// Status is what a deployment says about its provider's quota windows.
type Status struct {
	// State is StateKnown or StateUnknown.
	State string `json:"state"`
	// Reason says why the windows are unknown.
	Reason string `json:"reason,omitempty"`
	// Windows are the known windows.
	Windows []Window `json:"windows,omitempty"`
}

// ReadStatus makes a Status from what r says.
func ReadStatus(ctx context.Context, r Reader) Status {
	return Status{} // not implemented: Phase 53 step 2
}
