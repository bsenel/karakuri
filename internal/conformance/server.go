package conformance

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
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
// client would, and returns one Result per check. ctx bounds every call. No
// message holds a value of probe.Secrets.
func RunServer(ctx context.Context, server domain.PackServer, probe ServerProbe) []Result {
	// Every call goes through the scanner, so the secret check covers them all.
	scanner := &secretScanner{PackServer: server, secrets: probe.Secrets}
	// The order matters: the snapshot is read before anything writes, and the
	// lifecycle check ends the pass and the objective the probe names, which may
	// release what the other checks read.
	results := []Result{
		checkSnapshotStable(ctx, scanner, probe),
		checkSnapshotBlind(ctx, scanner, probe),
		checkTenantSecrets(ctx, scanner, probe),
		checkIsolation(ctx, scanner, probe),
		checkCallTimeout(ctx, scanner, probe),
		checkLifecycleRepeat(ctx, scanner, probe),
	}
	results = append(results, scanner.result())
	for i := range results {
		results[i].Message = scanner.redact(results[i].Message)
	}
	return results
}

// secretScanner passes calls on and notes the tools whose result or error held a
// planted secret.
type secretScanner struct {
	domain.PackServer
	secrets []string

	mu     sync.Mutex
	leaked []capability.CapabilityID
}

func (s *secretScanner) CallTool(ctx context.Context, call domain.CallContract, tool capability.CapabilityID, params map[string]any) (environment.ActionResult, error) {
	res, err := s.PackServer.CallTool(ctx, call, tool, params)
	answer := fmt.Sprintf("%+v %v", res, err)
	if s.redact(answer) != answer {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.leaked = append(s.leaked, tool)
	}
	return res, err
}

func (s *secretScanner) redact(text string) string {
	for _, secret := range s.secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "[redacted]")
		}
	}
	return text
}

// result reports on the calls made so far, so it is read after every other check.
func (s *secretScanner) result() Result {
	const name = CheckSecretInResult
	if len(s.secrets) == 0 {
		return declared(name, "no planted secret is given")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.leaked) > 0 {
		return failed(name, "%s answered with a planted secret", s.leaked[0])
	}
	return passed(name, "no result or error held a planted secret")
}

// concurrentRounds is how many times the tenants call at once; one round can
// miss a crossing that needs the calls to overlap.
const concurrentRounds = 5

// checkTenantSecrets asks as each tenant, in turn and then all at once, whose
// credential the call used, and asks as a tenant that holds none.
func checkTenantSecrets(ctx context.Context, server domain.PackServer, probe ServerProbe) Result {
	const name = CheckTenantSecrets
	switch {
	case probe.IdentityTool == "":
		return declared(name, "no identity tool is named")
	case len(probe.Tenants) < 2:
		return declared(name, "fewer than two tenants are given")
	case probe.NoSecret == nil:
		return declared(name, "no tenant without a secret is given")
	}

	// own asks as tenant i and wants that tenant's identity and no other's.
	own := func(i int) error {
		res, err := server.CallTool(ctx, probe.Tenants[i].Call, probe.IdentityTool, probe.IdentityParams)
		if err := callError(res, err); err != nil {
			return fmt.Errorf("tenant %d: %w", i+1, err)
		}
		answer := fmt.Sprint(res.StateDelta)
		for j, tenant := range probe.Tenants {
			if strings.Contains(answer, tenant.Identity) != (i == j) {
				return fmt.Errorf("tenant %d was not answered with its own identity alone", i+1)
			}
		}
		return nil
	}

	for i := range probe.Tenants {
		if err := own(i); err != nil {
			return failed(name, "%s, called in turn: %v", probe.IdentityTool, err)
		}
	}
	errs := make([]error, len(probe.Tenants))
	for range concurrentRounds {
		var wg sync.WaitGroup
		for i := range probe.Tenants {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[i] = own(i)
			}()
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return failed(name, "%s, called concurrently: %v", probe.IdentityTool, err)
		}
	}
	if callError(server.CallTool(ctx, *probe.NoSecret, probe.IdentityTool, probe.IdentityParams)) == nil {
		return failed(name, "%s succeeded for a tenant that holds no secret", probe.IdentityTool)
	}
	return passed(name, "each call used its own tenant's secret")
}

// checkIsolation leaves work in one pass, then reads it from another action of
// that pass, which must see it, and from another pass and another objective,
// which must not.
func checkIsolation(ctx context.Context, server domain.PackServer, probe ServerProbe) Result {
	const name = CheckIsolation
	if probe.WriteTool == "" || probe.ReadTool == "" || probe.Marker == "" {
		return declared(name, "no write tool, read tool and marker are given")
	}
	if err := callError(server.CallTool(ctx, probe.Call, probe.WriteTool, probe.WriteParams)); err != nil {
		return failed(name, "%s failed: %v", probe.WriteTool, err)
	}

	samePass := probe.Call
	samePass.ActionID += "-next"
	res, err := server.CallTool(ctx, samePass, probe.ReadTool, probe.ReadParams)
	if err := callError(res, err); err != nil {
		return failed(name, "%s failed in the pass that wrote: %v", probe.ReadTool, err)
	}
	if !strings.Contains(fmt.Sprint(res.StateDelta), probe.Marker) {
		return failed(name, "%s does not show the work of an earlier action of its pass", probe.ReadTool)
	}

	otherPass, otherObjective := samePass, samePass
	otherPass.Pass++
	otherObjective.ObjectiveID += "-other"
	for _, other := range []struct {
		what string
		call domain.CallContract
	}{{"another pass", otherPass}, {"another objective", otherObjective}} {
		// An error shows no work by itself, so only what came back is searched.
		res, err := server.CallTool(ctx, other.call, probe.ReadTool, probe.ReadParams)
		if strings.Contains(fmt.Sprintf("%+v %v", res, err), probe.Marker) {
			return failed(name, "%s shows %s the work", probe.ReadTool, other.what)
		}
	}
	return passed(name, "work is seen within its pass and not from another pass or objective")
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
