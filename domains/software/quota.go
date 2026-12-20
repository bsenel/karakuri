package software

import (
	"context"
	"errors"

	"github.com/bsenel/karakuri/internal/core/providerquota"
)

// QuotaReader reads the quota windows of the coding agents the pack runs.
func (p *Pack) QuotaReader() providerquota.Reader {
	return unreadQuota{}
}

// unreadQuota is the stub of Phase 53 step 2.
type unreadQuota struct{}

func (unreadQuota) Windows(context.Context) ([]providerquota.Window, error) {
	return nil, errors.New("software: the quota reader is not implemented")
}
