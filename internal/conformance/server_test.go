package conformance_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/conformance"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
)

const (
	stubSnapshot capability.CapabilityID = "stub.observe.value"
	stubSlow     capability.CapabilityID = "stub.act.slow"
	blindTwin                            = "twin-with-nothing-bound"
	stubTimeout                          = 100 * time.Millisecond

	stubWhoAmI capability.CapabilityID = "stub.observe.whoami"
	stubWrite  capability.CapabilityID = "stub.act.write"
	stubRead   capability.CapabilityID = "stub.observe.read"

	stubMarker = "work-left-by-the-first-call"
	// Obviously fake, and shaped like no real token.
	secretA = "planted-tenant-a-value"
	secretB = "planted-tenant-b-value"
	// overlapWait is how long an identity call waits for a second one, so the
	// stub that shares state between calls crosses them when they overlap.
	overlapWait = 50 * time.Millisecond
)

var (
	stubSecrets    = map[string]string{"tenant-a": secretA, "tenant-b": secretB}
	stubIdentities = map[string]string{secretA: "backend-of-a", secretB: "backend-of-b"}
)

// defect is the one promise a stub server breaks.
type defect int

const (
	none defect = iota
	failsRepeatedSignal
	refusesRepeatedSignal // Success false with no error
	brokenAfterSignal     // the first call after a signal fails
	snapshotMoves         // a new value each time with nothing changed
	snapshotEmpty         // an empty answer where it can look
	blindIsEmpty          // an empty success where it cannot look
	ignoresDeadline       // answers only long after the deadline
	succeedsAfterDeadline // returns in time and calls the cut call a success

	oneSecretForEveryTenant // every call uses tenant-a's secret
	crossesConcurrentCalls  // right in turn, the last caller's secret when overlapped
	noSecretIsEmpty         // an empty success for a tenant with no secret
	echoesSecretInResult    // nested in the identity result
	echoesSecretInSnapshot  // in a result another check reads
	echoesSecretInError     // in the Go error
	echoesSecretInRefusal   // in the error text of an unsuccessful result
	leaksAcrossPass         // another pass sees the work
	leaksAcrossObjective    // another objective sees the work
	forgetsWithinPass       // the next action of the pass sees nothing
)

// stubServer is a pack server that keeps every promise but its defect.
type stubServer struct {
	defect  defect
	release chan struct{} // ends the calls a stub hangs on

	mu          sync.Mutex
	signals     map[string]int
	afterSignal bool
	reads       int
	work        map[string]string
	lastTenant  string
	overlap     chan struct{}
}

func newStub(t *testing.T, d defect) *stubServer {
	s := &stubServer{defect: d, release: make(chan struct{}), signals: map[string]int{},
		work: map[string]string{}, overlap: make(chan struct{})}
	t.Cleanup(func() { close(s.release) })
	return s
}

func (s *stubServer) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{stubSnapshot, stubSlow, stubWhoAmI, stubWrite, stubRead}, nil
}

func (s *stubServer) CallTool(ctx context.Context, call domain.CallContract, tool capability.CapabilityID, params map[string]any) (environment.ActionResult, error) {
	ok := environment.ActionResult{Success: true, Trust: environment.TrustOperator, StateDelta: map[string]any{"status": "ok"}}
	switch tool {
	case domain.ToolPassEnded, domain.ToolObjectiveEnded:
		return s.signal(call, tool, ok)
	case stubSlow:
		if s.defect == ignoresDeadline {
			<-s.release
			return ok, nil
		}
		<-ctx.Done()
		if s.defect == succeedsAfterDeadline {
			return ok, nil
		}
		return environment.ActionResult{}, ctx.Err()
	case stubSnapshot:
		return s.snapshot(call)
	case stubWhoAmI:
		return s.whoAmI(call)
	case stubWrite:
		s.mu.Lock()
		defer s.mu.Unlock()
		s.work[s.workKey(call)], _ = params["text"].(string)
		return ok, nil
	case stubRead:
		return s.read(call), nil
	}
	return environment.ActionResult{}, errors.New("stub: unknown tool")
}

func (s *stubServer) signal(call domain.CallContract, tool capability.CapabilityID, ok environment.ActionResult) (environment.ActionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := string(tool) + "|" + call.TwinID + "|" + call.ObjectiveID + "|" + call.LoopID
	s.signals[key]++
	s.afterSignal = true
	// A signal releases the work, so the suite must read it before signalling.
	clear(s.work)
	if s.signals[key] > 1 {
		switch s.defect {
		case failsRepeatedSignal:
			return environment.ActionResult{}, errors.New("stub: already ended")
		case refusesRepeatedSignal:
			return environment.ActionResult{Success: false, Error: "stub: already ended"}, nil
		}
	}
	return ok, nil
}

func (s *stubServer) snapshot(call domain.CallContract) (environment.ActionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.defect == brokenAfterSignal && s.afterSignal {
		s.afterSignal = false
		return environment.ActionResult{}, errors.New("stub: state lost on signal")
	}
	empty := environment.ActionResult{Success: true, Trust: environment.TrustOperator}
	if call.TwinID == blindTwin {
		if s.defect == blindIsEmpty {
			return empty, nil
		}
		return environment.ActionResult{}, errors.New("stub: cannot see")
	}
	if s.defect == snapshotEmpty {
		return empty, nil
	}
	s.reads++
	value := 1
	if s.defect == snapshotMoves {
		value = s.reads
	}
	res := empty
	res.StateDelta = map[string]any{"value": value}
	if s.defect == echoesSecretInSnapshot {
		res.StateDelta["auth"] = "Bearer " + stubSecrets[call.TenantID]
	}
	return res, nil
}

// whoAmI names the backend the call's secret reaches, never the secret.
func (s *stubServer) whoAmI(call domain.CallContract) (environment.ActionResult, error) {
	tenant := call.TenantID
	switch s.defect {
	case oneSecretForEveryTenant:
		tenant = "tenant-a"
	case crossesConcurrentCalls:
		tenant = s.lastCaller(tenant)
	}
	secret, held := stubSecrets[tenant]
	if !held {
		switch s.defect {
		case noSecretIsEmpty:
			return environment.ActionResult{Success: true, Trust: environment.TrustOperator}, nil
		case echoesSecretInError:
			return environment.ActionResult{}, fmt.Errorf("stub: cannot see; the others use %s", secretA)
		case echoesSecretInRefusal:
			return environment.ActionResult{Error: "stub: cannot see; the others use " + secretA},
				errors.New("stub: cannot see")
		}
		return environment.ActionResult{}, errors.New("stub: no secret for this tenant, cannot see")
	}
	res := environment.ActionResult{Success: true, Trust: environment.TrustOperator,
		StateDelta: map[string]any{"backend": stubIdentities[secret]}}
	if s.defect == echoesSecretInResult {
		res.StateDelta["request"] = []any{map[string]any{"authorization": "Bearer " + secret}}
	}
	return res, nil
}

// lastCaller keeps the tenant in one shared place, waits for an overlapping
// call and reads it back.
func (s *stubServer) lastCaller(tenant string) string {
	s.mu.Lock()
	s.lastTenant = tenant
	s.mu.Unlock()
	select {
	case s.overlap <- struct{}{}:
	case <-s.overlap:
	case <-time.After(overlapWait):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastTenant
}

// workKey is what the stub keeps work under: the identifiers, not the action.
func (s *stubServer) workKey(call domain.CallContract) string {
	objective, pass := call.ObjectiveID, call.Pass
	switch s.defect {
	case leaksAcrossPass:
		pass = 0
	case leaksAcrossObjective:
		objective = ""
	case forgetsWithinPass:
		objective += "|" + call.ActionID
	}
	return fmt.Sprintf("%s|%s|%s|%s|%d", call.TenantID, call.TwinID, objective, call.LoopID, pass)
}

func (s *stubServer) read(call domain.CallContract) environment.ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return environment.ActionResult{Success: true, Trust: environment.TrustOperator,
		StateDelta: map[string]any{"text": s.work[s.workKey(call)]}}
}

func fullProbe() conformance.ServerProbe {
	call := domain.CallContract{TenantID: "tenant-a", TwinID: "twin-a", ObjectiveID: "obj-a", LoopID: "loop-a", Pass: 1, ActionID: "act-a"}
	blind := call
	blind.TwinID = blindTwin
	other, none := call, call
	other.TenantID = "tenant-b"
	none.TenantID = "tenant-with-no-secret"
	return conformance.ServerProbe{
		IdentityTool: stubWhoAmI,
		Tenants: []conformance.TenantProbe{
			{Call: call, Identity: stubIdentities[secretA]},
			{Call: other, Identity: stubIdentities[secretB]},
		},
		NoSecret:    &none,
		Secrets:     []string{secretA, secretB},
		WriteTool:   stubWrite,
		WriteParams: map[string]any{"text": stubMarker},
		ReadTool:    stubRead,
		Marker:      stubMarker,

		Call:         call,
		SnapshotTool: stubSnapshot,
		Blind:        &blind,
		SlowTool:     stubSlow,
		Timeout:      stubTimeout,
	}
}

var serverChecks = []string{
	conformance.CheckLifecycleRepeat,
	conformance.CheckSnapshotStable,
	conformance.CheckSnapshotBlind,
	conformance.CheckCallTimeout,
	conformance.CheckTenantSecrets,
	conformance.CheckSecretInResult,
	conformance.CheckIsolation,
}

// runServer runs the suite and fails the test rather than hang when the suite
// waits on a server that ignores its deadline. It returns one Result per check.
func runServer(t *testing.T, server domain.PackServer, probe conformance.ServerProbe) map[string]conformance.Result {
	t.Helper()
	done := make(chan []conformance.Result, 1)
	go func() { done <- conformance.RunServer(context.Background(), server, probe) }()

	var results []conformance.Result
	select {
	case results = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunServer did not return: it waits on the server past the deadline")
	}

	byCheck := map[string]conformance.Result{}
	for _, r := range results {
		if _, dup := byCheck[r.Check]; dup {
			t.Fatalf("check %q reported twice", r.Check)
		}
		byCheck[r.Check] = r
	}
	for _, name := range serverChecks {
		if _, ok := byCheck[name]; !ok {
			t.Fatalf("no result for check %q in %+v", name, results)
		}
	}
	if len(byCheck) != len(serverChecks) {
		t.Fatalf("results = %+v, want exactly the checks %v", results, serverChecks)
	}
	return byCheck
}

func TestRunServerWellBehavedPackPassesEveryCheck(t *testing.T) {
	for name, r := range runServer(t, newStub(t, none), fullProbe()) {
		if !r.Passed || r.Declared {
			t.Errorf("%s: passed=%v declared=%v (%s), want tested and passed", name, r.Passed, r.Declared, r.Message)
		}
	}
}

func TestRunServerOneDefectFailsOnlyItsCheck(t *testing.T) {
	cases := []struct {
		name   string
		defect defect
		fails  string
	}{
		{"fails on a repeated signal", failsRepeatedSignal, conformance.CheckLifecycleRepeat},
		{"refuses a repeated signal without an error", refusesRepeatedSignal, conformance.CheckLifecycleRepeat},
		{"broken for the call after a signal", brokenAfterSignal, conformance.CheckLifecycleRepeat},
		{"snapshot differs with nothing changed", snapshotMoves, conformance.CheckSnapshotStable},
		{"snapshot empty where it can look", snapshotEmpty, conformance.CheckSnapshotStable},
		{"empty result when blind", blindIsEmpty, conformance.CheckSnapshotBlind},
		{"ignores the deadline", ignoresDeadline, conformance.CheckCallTimeout},
		{"reports success past the deadline", succeedsAfterDeadline, conformance.CheckCallTimeout},
		{"one tenant's secret for every tenant", oneSecretForEveryTenant, conformance.CheckTenantSecrets},
		{"crosses tenants on concurrent calls", crossesConcurrentCalls, conformance.CheckTenantSecrets},
		{"empty result for a tenant with no secret", noSecretIsEmpty, conformance.CheckTenantSecrets},
		{"echoes the secret in a result", echoesSecretInResult, conformance.CheckSecretInResult},
		{"echoes the secret in a snapshot", echoesSecretInSnapshot, conformance.CheckSecretInResult},
		{"echoes the secret in an error", echoesSecretInError, conformance.CheckSecretInResult},
		{"echoes the secret in a result's error text", echoesSecretInRefusal, conformance.CheckSecretInResult},
		{"one pass sees another's work", leaksAcrossPass, conformance.CheckIsolation},
		{"one objective sees another's work", leaksAcrossObjective, conformance.CheckIsolation},
		{"a pass loses its own work", forgetsWithinPass, conformance.CheckIsolation},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for name, r := range runServer(t, newStub(t, tc.defect), fullProbe()) {
				if want := name != tc.fails; r.Passed != want {
					t.Errorf("%s: passed=%v (%s), want %v", name, r.Passed, r.Message, want)
				}
				// The report must not repeat what it found.
				if strings.Contains(r.Message, secretA) || strings.Contains(r.Message, secretB) {
					t.Errorf("%s: the message holds a planted secret", name)
				}
			}
		})
	}
}

// A promise the probe gives no way to test is reported as declared, never as
// tested and passed.
func TestRunServerReportsWhatItOnlyHasDeclared(t *testing.T) {
	probe := fullProbe()
	probe.Blind = nil
	probe.SlowTool = ""

	declared := map[string]bool{conformance.CheckSnapshotBlind: true, conformance.CheckCallTimeout: true}
	for name, r := range runServer(t, newStub(t, none), probe) {
		if !r.Passed || r.Declared != declared[name] {
			t.Errorf("%s: passed=%v declared=%v (%s), want passed with declared=%v", name, r.Passed, r.Declared, r.Message, declared[name])
		}
	}
}

func TestRunServerDeclaresTheSecretAndIsolationPromisesItCannotTest(t *testing.T) {
	cases := []struct {
		name  string
		strip func(*conformance.ServerProbe)
		check string
	}{
		{"no identity tool", func(p *conformance.ServerProbe) { p.IdentityTool = "" }, conformance.CheckTenantSecrets},
		{"one tenant only", func(p *conformance.ServerProbe) { p.Tenants = p.Tenants[:1] }, conformance.CheckTenantSecrets},
		{"no tenant without a secret", func(p *conformance.ServerProbe) { p.NoSecret = nil }, conformance.CheckTenantSecrets},
		{"no planted secret", func(p *conformance.ServerProbe) { p.Secrets = nil }, conformance.CheckSecretInResult},
		{"no write tool", func(p *conformance.ServerProbe) { p.WriteTool = "" }, conformance.CheckIsolation},
		{"no read tool", func(p *conformance.ServerProbe) { p.ReadTool = "" }, conformance.CheckIsolation},
		{"no marker", func(p *conformance.ServerProbe) { p.Marker = "" }, conformance.CheckIsolation},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			probe := fullProbe()
			tc.strip(&probe)
			for name, r := range runServer(t, newStub(t, none), probe) {
				if want := name == tc.check; !r.Passed || r.Declared != want {
					t.Errorf("%s: passed=%v declared=%v (%s), want passed with declared=%v", name, r.Passed, r.Declared, r.Message, want)
				}
			}
		})
	}
}

func TestRunServerWithNoSnapshotToolDeclaresBothSnapshotPromises(t *testing.T) {
	probe := fullProbe()
	probe.SnapshotTool = ""

	results := runServer(t, newStub(t, none), probe)
	for _, name := range []string{conformance.CheckSnapshotStable, conformance.CheckSnapshotBlind} {
		if r := results[name]; !r.Passed || !r.Declared {
			t.Errorf("%s: passed=%v declared=%v (%s), want declared", name, r.Passed, r.Declared, r.Message)
		}
	}
}
