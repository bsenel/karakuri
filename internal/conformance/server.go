package conformance

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
)

// The checks of the outside-in suite (ADR 028 section c, Phase 39 step 7), one
// Result each, so the report says of every promise whether it was tested.
const (
	CheckLifecycleRepeat = "lifecycle_repeat"
	CheckSnapshotStable  = "snapshot_stable"
	CheckSnapshotBlind   = "snapshot_blind"
	CheckCallTimeout     = "call_timeout"
	CheckTenantSecrets   = "tenant_secrets"
	CheckSecretInResult  = "secret_in_result"
	CheckIsolation       = "continuity_isolation"
)

// ServerProbe is the least a client must be told to check a pack it cannot look
// inside. ListTools names the tools but not which one reads the snapshot value,
// under which identifiers the pack cannot look, or which call runs long, and the
// suite cannot arrange any of the three through the call contract. A check
// whose field is left empty is not run and is reported as Declared.
type ServerProbe struct {
	// Call holds the identifiers the suite calls the pack with.
	Call domain.CallContract
	// SnapshotTool is the tool the pack's manifest names for drift.
	SnapshotTool capability.CapabilityID
	// Blind is a contract under which the pack cannot look, for example a twin
	// with nothing bound.
	Blind *domain.CallContract
	// SlowTool and SlowParams make a call that cannot finish within Timeout.
	SlowTool   capability.CapabilityID
	SlowParams map[string]any
	// Timeout is the deadline the slow call is given.
	Timeout time.Duration

	// IdentityTool answers with something that tells whose credential the call
	// used, such as the name of the backend it reached, never the credential.
	IdentityTool   capability.CapabilityID
	IdentityParams map[string]any
	// Tenants are two tenants that each hold their own secret.
	Tenants []TenantProbe
	// NoSecret is a contract of a tenant that holds no secret.
	NoSecret *domain.CallContract
	// Secrets are the planted values no result or error may hold.
	Secrets []string

	// WriteTool, given WriteParams, leaves work that ReadTool, given
	// ReadParams, shows as Marker.
	WriteTool   capability.CapabilityID
	WriteParams map[string]any
	ReadTool    capability.CapabilityID
	ReadParams  map[string]any
	Marker      string
}

// TenantProbe is one tenant's contract and the text its identity result must
// hold, which no other tenant's result may.
type TenantProbe struct {
	Call     domain.CallContract
	Identity string
}

// RunServer checks a pack's server through ListTools and CallTool alone, as a
// client would, and returns one Result per check. ctx bounds every call.
func RunServer(ctx context.Context, server domain.PackServer, probe ServerProbe) []Result {
	// The snapshot checks run first: the lifecycle check ends the pass and the
	// objective the probe names, which may release what a snapshot reads.
	return []Result{
		checkSnapshotStable(ctx, server, probe),
		checkSnapshotBlind(ctx, server, probe),
		checkCallTimeout(ctx, server, probe),
		checkLifecycleRepeat(ctx, server, probe),
	}
}

func passed(check, message string) Result {
	return Result{Check: check, Passed: true, Message: message}
}

func failed(check, format string, args ...any) Result {
	return Result{Check: check, Message: fmt.Sprintf(format, args...)}
}

func declared(check, why string) Result {
	return Result{Check: check, Passed: true, Declared: true, Message: "not tested: " + why}
}

// callError is the failure a call reports, by error or by an unsuccessful
// result; nil when the call succeeded.
func callError(res environment.ActionResult, err error) error {
	if err != nil {
		return err
	}
	if !res.Success {
		return errors.New("unsuccessful result: " + res.Error)
	}
	return nil
}

// checkLifecycleRepeat sends each lifecycle signal twice, then reads the
// snapshot again when it could be read before the signals.
func checkLifecycleRepeat(ctx context.Context, server domain.PackServer, probe ServerProbe) Result {
	const name = CheckLifecycleRepeat
	// Lifecycle signals end no single action and carry no credential.
	call := probe.Call
	call.ActionID, call.Credential = "", ""

	readable := false
	if probe.SnapshotTool != "" {
		readable = callError(server.CallTool(ctx, probe.Call, probe.SnapshotTool, nil)) == nil
	}
	for _, signal := range []capability.CapabilityID{domain.ToolPassEnded, domain.ToolObjectiveEnded} {
		for attempt := 1; attempt <= 2; attempt++ {
			if err := callError(server.CallTool(ctx, call, signal, nil)); err != nil {
				return failed(name, "%s, sent %d time(s), failed: %v", signal, attempt, err)
			}
		}
	}
	if readable {
		if err := callError(server.CallTool(ctx, probe.Call, probe.SnapshotTool, nil)); err != nil {
			return failed(name, "%s failed after the signals and not before: %v", probe.SnapshotTool, err)
		}
	}
	return passed(name, "both lifecycle signals are safe to repeat")
}

// checkSnapshotStable reads the snapshot twice with nothing changed in between.
func checkSnapshotStable(ctx context.Context, server domain.PackServer, probe ServerProbe) Result {
	const name = CheckSnapshotStable
	if probe.SnapshotTool == "" {
		return declared(name, "no snapshot tool is named")
	}
	var values [2]map[string]any
	for i := range values {
		res, err := server.CallTool(ctx, probe.Call, probe.SnapshotTool, nil)
		if err := callError(res, err); err != nil {
			return failed(name, "%s failed: %v", probe.SnapshotTool, err)
		}
		if len(res.StateDelta) == 0 {
			return failed(name, "%s answered with an empty value", probe.SnapshotTool)
		}
		values[i] = res.StateDelta
	}
	if !reflect.DeepEqual(values[0], values[1]) {
		return failed(name, "%s differs between two reads with nothing changed", probe.SnapshotTool)
	}
	return passed(name, "the snapshot value is equal when nothing changed")
}

// checkSnapshotBlind reads the snapshot where the pack cannot look. Only an
// error says so (domain.PackServer, AGENTS.md rule 10).
func checkSnapshotBlind(ctx context.Context, server domain.PackServer, probe ServerProbe) Result {
	const name = CheckSnapshotBlind
	if probe.SnapshotTool == "" {
		return declared(name, "no snapshot tool is named")
	}
	if probe.Blind == nil {
		return declared(name, "no contract under which the pack cannot look is given")
	}
	if _, err := server.CallTool(ctx, *probe.Blind, probe.SnapshotTool, nil); err == nil {
		return failed(name, "%s answered without an error where it cannot look", probe.SnapshotTool)
	}
	return passed(name, "a blind snapshot is an error")
}

// checkCallTimeout gives a slow call a deadline. The call must return within it,
// with as much again allowed for scheduling, and report failure. A server that
// ignores its context keeps the call's goroutine until it returns by itself.
func checkCallTimeout(ctx context.Context, server domain.PackServer, probe ServerProbe) Result {
	const name = CheckCallTimeout
	if probe.SlowTool == "" || probe.Timeout <= 0 {
		return declared(name, "no slow call and deadline are given")
	}
	callCtx, cancel := context.WithTimeout(ctx, probe.Timeout)
	defer cancel()

	// done carries the failure the call reported and whether the deadline had
	// passed when it returned; it is buffered so a late call never blocks.
	type outcome struct {
		failure error
		cut     bool
	}
	done := make(chan outcome, 1)
	go func() {
		failure := callError(server.CallTool(callCtx, probe.Call, probe.SlowTool, probe.SlowParams))
		done <- outcome{failure: failure, cut: callCtx.Err() != nil}
	}()

	select {
	case got := <-done:
		if !got.cut {
			return declared(name, fmt.Sprintf("%s returned before the %s deadline", probe.SlowTool, probe.Timeout))
		}
		if got.failure == nil {
			return failed(name, "%s reported success after its %s deadline", probe.SlowTool, probe.Timeout)
		}
		return passed(name, "a call past its deadline returns and reports failure")
	case <-time.After(2 * probe.Timeout):
		return failed(name, "%s did not return within its %s deadline", probe.SlowTool, probe.Timeout)
	}
}
