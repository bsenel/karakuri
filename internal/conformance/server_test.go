package conformance_test

import (
	"context"
	"errors"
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
)

// stubServer is a pack server that keeps every promise but its defect.
type stubServer struct {
	defect  defect
	release chan struct{} // ends the calls a stub hangs on

	mu          sync.Mutex
	signals     map[string]int
	afterSignal bool
	reads       int
}

func newStub(t *testing.T, d defect) *stubServer {
	s := &stubServer{defect: d, release: make(chan struct{}), signals: map[string]int{}}
	t.Cleanup(func() { close(s.release) })
	return s
}

func (s *stubServer) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{stubSnapshot, stubSlow}, nil
}

func (s *stubServer) CallTool(ctx context.Context, call domain.CallContract, tool capability.CapabilityID, _ map[string]any) (environment.ActionResult, error) {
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
	}
	return environment.ActionResult{}, errors.New("stub: unknown tool")
}

func (s *stubServer) signal(call domain.CallContract, tool capability.CapabilityID, ok environment.ActionResult) (environment.ActionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := string(tool) + "|" + call.TwinID + "|" + call.ObjectiveID + "|" + call.LoopID
	s.signals[key]++
	s.afterSignal = true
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
	return res, nil
}

func fullProbe() conformance.ServerProbe {
	call := domain.CallContract{TenantID: "tenant-a", TwinID: "twin-a", ObjectiveID: "obj-a", LoopID: "loop-a", Pass: 1, ActionID: "act-a"}
	blind := call
	blind.TwinID = blindTwin
	return conformance.ServerProbe{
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
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for name, r := range runServer(t, newStub(t, tc.defect), fullProbe()) {
				if want := name != tc.fails; r.Passed != want {
					t.Errorf("%s: passed=%v (%s), want %v", name, r.Passed, r.Message, want)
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
