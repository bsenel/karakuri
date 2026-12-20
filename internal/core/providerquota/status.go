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

// ReadStatus makes a Status from what r says.
func ReadStatus(ctx context.Context, r Reader) Status {
	// Every way of not knowing is said as unknown: an empty answer would read
	// as nothing used (AGENTS.md rule 10).
	unknown := func(reason string) Status { return Status{State: StateUnknown, Reason: reason} }
	const unreported = "the provider has not reported its quota windows"
	if r == nil {
		return unknown("no quota reader is set")
	}
	windows, err := r.Windows(ctx)
	switch {
	case errors.Is(err, ErrUnsupported):
		return unknown(unreported)
	case err != nil:
		return unknown("reading the quota windows: " + err.Error())
	case len(windows) == 0:
		return unknown(unreported)
	}
	return Status{State: StateKnown, Windows: windows}
}
