package gateway

import (
	"context"
	"errors"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// Phase 55 step 3: the call's audit row carries the unknown outcome, and an
// unknown result is never a success on it.

func TestTheAuditRowCarriesAnUnknownOutcome(t *testing.T) {
	cut := errors.New("post message: context deadline exceeded")
	for _, tc := range []struct {
		name    string
		result  environment.ActionResult
		err     error
		unknown bool
	}{
		{"cut write", environment.ActionResult{OutcomeUnknown: true}, cut, true},
		{"unknown result claiming success", environment.ActionResult{Success: true, OutcomeUnknown: true}, nil, true},
		{"ordinary failure", environment.ActionResult{}, errors.New("403 forbidden"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(true)

			_, _ = h.gw.Call(context.Background(), callFrom(CallerLoop),
				func(context.Context) (environment.ActionResult, error) { return tc.result, tc.err })

			rows := h.store.saved()
			if len(rows) != 1 || rows[0].Kind != storage.ToolEventExecute {
				t.Fatalf("rows = %+v, want one execute row", rows)
			}
			if rows[0].OutcomeUnknown != tc.unknown {
				t.Errorf("OutcomeUnknown = %v, want %v", rows[0].OutcomeUnknown, tc.unknown)
			}
			if rows[0].Success {
				t.Error("Success = true on the row, want false")
			}
		})
	}
}
