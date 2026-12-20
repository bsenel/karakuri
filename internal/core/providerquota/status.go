package providerquota

import (
	"context"
	"errors"
)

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

// ReadStatus makes a Status from what r says. A nil r, an error and an answer
// with no window are all unknown, with the reason, and never a share of 0.
func ReadStatus(ctx context.Context, r Reader) Status {
	unknown := func(reason string) Status { return Status{State: StateUnknown, Reason: reason} }
	if r == nil {
		return unknown("this deployment has nothing that reads the provider's quota")
	}
	windows, err := r.Windows(ctx)
	switch {
	case errors.Is(err, ErrUnsupported), err == nil && len(windows) == 0:
		return unknown("the provider has reported no quota window that still holds")
	case err != nil:
		return unknown("reading the quota: " + err.Error())
	}
	return Status{State: StateKnown, Windows: windows}
}
