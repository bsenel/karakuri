package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/auth"
	"github.com/bsenel/karakuri/auth/jwt"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/feature/delegation"
)

// Phase 39 step 6, slice S3: the timeout handed to WithCredentials bounds each
// call routed to a pack. The pack's context ends a little earlier (the timeout
// less the smaller of a tenth of it and 30 s), so a pack that honours its
// context returns its own result inside the timeout; a pack that ignores it
// does not hold the caller. Timeouts are 2 s so a whole-second credential can
// be issued for them.

const (
	callTimeout = 2 * time.Second
	// packDeadline is callTimeout less min(callTimeout/10, 30 s).
	packDeadline = callTimeout - callTimeout/10
	// slack absorbs scheduling, not behaviour: it is well under the 200 ms
	// between the pack's deadline and the timeout.
	slack = 150 * time.Millisecond
)

// timedServer is a pack's server whose acting tool runs as it is told: until
// its context ends (honour), until release is closed whatever its context
// says (ignore), or by panicking. It records the deadline and the end of the
// context it was given, and, when it returns, writes into its params and asks
// verifier whether its credential is still good, as a pack still running after
// the timeout would.
type timedServer struct {
	honour bool
	// linger, with honour, keeps the pack going after its context ended
	// until release, as a coding agent cut by a stop still reports where
	// its edits went.
	linger   bool
	panics   bool
	release  chan struct{}
	result   environment.ActionResult
	err      error
	verifier domain.CredentialVerifier

	mu          sync.Mutex
	deadline    time.Time
	hasDeadline bool
	ctxErrAtEnd error
	ctxEndedAt  time.Time
	ctxEndErr   error
	lateVerify  error
	signalDL    time.Time
	signalHasDL bool
	calls       int
	done        chan struct{}
	freeOnce    sync.Once
}

// stubCap releases a stub that ignores its context even when the gateway
// under test never times it out, so a red test fails instead of hanging.
const stubCap = 4 * time.Second

func newTimedServer() *timedServer {
	s := &timedServer{release: make(chan struct{}), done: make(chan struct{})}
	time.AfterFunc(stubCap, s.free)
	return s
}

// free lets a stub that ignores its context return.
func (s *timedServer) free() {
	s.freeOnce.Do(func() { close(s.release) })
}

func (s *timedServer) ListTools(context.Context) ([]capability.CapabilityID, error) {
	return []capability.CapabilityID{credActTool}, nil
}

func (s *timedServer) CallTool(ctx context.Context, c domain.CallContract, tool capability.CapabilityID, params map[string]any) (environment.ActionResult, error) {
	if tool == domain.ToolPassEnded || tool == domain.ToolObjectiveEnded {
		dl, ok := ctx.Deadline()
		s.mu.Lock()
		s.signalDL, s.signalHasDL = dl, ok
		s.mu.Unlock()
		return environment.ActionResult{Success: true}, nil
	}
	defer close(s.done)
	dl, ok := ctx.Deadline()
	s.mu.Lock()
	s.deadline, s.hasDeadline = dl, ok
	s.calls++
	s.mu.Unlock()
	if s.panics {
		panic("the pack fell over mid-call")
	}
	if s.honour {
		// release is only the stub's own cap, for a context that never ends.
		select {
		case <-ctx.Done():
			s.mu.Lock()
			s.ctxEndedAt, s.ctxEndErr = time.Now(), ctx.Err()
			s.mu.Unlock()
			if s.linger {
				<-s.release
			}
		case <-s.release:
		}
	} else {
		<-s.release
	}
	// A pack still running writes into what it was handed; a gateway that
	// shared the caller's map with it would race here.
	if params != nil {
		params["late_write"] = "written by the pack after it was released"
	}
	var verr error
	if s.verifier != nil {
		verr = s.verifier.VerifyCall(context.Background(), c, tool)
	}
	s.mu.Lock()
	s.ctxErrAtEnd = ctx.Err()
	s.lateVerify = verr
	s.mu.Unlock()
	return s.result, s.err
}

func (s *timedServer) seen() (time.Time, bool, error, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deadline, s.hasDeadline, s.ctxErrAtEnd, s.lateVerify
}

// timed is a harness whose gateway serves server with a fake issuer and the
// 2 s call timeout.
func timed(t *testing.T, server *timedServer) (harness, *fakeIssuer) {
	t.Helper()
	h := newHarness(true)
	issuer := &fakeIssuer{}
	h.gw.WithCredentials(issuer, callTimeout)
	if err := h.gw.ServePack(context.Background(), "software", server); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}
	return h, issuer
}

func actingCall() Call {
	call := contractCall()
	call.Capability = string(credActTool)
	call.Params = map[string]any{"paths": []string{"internal/x.go"}}
	return call
}

// waitDone waits for the stub to return, so a test never ends with it running.
func waitDone(t *testing.T, s *timedServer) {
	t.Helper()
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stub pack never returned")
	}
}

func TestThePacksContextEndsATenthBeforeTheTimeout(t *testing.T) {
	server := newTimedServer()
	server.honour = true
	h, _ := timed(t, server)

	start := time.Now()
	_, _ = h.gw.Call(context.Background(), actingCall(), notInProcess(t))
	waitDone(t, server)

	deadline, ok, _, _ := server.seen()
	if !ok {
		t.Fatal("the pack's context carries no deadline; the call timeout must bound it")
	}
	got := deadline.Sub(start)
	if got < packDeadline-slack || got > packDeadline+slack {
		t.Errorf("the pack's deadline is %s after the call, want about %s (the %s timeout less a tenth of it)", got, packDeadline, callTimeout)
	}
	if got >= callTimeout {
		t.Errorf("the pack's deadline %s is not before the timeout %s; a pack that honours it could not answer in time", got, callTimeout)
	}
}

func TestAPackThatHonoursItsContextReturnsItsOwnResultInsideTheTimeout(t *testing.T) {
	server := newTimedServer()
	server.honour = true
	server.result = environment.ActionResult{
		Success:    false,
		Error:      "the coding agent was cut at its deadline",
		StateDelta: map[string]any{"salvage_branch": "karakuri/salvage-action-9", "salvage_sha": "abc123"},
	}
	server.err = errors.New("the coding agent was cut at its deadline")
	h, _ := timed(t, server)

	start := time.Now()
	result, err := h.gw.Call(context.Background(), actingCall(), notInProcess(t))
	elapsed := time.Since(start)
	waitDone(t, server)

	if elapsed >= callTimeout {
		t.Errorf("the call took %s; a pack that honours its context answers inside the %s timeout", elapsed, callTimeout)
	}
	if err == nil || !strings.Contains(err.Error(), "cut at its deadline") {
		t.Errorf("err = %v, want the pack's own error", err)
	}
	if result.StateDelta["salvage_branch"] != "karakuri/salvage-action-9" {
		t.Errorf("result = %+v; the pack's own result, naming its salvage branch, must reach the caller", result)
	}
}

func TestAPackThatIgnoresItsContextFailsAtTheTimeout(t *testing.T) {
	server := newTimedServer()
	server.result = environment.ActionResult{Success: true, StateDelta: map[string]any{"late": "a result nobody waits for"}}
	h, issuer := timed(t, server)
	call := actingCall()
	defer func() {
		server.free()
		waitDone(t, server)
	}()

	start := time.Now()
	result, err := h.gw.Call(context.Background(), call, notInProcess(t))
	elapsed := time.Since(start)

	if elapsed < callTimeout-slack || elapsed > callTimeout+slack {
		t.Errorf("the call returned after %s, want at the %s timeout", elapsed, callTimeout)
	}
	if result.Success {
		t.Errorf("result = %+v; a call that outlived its timeout must fail", result)
	}
	if err == nil {
		t.Fatal("a call that outlived its timeout returned no error")
	}
	for _, want := range []string{"software", string(credActTool), callTimeout.String()} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, want it to name %q (the pack, the tool and the timeout)", err, want)
		}
	}

	issues, revokes := issuer.snapshot()
	if len(issues) != 1 {
		t.Fatalf("issued %d credentials, want one", len(issues))
	}
	if len(revokes) != 1 || revokes[0] != issues[0].cred.ID {
		t.Errorf("revoked %v when the call timed out, want exactly its credential %q", revokes, issues[0].cred.ID)
	}
	if rows := h.store.saved(); len(rows) != 1 {
		t.Errorf("audit rows = %d at the timeout, want exactly one", len(rows))
	}
	if events := h.ledger.recorded(); len(events) != 1 {
		t.Errorf("cost entries = %d at the timeout, want exactly one", len(events))
	}
}

func TestWhatAPackReturnsAfterTheTimeoutIsDropped(t *testing.T) {
	server := newTimedServer()
	server.result = environment.ActionResult{Success: true, StateDelta: map[string]any{"late": "a result nobody waits for"}}
	h, issuer := timed(t, server)
	call := actingCall()

	_, err := h.gw.Call(context.Background(), call, notInProcess(t))
	if err == nil {
		t.Error("a call that outlived its timeout returned no error")
	}
	rowsAtTimeout := h.store.saved()

	server.free()
	waitDone(t, server)
	// Let anything the late return would set off happen before counting.
	time.Sleep(100 * time.Millisecond)

	rows := h.store.saved()
	if len(rows) != 1 {
		t.Fatalf("audit rows = %d after the pack's late return, want still exactly one", len(rows))
	}
	if len(rowsAtTimeout) == 1 && rows[0].PayloadJSON != rowsAtTimeout[0].PayloadJSON {
		t.Errorf("the audit row changed after the timeout:\n%s\nthen\n%s", rowsAtTimeout[0].PayloadJSON, rows[0].PayloadJSON)
	}
	if strings.Contains(rows[0].PayloadJSON, "nobody waits for") || strings.Contains(rows[0].PayloadJSON, "late_write") {
		t.Errorf("the audit row %s carries what the pack returned or wrote after the timeout", rows[0].PayloadJSON)
	}
	if events := h.ledger.recorded(); len(events) != 1 {
		t.Errorf("cost entries = %d after the pack's late return, want still exactly one", len(events))
	}
	if issues, revokes := issuer.snapshot(); len(issues) != 1 || len(revokes) != 1 {
		t.Errorf("issued %d and revoked %d credentials, want one each", len(issues), len(revokes))
	}
	// Read under -race: a pack that shared this map with the caller wrote it
	// from its own goroutine.
	if _, ok := call.Params["late_write"]; ok {
		t.Error("the pack's late write reached the caller's params; the pack must get a copy")
	}
}

func TestAPackCallAfterTheTimeoutIsRefusedBecauseItsCredentialWasRevoked(t *testing.T) {
	key, err := jwt.NewHMACKey("k1", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	keys, err := jwt.NewKeyring(key)
	if err != nil {
		t.Fatalf("keyring: %v", err)
	}
	// A frozen clock keeps the credential unexpired, so a refusal can only be
	// its revocation.
	frozen := time.Now()
	issuer := delegation.NewIssuer(auth.NewMemoryStore(), keys, auth.TokenConfig{Issuer: "karakuri", Audience: "karakuri-api"}, nil).
		WithClock(func() time.Time { return frozen })

	server := newTimedServer()
	server.verifier = issuer
	h := newHarness(true)
	h.gw.WithCredentials(issuer, callTimeout)
	if err := h.gw.ServePack(context.Background(), "software", server); err != nil {
		t.Fatalf("serve the pack: %v", err)
	}

	if _, err := h.gw.Call(context.Background(), actingCall(), notInProcess(t)); err == nil {
		t.Error("a call that outlived its timeout returned no error")
	}
	server.free()
	waitDone(t, server)

	_, _, _, lateVerify := server.seen()
	if lateVerify == nil {
		t.Fatal("the pack's credential still verified after the call timed out; it must be revoked at the timeout")
	}
	if !strings.Contains(lateVerify.Error(), "not live") {
		t.Errorf("the late call was refused with %q, want the revocation (not live)", lateVerify)
	}
}

func TestACancelledCallerStillGetsThePacksAnswerUntilTheTimeout(t *testing.T) {
	server := newTimedServer()
	server.honour = true
	server.linger = true
	server.result = environment.ActionResult{
		Success:    false,
		Error:      "stopped",
		StateDelta: map[string]any{"process_group_exited": true},
	}
	server.err = errors.New("stopped")
	h, _ := timed(t, server)

	ctx, cancel := context.WithCancel(context.Background())
	const stopAt, answerAt = 100 * time.Millisecond, 600 * time.Millisecond
	go func() {
		time.Sleep(stopAt)
		cancel()
		time.Sleep(answerAt - stopAt)
		server.free()
	}()
	defer cancel()

	start := time.Now()
	result, _ := h.gw.Call(ctx, actingCall(), notInProcess(t))
	elapsed := time.Since(start)
	waitDone(t, server)

	server.mu.Lock()
	endedAt, endErr := server.ctxEndedAt, server.ctxEndErr
	server.mu.Unlock()
	if endedAt.IsZero() {
		t.Fatal("the pack's context never ended; the caller's stop must reach the pack")
	}
	if !errors.Is(endErr, context.Canceled) {
		t.Errorf("the pack's context ended with %v, want context.Canceled: the stop, not the deadline, must end it", endErr)
	}
	if at := endedAt.Sub(start); at > stopAt+slack {
		t.Errorf("the pack's context ended %s after the call, want promptly at the stop (%s), well before its %s deadline", at, stopAt, packDeadline)
	}
	if elapsed < answerAt-slack/3 {
		t.Errorf("the call returned after %s, before the pack answered at %s; a stop must still wait for the pack's answer", elapsed, answerAt)
	}
	if elapsed >= callTimeout {
		t.Errorf("the call returned after %s, not when the pack answered at %s", elapsed, answerAt)
	}
	if result.StateDelta["process_group_exited"] != true {
		t.Errorf("result = %+v; the pack's answer, saying whether the agent's process group exited, must reach the caller", result)
	}
}

func TestACancelledCallToAPackThatIgnoresTheCancelFailsAtTheTimeoutNotBefore(t *testing.T) {
	server := newTimedServer()
	server.result = environment.ActionResult{Success: true}
	h, _ := timed(t, server)
	defer func() {
		server.free()
		waitDone(t, server)
	}()

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	defer cancel()

	start := time.Now()
	result, err := h.gw.Call(ctx, actingCall(), notInProcess(t))
	elapsed := time.Since(start)

	if elapsed < callTimeout-slack || elapsed > callTimeout+slack {
		t.Errorf("the call returned after %s, want at the %s timeout: the cancel alone does not end the wait", elapsed, callTimeout)
	}
	if result.Success || err == nil {
		t.Errorf("result = %+v, err = %v; a call that outlived its timeout must fail", result, err)
	}
}

func TestAPackThatPanicsFailsTheCallAndDoesNotTakeTheServerDown(t *testing.T) {
	server := newTimedServer()
	server.panics = true
	h, issuer := timed(t, server)

	var result environment.ActionResult
	var err error
	escaped := func() (p any) {
		defer func() { p = recover() }()
		result, err = h.gw.Call(context.Background(), actingCall(), notInProcess(t))
		return nil
	}()

	if escaped != nil {
		t.Fatalf("the pack's panic reached the caller: %v", escaped)
	}
	if result.Success || err == nil {
		t.Errorf("result = %+v, err = %v; a pack that panics fails the call", result, err)
	}
	if rows := h.store.saved(); len(rows) != 1 {
		t.Errorf("audit rows = %d, want exactly one for the failed call", len(rows))
	}
	if _, revokes := issuer.snapshot(); len(revokes) != 1 {
		t.Errorf("revoked %d credentials after the panic, want one", len(revokes))
	}
}

func TestLifecycleSignalsKeepTheirOwnTimeout(t *testing.T) {
	server := newTimedServer()
	server.honour = true
	h, _ := timed(t, server)
	call := actingCall()
	_, _ = h.gw.Call(context.Background(), call, notInProcess(t))
	waitDone(t, server)

	start := time.Now()
	h.gw.PassEnded(context.Background(), domain.CallContract{TenantID: call.TenantID, TwinID: call.TwinID, ObjectiveID: call.ObjectiveID, LoopID: call.LoopID, Pass: call.Pass})

	server.mu.Lock()
	dl, ok := server.signalDL, server.signalHasDL
	server.mu.Unlock()
	if !ok {
		t.Fatal("the signal's context carries no deadline")
	}
	if got := dl.Sub(start); got < signalTimeout-slack || got > signalTimeout+slack {
		t.Errorf("the signal's deadline is %s away, want signalTimeout %s, not the call timeout", got, signalTimeout)
	}
}

// The audit row at the timeout says the call failed.
func TestTheAuditRowOfATimedOutCallRecordsAFailure(t *testing.T) {
	server := newTimedServer()
	h, _ := timed(t, server)
	defer func() {
		server.free()
		waitDone(t, server)
	}()

	_, _ = h.gw.Call(context.Background(), actingCall(), notInProcess(t))

	rows := h.store.saved()
	if len(rows) != 1 {
		t.Fatalf("audit rows = %d, want one", len(rows))
	}
	if rows[0].Success {
		t.Error("the audit row of a timed-out call records a success")
	}
	var payload struct {
		Result environment.ActionResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(rows[0].PayloadJSON), &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if payload.Result.Error == "" {
		t.Errorf("the audit row's result %+v says nothing about the timeout", payload.Result)
	}
}
