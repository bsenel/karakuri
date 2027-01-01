package mcp

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// Phase 55 step 2: a tools/call its context cut may have run the tool; a call
// refused before it was sent did not.

func TestAToolCallCutByItsContextHasAnUnknownOutcome(t *testing.T) {
	for _, tc := range []struct {
		name string
		ctx  func() (context.Context, context.CancelFunc)
	}{
		{"deadline", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 300*time.Millisecond)
		}},
		{"cancelled", func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(300*time.Millisecond, cancel)
			return ctx, cancel
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inst := NewInstance(context.Background(), "acme_files", stdioConfig("hang"))
			t.Cleanup(func() { _ = inst.Close() })
			if inst.State() != StateConnected {
				t.Fatalf("fake server did not connect: %s", inst.Health(false).Error)
			}
			ctx, cancel := tc.ctx()
			defer cancel()

			res, err := NewEnvironment(inst).Act(ctx, environment.Action{
				CapabilityID: capability.MCPCapabilityID("acme_files", "hang"),
			})

			if err != nil {
				t.Fatalf("Act returned a Go error: %v", err)
			}
			if ctx.Err() == nil {
				t.Fatalf("the call ended before its context did: %+v", res)
			}
			if res.Success || !res.OutcomeUnknown {
				t.Errorf("Success = %v, OutcomeUnknown = %v, want false and true (error %q)",
					res.Success, res.OutcomeUnknown, res.Error)
			}
		})
	}
}

func TestAToolCallRefusedBeforeItWasSentHasAKnownOutcome(t *testing.T) {
	fake := &httpFake{tools: []Tool{{Name: "probe", Description: "probe", InputSchema: map[string]any{
		"type": "object", "additionalProperties": false,
		"properties": map[string]any{"path": map[string]any{"type": "string"}},
	}}}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	inst := NewInstance(context.Background(), "acme_api", Config{
		Transport: TransportHTTP, URL: srv.URL, AllowedTools: []string{"probe"},
	})
	t.Cleanup(func() { _ = inst.Close() })
	if inst.State() != StateConnected {
		t.Fatalf("state = %q (%s)", inst.State(), inst.Health(false).Error)
	}

	for _, tc := range []struct {
		name, tool string
		params     map[string]any
	}{
		{"not allowlisted", "delete_repo", nil},
		{"undeclared argument", "probe", map[string]any{"secret": "s"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := NewEnvironment(inst).Act(context.Background(), environment.Action{
				CapabilityID: capability.MCPCapabilityID("acme_api", tc.tool), Params: tc.params,
			})
			if err != nil {
				t.Fatalf("Act returned a Go error: %v", err)
			}
			if res.Success || res.OutcomeUnknown {
				t.Errorf("result = %+v, want a refusal whose outcome is known", res)
			}
		})
	}
	if got := fake.received(); len(got) != 0 {
		t.Errorf("the server received %+v, want no call", got)
	}
}
