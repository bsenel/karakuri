package gateway

import (
	"context"
	"errors"
	"testing"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/storage"
)

// Phase 39 step 5, slice S2: a call whose tenant the caller could not tell
// goes nowhere. The empty tenant is served with the deployment's own secret,
// so neither the pack's server nor the in-process path may run it; it fails
// like any failed action, with one audit row and one cost entry.
func TestACallWhoseTenantCannotBeToldFailsWithoutRunning(t *testing.T) {
	errNoTenant := errors.New("the tenant of twin twin-1 cannot be told")
	for _, served := range []bool{true, false} {
		h := newHarness(true)
		server := &recordingServer{tools: []capability.CapabilityID{"software.observe.fetch_prs"}}
		if served {
			if err := h.gw.ServePack(context.Background(), "software", server); err != nil {
				t.Fatalf("serve the pack: %v", err)
			}
		}
		call := contractCall()
		call.TenantID = ""
		call.TenantErr = errNoTenant
		ran := false
		perform := func(context.Context) (environment.ActionResult, error) {
			ran = true
			return environment.ActionResult{Success: true}, nil
		}

		result, err := h.gw.Call(context.Background(), call, perform)

		if !errors.Is(err, errNoTenant) {
			t.Errorf("served=%v: error = %v, want the tenant error", served, err)
		}
		if result.Success || result.Error != errNoTenant.Error() {
			t.Errorf("served=%v: result = %+v, want a failure naming the tenant error", served, result)
		}
		if ran {
			t.Errorf("served=%v: the in-process path ran a call whose tenant cannot be told", served)
		}
		if got := server.received(); len(got) != 0 {
			t.Errorf("served=%v: the pack's server received %+v", served, got)
		}
		rows := h.store.saved()
		// The gateway leaves an execute row's kind empty; the store writes it
		// as execute.
		if len(rows) != 1 || rows[0].Success || (rows[0].Kind != "" && rows[0].Kind != storage.ToolEventExecute) {
			t.Errorf("served=%v: audit rows = %+v, want one failed execute row", served, rows)
		}
		if n := len(h.ledger.recorded()); n != 1 {
			t.Errorf("served=%v: cost entries = %d, want one", served, n)
		}
		if n := h.backend.taken(); n != 1 {
			t.Errorf("served=%v: quota charges = %d, want one: the quota check comes first", served, n)
		}
	}
}

// A lifecycle signal carries the tenant its calls carried, even when whoever
// ends the pass or the objective can no longer tell it.
func TestSignalsCarryTheTenantTheCallCarried(t *testing.T) {
	h := newHarness(true)
	packs := servePacks(t, h, toolA)
	call := passCall(toolA, "obj-1", "loop-1", 0)
	call.TenantID = "org-acme"
	callOK(t, h, call)

	untold := contractOf(call)
	untold.TenantID = ""
	h.gw.PassEnded(context.Background(), untold)
	h.gw.ObjectiveEnded(context.Background(), domain.CallContract{TwinID: call.TwinID, ObjectiveID: call.ObjectiveID})

	for _, kind := range []capability.CapabilityID{domain.ToolPassEnded, domain.ToolObjectiveEnded} {
		got := packs[toolA].received(kind)
		if len(got) != 1 {
			t.Fatalf("%s: the pack received %d signals, want one", kind, len(got))
		}
		if got[0].contract.TenantID != "org-acme" {
			t.Errorf("%s: TenantID = %q, want the call's org-acme", kind, got[0].contract.TenantID)
		}
	}
}
