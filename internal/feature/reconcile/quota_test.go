package reconcile_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/providerquota"
	"github.com/bsenel/karakuri/internal/feature/reconcile"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
)

type quotaReaderFunc func() ([]providerquota.Window, error)

func (f quotaReaderFunc) Windows(context.Context) ([]providerquota.Window, error) { return f() }

func TestServiceQuota(t *testing.T) {
	share := 0.4
	at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name    string
		reader  providerquota.Reader
		state   string
		windows int
	}{
		{"no reader", nil, providerquota.StateUnknown, 0},
		{"unsupported", quotaReaderFunc(func() ([]providerquota.Window, error) {
			return nil, providerquota.ErrUnsupported
		}), providerquota.StateUnknown, 0},
		{"failing", quotaReaderFunc(func() ([]providerquota.Window, error) {
			return nil, errors.New("boom")
		}), providerquota.StateUnknown, 0},
		{"two windows", quotaReaderFunc(func() ([]providerquota.Window, error) {
			return []providerquota.Window{
				{Name: "five_hour", UsedShare: &share, ObservedAt: at},
				{Name: "seven_day", ObservedAt: at},
			}, nil
		}), providerquota.StateKnown, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := reconcile.NewService(nil, nil, nil, nil, nil, nil, karakuriquota.Deps{}, reconcile.Config{})
			if tc.reader != nil {
				if got := svc.WithQuotaReader(tc.reader); got != svc {
					t.Error("WithQuotaReader did not return the service")
				}
			}
			got := svc.Quota(context.Background())
			if got.State != tc.state {
				t.Errorf("State = %q, want %q", got.State, tc.state)
			}
			if len(got.Windows) != tc.windows {
				t.Errorf("Windows = %+v, want %d", got.Windows, tc.windows)
			}
			if tc.state == providerquota.StateUnknown && got.Reason == "" {
				t.Error("unknown with no reason")
			}
		})
	}
}
