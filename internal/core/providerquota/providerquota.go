// Package providerquota is the port through which the deployment reads how much
// of a provider's quota windows is used, and when each one resets.
package providerquota

import (
	"context"
	"errors"
	"time"
)

// Window is one quota window as the provider last reported it.
type Window struct {
	// Name is the provider's name for the window.
	Name string `json:"name"`
	// UsedShare is the used part of the window, 0 to 1. Nil means the provider
	// did not say, which is not the same as nothing used.
	UsedShare *float64 `json:"used_share,omitempty"`
	// StartsAt is when the window started. Nil means it is not known.
	StartsAt *time.Time `json:"starts_at,omitempty"`
	// ResetsAt is when the window starts over. Nil means it was not said.
	ResetsAt *time.Time `json:"resets_at,omitempty"`
	// ObservedAt is when the provider reported this.
	ObservedAt time.Time `json:"observed_at"`
}

// Reader returns the quota windows it knows about.
type Reader interface {
	// Windows returns every window that still holds, or ErrUnsupported when the
	// reader has seen none.
	Windows(ctx context.Context) ([]Window, error)
}

// ErrUnsupported is the error of a reader that has seen nothing.
var ErrUnsupported = errors.New("provider quota: not supported")
