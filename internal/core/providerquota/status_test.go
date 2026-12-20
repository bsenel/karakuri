package providerquota_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/providerquota"
)

type fixedReader struct {
	windows []providerquota.Window
	err     error
}

func (r fixedReader) Windows(context.Context) ([]providerquota.Window, error) {
	return r.windows, r.err
}

// A reader that cannot say is unknown, with why; it never reads as 0% used.
func TestReadStatus(t *testing.T) {
	share := 0.83
	windows := []providerquota.Window{
		{Name: "five_hour", UsedShare: &share, ObservedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)},
		{Name: "seven_day", ObservedAt: time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)},
	}
	cases := []struct {
		name      string
		reader    providerquota.Reader
		state     string
		reasonHas string
		want      []providerquota.Window
	}{
		{name: "no reader", reader: nil, state: "unknown"},
		{name: "unsupported", reader: fixedReader{err: providerquota.ErrUnsupported}, state: "unknown"},
		{name: "wrapped unsupported", reader: fixedReader{err: fmt.Errorf("x: %w", providerquota.ErrUnsupported)}, state: "unknown"},
		{name: "failing", reader: fixedReader{windows: windows, err: errors.New("disk on fire")}, state: "unknown", reasonHas: "disk on fire"},
		{name: "windows", reader: fixedReader{windows: windows}, state: "known", want: windows},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := providerquota.ReadStatus(context.Background(), tc.reader)
			if got.State != tc.state {
				t.Errorf("State = %q, want %q", got.State, tc.state)
			}
			if unknown := tc.state == "unknown"; (got.Reason != "") != unknown {
				t.Errorf("Reason = %q, want a reason: %v", got.Reason, unknown)
			}
			if !strings.Contains(got.Reason, tc.reasonHas) {
				t.Errorf("Reason = %q, want it to hold %q", got.Reason, tc.reasonHas)
			}
			if !reflect.DeepEqual(got.Windows, tc.want) {
				t.Errorf("Windows = %+v, want %+v", got.Windows, tc.want)
			}
		})
	}
}
