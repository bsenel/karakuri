// Package gateway is the one path every tool call takes (ADR 028, Phase 39
// step 1). The reasoning loop hands each routed action to Gateway.Call, which
// charges the capability quota, runs the call, writes its audit row and
// records its cost in one place, and returns the result with its provenance
// as the call set it.
package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/bsenel/karakuri/internal/core/environment"
	"github.com/bsenel/karakuri/internal/platform/storage"
	karakuriquota "github.com/bsenel/karakuri/internal/quota"
	"github.com/bsenel/karakuri/quota"
	"github.com/bsenel/karakuri/quota/cost"
)

// Caller names who made a call, so the audit row can say which door it came
// through.
type Caller string

const (
	// CallerLoop is the reasoning loop's act step.
	CallerLoop Caller = "loop"
	// CallerMCP is a tool call on the served MCP surface.
	CallerMCP Caller = "mcp"
)

// quotaExhausted is the refusal text a call the capability quota stops
// carries, the words stepAct has always written.
const quotaExhausted = "capability quota exhausted for the day"

// Call is one tool call as the gateway sees it. The fields after Params are
// what only the caller knows: the gateway copies them into the audit row
// without interpreting them.
type Call struct {
	Caller      Caller
	TwinID      string
	ObjectiveID string
	AgentID     string
	// Capability is the capability or tool name the call invokes.
	Capability string
	// ChangesOutside is the capability's declaration of that name, which the
	// caller reads for the gateway: only such a call that the gateway's
	// timeout cuts has an unknown outcome.
	ChangesOutside bool
	// EnvID is the environment or adapter that runs the call; empty when
	// nothing could take it.
	EnvID string
	// Unrouted is set by the caller when no environment of the objective took
	// the action. The gateway then runs perform, which states the failure: no
	// pack is called, even one whose server lists the capability, and no
	// credential is issued. The call is charged and audited as any other.
	Unrouted bool
	// Params is read after the call runs, so an entry the call adds (a
	// workspace path) reaches the audit row.
	Params map[string]any

	// LoopID names the loop in the quota log lines.
	LoopID string
	// Index is the action's position in its plan, keeping row IDs written in
	// the same nanosecond apart.
	Index int
	// RoutedBy records which rule picked the environment.
	RoutedBy   string
	Confidence float64
	// Stamp adds the caller's provenance to a row and its payload before the
	// row is saved. Nil adds nothing.
	Stamp func(row *storage.ToolEvent, payload map[string]any)

	// The call contract's fields not named above (ADR 028 section b), sent to
	// a pack's server with the call.
	TenantID string
	Pass     int
	ActionID string
	Bounds   agent.AuthorityBounds

	// TenantErr is set when the caller could not tell the call's tenant. The
	// call then goes nowhere, neither to a pack's server nor to perform: the
	// empty tenant is served with the deployment's own secret, so the call
	// fails with this error, audited and charged like any failed action.
	TenantErr error

	// AroundPack, when set, wraps a call the gateway routes to a pack's
	// server, so the caller traces it and names it for a stop as it does the
	// work perform runs itself. Nil wraps nothing.
	AroundPack func(ctx context.Context, run Perform) (environment.ActionResult, error)

	// InOrder, when set, runs the call's audit row and cost entry through it,
	// so a caller that runs several calls at once can have their rows written
	// in the order it chooses (Phase 48 step 2). Unset, they are written at
	// once.
	InOrder func(write func())
}

// ServePack routes calls for the tools a pack's server lists to that server,
// with the call contract, instead of the in-process implementation. An acting
// tool the server lists is routed too (Phase 39 step 4): the loop provisions
// nothing for it, and the pack keeps its files on the call's identifiers.
func (g *Gateway) ServePack(ctx context.Context, packID string, server domain.PackServer) error {
	tools, err := server.ListTools(ctx)
	if err != nil {
		return fmt.Errorf("gateway: list the tools of pack %s: %w", packID, err)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.packs == nil {
		g.packs = make(map[string]string)
		g.servers = make(map[string]domain.PackServer)
	}
	g.servers[packID] = server
	for _, tool := range tools {
		g.packs[string(tool)] = packID
	}
	return nil
}

// Serves reports whether a server is registered for the pack packID. A pack
// with one has no in-process path left (ADR 028 section b): the loop asks with
// the domain of the environment an action resolved to and runs none of that
// pack's environments' Act itself.
func (g *Gateway) Serves(packID string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	_, ok := g.servers[packID]
	return ok
}

// Server is the server registered for the pack packID, for a caller that asks
// the pack about itself rather than calling it for a twin (Phase 39 step 7).
// A call made on it directly does not pass through Call, so it is neither
// charged nor audited and the gateway's call timeout does not bound it.
func (g *Gateway) Server(packID string) (domain.PackServer, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	server, ok := g.servers[packID]
	return server, ok
}

// packOf names the pack whose server serves tool, empty when none does.
func (g *Gateway) packOf(tool string) string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.packs[tool]
}

// servedBy wraps perform so a call for a tool a pack's server serves goes to
// that server with the call contract. A result that states no trust is third
// party: the gateway cannot tell who wrote a pack's text, and taking it as the
// operator's would let it steer the loop (AGENTS.md rule 9).
//
// With an issuer set, each call made for a twin gets its own credential for its
// contract, tool and the gateway's timeout, on the contract's Credential,
// revoked when the call ends however it ends (Phase 39 step 6). An issue
// failure fails the call and the pack is not called. A call with no twin
// carries no credential, since one is scoped to a twin; the pack is still
// called, its reads answer and its acting tools refuse the call themselves.
// issued receives the credential for the audit row. The same timeout bounds
// the call itself; see bounded.
func (g *Gateway) servedBy(call Call, perform Perform, issued *domain.CallCredential) Perform {
	g.mu.RLock()
	packID, ok := g.packs[call.Capability]
	server := g.servers[packID]
	g.mu.RUnlock()
	if !ok {
		return perform
	}
	contract := domain.CallContract{
		TenantID:    call.TenantID,
		TwinID:      call.TwinID,
		ObjectiveID: call.ObjectiveID,
		LoopID:      call.LoopID,
		Pass:        call.Pass,
		ActionID:    call.ActionID,
		Bounds:      call.Bounds,
	}
	tool := capability.CapabilityID(call.Capability)
	return func(ctx context.Context) (environment.ActionResult, error) {
		// calledBy keeps the contract without the credential: a lifecycle
		// signal acts on nothing and carries none.
		g.calledBy(contract, packID)
		if g.credentials != nil && contract.TwinID != "" {
			cred, err := g.credentials.IssueCall(ctx, contract, tool, g.callTimeout)
			if err != nil {
				return environment.ActionResult{}, fmt.Errorf("gateway: issue the credential of a call to pack %s: %w", packID, err)
			}
			defer g.credentials.RevokeCall(cred.ID)
			*issued = cred
			contract.Credential = cred.Token
		}
		run := func(ctx context.Context) (environment.ActionResult, error) {
			return g.bounded(ctx, server, packID, contract, tool, call.Params, call.ChangesOutside)
		}
		var result environment.ActionResult
		var err error
		if call.AroundPack != nil {
			result, err = call.AroundPack(ctx, run)
		} else {
			result, err = run(ctx)
		}
		if result.Trust == "" {
			result.Trust = environment.TrustThirdParty
		}
		return result, err
	}
}

// packAnswer is what a pack's server returned for one call.
type packAnswer struct {
	result environment.ActionResult
	err    error
}

// packGrace caps how long before the call timeout the pack's own deadline
// falls: a tenth of the timeout, at most packGrace, is left for the pack's
// answer to come back once its context ended.
const packGrace = 30 * time.Second

// bounded calls the pack within the gateway's call timeout (Phase 39 step 6).
//
// The pack runs in its own goroutine on a copy of params, with a deadline the
// smaller of a tenth of the timeout and packGrace before it, so a pack that
// honours its context answers in time with its own result. The pack's context
// derives from the caller's, so a stop, a pause or a stop-all reaches a running
// coding agent at once (Phase 37). The caller's cancellation does not end the
// wait: a coding agent cut by a stop still reports whether its process group
// exited and where its edits went, and only the timeout ends the call. At the timeout
// the call fails, its outcome unknown when changesOutside says the tool may
// have changed something; the pack's late answer goes to a buffered channel
// nobody reads, so its goroutine does not block for ever. With no timeout set
// the pack gets the caller's context and the wait is unbounded.
func (g *Gateway) bounded(ctx context.Context, server domain.PackServer, packID string, contract domain.CallContract, tool capability.CapabilityID, params map[string]any, changesOutside bool) (environment.ActionResult, error) {
	timeout := g.callTimeout
	packCtx := ctx
	cancel := context.CancelFunc(func() {})
	var expired <-chan time.Time
	if timeout > 0 {
		packCtx, cancel = context.WithTimeout(ctx, timeout-min(timeout/10, packGrace))
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		expired = timer.C
	}
	// A copy, because a pack still running after the timeout would otherwise
	// write into the caller's map, which concurrent calls may share. What a
	// pack adds to it stays with the pack.
	sent := maps.Clone(params)
	answers := make(chan packAnswer, 1)
	go func() {
		defer cancel()
		var a packAnswer
		defer func() {
			if p := recover(); p != nil {
				a = packAnswer{err: fmt.Errorf("gateway: pack %s panicked on %s: %v", packID, tool, p)}
			}
			answers <- a
		}()
		a.result, a.err = server.CallTool(packCtx, contract, tool, sent)
	}()

	select {
	case a := <-answers:
		return a.result, a.err
	case <-expired:
		err := fmt.Errorf("gateway: pack %s did not answer %s within the %s call timeout", packID, tool, timeout)
		slog.Warn("gateway: pack call timed out", "pack", packID, "tool", string(tool), "timeout", timeout.String())
		return environment.ActionResult{Success: false, Error: err.Error(), OutcomeUnknown: changesOutside}, err
	}
}

// signalTimeout bounds one lifecycle signal, so a pack that hangs on one does
// not hold the pass or the stop that sent it.
const signalTimeout = 10 * time.Second

// objectiveKey and passKey name what a lifecycle signal ends, from the
// orchestrator's own identifiers. They leave the tenant out: an objective ID
// is unique in the deployment, and a signal is sent with the contract its
// calls carried, so it reaches the pack under the tenant the call named even
// when the twin's membership changed or became unreadable since.
func objectiveKey(c domain.CallContract) string {
	return c.TwinID + "|" + c.ObjectiveID
}

func passKey(c domain.CallContract) string {
	return fmt.Sprintf("%s|%s|%d", objectiveKey(c), c.LoopID, c.Pass)
}

// calledBy records that the pack packID was called for the contract's pass
// and objective, so their ends reach it.
func (g *Gateway) calledBy(c domain.CallContract, packID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.calledInPass == nil {
		g.calledInPass = make(map[string]map[string]domain.CallContract)
		g.calledForObjective = make(map[string]map[string]domain.CallContract)
	}
	pk := passKey(c)
	if g.calledInPass[pk] == nil {
		g.calledInPass[pk] = make(map[string]domain.CallContract)
	}
	// What names the pass, without the call's action and bounds.
	g.calledInPass[pk][packID] = domain.CallContract{
		TenantID: c.TenantID, TwinID: c.TwinID, ObjectiveID: c.ObjectiveID, LoopID: c.LoopID, Pass: c.Pass,
	}
	ok := objectiveKey(c)
	if g.calledForObjective[ok] == nil {
		g.calledForObjective[ok] = make(map[string]domain.CallContract)
	}
	// An objective called under two tenants is signalled with the last one;
	// the pack's expiry by age releases what it kept under the other.
	g.calledForObjective[ok][packID] = domain.CallContract{
		TenantID: c.TenantID, TwinID: c.TwinID, ObjectiveID: c.ObjectiveID,
	}
}

// PassEnded tells every pack called during the pass that pass names (its
// objective, loop and pass) that the pass ended, as domain.ToolPassEnded with
// the orchestrator's own identifiers (Phase 39 step 4). Best effort: a pack
// that fails to take the signal is logged, not retried, and fails nothing. A
// signal is the gateway's own message, so it is neither charged nor audited.
func (g *Gateway) PassEnded(ctx context.Context, pass domain.CallContract) {
	pk := passKey(pass)
	g.mu.Lock()
	called := g.calledInPass[pk]
	delete(g.calledInPass, pk)
	g.mu.Unlock()
	for packID, contract := range called {
		g.signal(ctx, packID, contract, domain.ToolPassEnded)
	}
}

// ObjectiveEnded tells every pack called for the objective that objective
// names that it ended or was cancelled, as domain.ToolObjectiveEnded (Phase 39
// step 4), and forgets the objective's passes, which its end releases too.
// Best effort, like PassEnded.
func (g *Gateway) ObjectiveEnded(ctx context.Context, objective domain.CallContract) {
	ok := objectiveKey(objective)
	g.mu.Lock()
	called := g.calledForObjective[ok]
	delete(g.calledForObjective, ok)
	for pk := range g.calledInPass {
		if strings.HasPrefix(pk, ok+"|") {
			delete(g.calledInPass, pk)
		}
	}
	g.mu.Unlock()
	for packID, contract := range called {
		g.signal(ctx, packID, contract, domain.ToolObjectiveEnded)
	}
}

// signal sends one lifecycle signal to one pack, once, on a context the
// caller's cancellation does not cut (a stop is what ends an objective) and
// signalTimeout bounds.
func (g *Gateway) signal(ctx context.Context, packID string, contract domain.CallContract, kind capability.CapabilityID) {
	g.mu.RLock()
	server := g.servers[packID]
	g.mu.RUnlock()
	if server == nil {
		return
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), signalTimeout)
	defer cancel()
	if _, err := server.CallTool(sctx, contract, kind, nil); err != nil {
		slog.Warn("a pack did not take a lifecycle signal; not retried",
			"pack", packID, "signal", string(kind), "objective", contract.ObjectiveID,
			"loop", contract.LoopID, "pass", contract.Pass, "err", err)
	}
}

// Perform is the work behind a call: the environment's Act, or the served
// tool's implementation.
type Perform func(ctx context.Context) (environment.ActionResult, error)

// QuotaRefusal is the error a call the capability quota stopped returns. It
// carries the decision so the caller can report the pressure it saw.
type QuotaRefusal struct {
	Decision quota.Decision
}

func (*QuotaRefusal) Error() string { return quotaExhausted }

// Gateway applies quota, audit and cost to every tool call.
type Gateway struct {
	store storage.StorageAdapter
	quota karakuriquota.Deps
	costs *karakuriquota.Recorder

	// packs maps a tool to the pack that serves it, and servers a pack to its
	// server (Phase 39 step 3).
	mu      sync.RWMutex
	packs   map[string]string
	servers map[string]domain.PackServer
	// calledInPass and calledForObjective record which packs a pass and an
	// objective called, by passKey and objectiveKey, so their ends reach those
	// packs and no other (Phase 39 step 4).
	calledInPass       map[string]map[string]domain.CallContract
	calledForObjective map[string]map[string]domain.CallContract

	// credentials mints the credential of each routed call, valid for
	// callTimeout (Phase 39 step 6). Nil sends none.
	credentials CallCredentials
	callTimeout time.Duration
}

// New builds a gateway over the audit store, the quota dependencies and the
// cost recorder.
func New(store storage.StorageAdapter, quota karakuriquota.Deps, costs *karakuriquota.Recorder) *Gateway {
	return &Gateway{store: store, quota: quota, costs: costs}
}

// Call runs one tool call through the gateway.
//
// A call on the served MCP surface for a tool a pack's server serves runs
// nothing and gets no credential: it fails, audited like any failed call.
// An Unrouted call runs perform alone: no pack is called and no credential is
// issued.
// A call the capability quota refuses never runs, writes no row and records
// no cost; its result says why and its error is a *QuotaRefusal. Every other
// call, including one perform reports as failed, writes exactly one audit row
// (and a bounds row when the result carries a violation) and one cost entry.
func (g *Gateway) Call(ctx context.Context, call Call, perform Perform) (environment.ActionResult, error) {
	// Before the call rather than after, because the point of the tier is to
	// stop a misconfigured watcher hammering an external service: most
	// capabilities reach GitHub or Linear, and a charge levied afterwards
	// would have already made the call.
	if dec, ok := g.allowCapability(ctx, call); !ok {
		return environment.ActionResult{Success: false, Error: quotaExhausted}, &QuotaRefusal{Decision: dec}
	}

	var result environment.ActionResult
	var err error
	var cred domain.CallCredential
	switch {
	case call.TenantErr != nil:
		err = call.TenantErr
	case call.Unrouted:
		result, err = perform(ctx)
	case call.Caller == CallerMCP && g.packOf(call.Capability) != "":
		// A delegated agent does not reach a pack's tools (ADR 028 section
		// b): the reasoning loop is their one caller, so the call goes
		// nowhere and no credential is issued for it.
		err = fmt.Errorf("gateway: %s is a pack's tool, which the served MCP surface does not reach; only the reasoning loop calls it", call.Capability)
	default:
		result, err = g.servedBy(call, perform, &cred)(ctx)
	}
	if err != nil {
		// What the call reported beside its error stays: a coding agent
		// refused for quota still names the salvage ref its edits went to
		// (Phase 40 step 8).
		result.Success = false
		if result.Error == "" {
			result.Error = err.Error()
		}
	}
	// A result that cannot say whether its write happened never counts as a
	// success, whatever else it claims (Phase 55).
	if result.OutcomeUnknown {
		result.Success = false
	}

	record := func() {
		g.audit(ctx, call, result, cred)

		// Attributed to the objective rather than the twin, because "which piece
		// of work spent this" is the question a bill prompts; the twin is still
		// the subject that pays. A call made for no objective (a served MCP read)
		// leaves the type empty, which the recorder attributes to the subject.
		resourceType := "objective"
		if call.ObjectiveID == "" {
			resourceType = ""
		}
		g.costs.Record(ctx, karakuriquota.Spend{
			TwinID:       call.TwinID,
			ResourceType: resourceType,
			ResourceID:   call.ObjectiveID,
			Provider:     call.EnvID,
			Units:        1,
			UnitKind:     cost.UnitCalls,
		})
	}
	if call.InOrder != nil {
		call.InOrder(record)
	} else {
		record()
	}

	return result, err
}

// allowCapability charges the twin's daily allowance for one capability and
// reports whether the call may run, with the decision behind a refusal.
//
// It fails open, like every other limiter here: a counter that cannot be read
// must not stop work that is otherwise fine, because a quota backend outage
// turning into a halted loop does more damage than the calls it would have
// bounded.
func (g *Gateway) allowCapability(ctx context.Context, call Call) (quota.Decision, bool) {
	if g.quota.Backend == nil || call.TwinID == "" || call.Capability == "" {
		return quota.Decision{}, true
	}
	dec, err := g.quota.TakeCapability(ctx, call.TwinID, call.Capability, time.Now())
	if err != nil {
		slog.Error("capability quota could not be read; allowing the action",
			"twin", call.TwinID, "capability", call.Capability, "loop", call.LoopID, "err", err)
		return dec, true
	}
	if dec.Allowed {
		return dec, true
	}
	slog.Warn("capability quota exhausted; skipping the action",
		"twin", call.TwinID, "capability", call.Capability, "loop", call.LoopID,
		"limit", dec.Limit, "reset_at", dec.ResetAt)
	return dec, false
}

// audit writes the call's row and, when the result carries one, its bounds
// violation row of the refusal kind (Phase 40 step 3). A call sent with a
// credential names it by ID and expiry, never by token (Phase 39 step 6).
func (g *Gateway) audit(ctx context.Context, call Call, result environment.ActionResult, cred domain.CallCredential) {
	// routed_by records which rule picked the environment, because "the pack
	// said so" and "the model said so" are different claims about the same
	// successful action.
	payload := map[string]any{
		"caller": string(call.Caller),
		"params": call.Params,
		"result": result,
	}
	if call.RoutedBy != "" {
		payload["routed_by"] = call.RoutedBy
	}
	if cred.ID != "" {
		payload["credential"] = map[string]any{"id": cred.ID, "expires_at": cred.ExpiresAt}
	}
	row := storage.ToolEvent{
		ID:          fmt.Sprintf("te-%d-%d", time.Now().UnixNano(), call.Index),
		Kind:        storage.ToolEventExecute, // what storage would default it to
		ObjectiveID: call.ObjectiveID,
		AgentID:     call.AgentID,
		Capability:  call.Capability,
		Adapter:     call.EnvID,
		Success:     result.Success,
		Confidence:  call.Confidence,
		CreatedAt:   time.Now().UTC(),

		OutcomeUnknown: result.OutcomeUnknown,
		HeadMoved:      result.HeadMoved,
	}
	g.save(ctx, call, row, payload)

	v := result.BoundsViolation
	if v == nil {
		return
	}
	g.save(ctx, call, storage.ToolEvent{
		ID:               fmt.Sprintf("audit-%d-%d", time.Now().UnixNano(), call.Index),
		ObjectiveID:      call.ObjectiveID,
		AgentID:          call.AgentID,
		Capability:       call.Capability,
		Adapter:          call.EnvID,
		Success:          false,
		Confidence:       call.Confidence,
		Kind:             storage.ToolEventRefusal,
		EscalationReason: v.Reason,
		BoundsViolation:  true,
		CreatedAt:        time.Now().UTC(),
	}, map[string]any{
		"capability": call.Capability,
		"env_id":     call.EnvID,
		"refs":       v.Refs,
	})
}

// save stamps the caller's provenance on a row and saves it. Best effort, as
// the loop's rows always were: a failed audit write does not undo the call.
func (g *Gateway) save(ctx context.Context, call Call, row storage.ToolEvent, payload map[string]any) {
	if call.Stamp != nil {
		call.Stamp(&row, payload)
	}
	payloadJSON, _ := json.Marshal(payload)
	row.PayloadJSON = string(payloadJSON)
	_ = g.store.SaveToolEvent(ctx, row)
}

// CallCredentials mints and revokes the credential of one pack call (Phase 39
// step 6); delegation.Issuer implements it.
type CallCredentials interface {
	IssueCall(ctx context.Context, call domain.CallContract, tool capability.CapabilityID, timeout time.Duration) (domain.CallCredential, error)
	RevokeCall(id string)
}

// WithCredentials hands the gateway the issuer of the credential it sends with
// every call it routes to a pack's server, valid for timeout.
func (g *Gateway) WithCredentials(c CallCredentials, timeout time.Duration) *Gateway {
	g.credentials = c
	g.callTimeout = timeout
	return g
}
