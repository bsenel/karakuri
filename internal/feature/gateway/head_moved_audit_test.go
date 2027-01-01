package gateway

import (
	"context"
	"testing"

	"github.com/bsenel/karakuri/internal/core/environment"
)

// EB-029: the call's audit row carries a refusal for a moved head.
func TestTheAuditRowCarriesAMovedHead(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result environment.ActionResult
		moved  bool
	}{
		{"refused for a moved head", environment.ActionResult{HeadMoved: true, Error: "the head moved"}, true},
		{"refused otherwise", environment.ActionResult{Error: "the head moved"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(true)

			_, _ = h.gw.Call(context.Background(), callFrom(CallerLoop),
				func(context.Context) (environment.ActionResult, error) { return tc.result, nil })

			rows := h.store.saved()
			if len(rows) != 1 {
				t.Fatalf("rows = %+v, want one", rows)
			}
			if rows[0].HeadMoved != tc.moved {
				t.Errorf("HeadMoved = %v, want %v", rows[0].HeadMoved, tc.moved)
			}
		})
	}
}
