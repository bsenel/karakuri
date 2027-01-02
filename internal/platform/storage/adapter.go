package storage

import (
	"context"
	"time"

	coreagent "github.com/bsenel/karakuri/internal/core/agent"
	"github.com/bsenel/karakuri/internal/core/checkpoint"
	"github.com/bsenel/karakuri/internal/core/container"
	"github.com/bsenel/karakuri/internal/core/digest"
	coreloop "github.com/bsenel/karakuri/internal/core/loop"
	"github.com/bsenel/karakuri/internal/core/memory"
	"github.com/bsenel/karakuri/internal/core/objective"
	"github.com/bsenel/karakuri/internal/core/reconcile"
	"github.com/bsenel/karakuri/internal/core/twin"
	"github.com/bsenel/karakuri/internal/core/vfs"
)

// ScopeSelector selects rows by identity or by containment (Phase 17).
//
// It is the storage-shaped form of the scopes a principal's bindings cover:
// a binding on one twin contributes an ID, a binding on an org contributes a
// label, and a binding on "org:*" contributes a prefix. Translating patterns
// into these three lists is the caller's job (internal/auth.ListSelectors),
// because pattern grammar belongs to the auth module and SQL belongs here.
type ScopeSelector struct {
	// IDs names rows directly — a binding scoped "twin:abc".
	IDs []string

	// Labels names containers the row belongs to — "team:t_7f2a".
	Labels []string

	// LabelPrefixes covers a whole kind of container — a binding scoped
	// "org:*" contributes "org:". Rare, but supported so a filtered listing
	// cannot be narrower than the per-row check, which would show a 403 on a
	// list for a row the same principal can fetch by ID.
	LabelPrefixes []string
}

// Empty reports whether the selector matches nothing at all.
func (s ScopeSelector) Empty() bool {
	return len(s.IDs) == 0 && len(s.Labels) == 0 && len(s.LabelPrefixes) == 0
}

// TwinFilter filters twin list queries.
type TwinFilter struct {
	Kind   string
	Domain string
	Limit  int
	Offset int

	// Visible restricts the listing to what a principal may see. Nil means no
	// restriction — an unauthenticated internal caller, or a principal whose
	// grants cover everything.
	//
	// It is a pointer rather than an empty-means-everything value on purpose:
	// a principal with no grants at all must see nothing, and a filter that
	// widens to every row when its input is empty is how a listing leaks.
	Visible *ScopeSelector

	// Hidden removes rows an unconditional deny covers. Conditional denies
	// cannot appear here — whether one bites depends on the row — so a filtered
	// list is a narrowing and the per-resource check stays authoritative.
	Hidden ScopeSelector
}

// ObjectiveFilter filters objective list queries. TwinID and Status are the
// original query parameters; the scope fields mean what TwinFilter's do.
type ObjectiveFilter struct {
	TwinID string
	Status string
	// Mode narrows to oneshot or standing objectives. Empty matches both,
	// which is what every caller predating standing objectives wants.
	Mode string

	Visible *ScopeSelector
	Hidden  ScopeSelector
}

// LoopIteration is the storage DTO for loop step records.
type LoopIteration struct {
	ID          string
	ObjectiveID string
	Number      int
	Step        string
	InputJSON   string
	OutputJSON  string
	TokensUsed  int
	DurationMS  int64
	CreatedAt   time.Time
}

// ProceduralRecord is the storage DTO for procedural memory entries.
type ProceduralRecord struct {
	ID            string
	AgentID       string
	TwinID        string
	CapabilityID  string
	SuccessCount  int
	FailureCount  int
	AvgConfidence float64
	UpdatedAt     time.Time
}

// ToolEvent is the storage DTO for tool operation audit records.
// JSON tags align the wire shape with the frontend AuditEvent type
// (snake_case) so the /api/v1/audit response and the React /audit page
// share one schema.
type ToolEvent struct {
	ID          string  `json:"id"`
	ObjectiveID string  `json:"objective_id"`
	AgentID     string  `json:"agent_id,omitempty"`
	Capability  string  `json:"capability,omitempty"`
	Adapter     string  `json:"adapter,omitempty"`
	Success     bool    `json:"success"`
	Confidence  float64 `json:"confidence,omitempty"`
	PayloadJSON string  `json:"payload_json,omitempty"`
	// Audit fields (Phase 13). Default Kind is "execute"; escalation
	// records use "escalation" and human approvals use "approval".
	// Phase 13.5 adds "modification" + "rejection".
	Kind             string `json:"kind"`
	EscalationReason string `json:"escalation_reason,omitempty"`
	Approver         string `json:"approver,omitempty"`
	BoundsViolation  bool   `json:"bounds_violation,omitempty"`
	// OutcomeUnknown is set when the call was cut and its write may or may not
	// have happened (Phase 55).
	OutcomeUnknown bool `json:"outcome_unknown,omitempty"`
	// HeadMoved is set when the call was refused only because the head it was
	// made for had moved (EB-029).
	HeadMoved bool `json:"head_moved,omitempty"`
	// What produced the decision this row records (Phase 31). Provider and
	// Model are those of the call that drafted the plan, both empty when no
	// model did; TemplateID is the template the objective was created from;
	// AutonomyRung is the rung a standing run was started at, empty for a
	// one-shot run.
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	// AnsweredModel is the model id the response named, beside the requested
	// one in Model. Empty when the response named none.
	AnsweredModel string    `json:"answered_model,omitempty"`
	TemplateID    string    `json:"template_id,omitempty"`
	AutonomyRung  string    `json:"autonomy_rung,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// ToolEventKind enumerates the audit-relevant event types.
const (
	ToolEventExecute    = "execute"
	ToolEventEscalation = "escalation"
	ToolEventApproval   = "approval"
	// ToolEventModification (Phase 13.5) records a checkpoint resolved with
	// Decision.Choice = "modify". Payload carries the structured diff so
	// reviewers see what changed, not just that something changed.
	ToolEventModification = "modification"
	// ToolEventRejection (Phase 13.5) records a checkpoint resolved with
	// Decision.Choice = "reject". The loop terminates on this kind.
	ToolEventRejection = "rejection"
	// ToolEventAlreadyDelivered records a checkpoint resolved with
	// Decision.Choice = "already_delivered" (EB-002): neither an approval of
	// the plan nor a rejection of the work.
	ToolEventAlreadyDelivered = "already_delivered"
	// ToolEventAuthzDenied (Phase 14) records an API request refused by RBAC.
	// Attempts belong beside approvals: reviewing who approved what should also
	// show who was turned away. The payload carries the full decision trace.
	ToolEventAuthzDenied = "authz_denied"
	// ToolEventPromotion and ToolEventDemotion (Phase 20) record a standing
	// objective moving up or down the autonomy ladder.
	//
	// They are their own kinds rather than a field on a reconcile outcome
	// because a change in what Karakuri may do to the world without asking is
	// a security-relevant event in its own right. Somebody reviewing why an
	// agent acted unsupervised should be able to find the moment it was
	// allowed to, in the same log as the approvals and the refusals.
	ToolEventPromotion = "promotion"
	ToolEventDemotion  = "demotion"
	// ToolEventCleanRunWithheld (Phase 46 step 3) records a converged pass that
	// was not counted as a clean run because its loop read third-party text.
	// The payload names the loop, the rung and the reason, so somebody asking
	// why an objective did not climb finds the pass that did not count.
	ToolEventCleanRunWithheld = "clean_run_withheld"
	// ToolEventStop (Phase 37 step 5) records a person or Karakuri stopping
	// work: a pause, a resume, a loop stop or a stop-all. The payload names
	// the control, the principal, the reason, and the objective and/or loop
	// it touched; Approver carries the principal. One row per run touched.
	ToolEventStop = "stop"
	// ToolEventQuotaDeferral (Phase 53 step 4) records a stream held back to
	// spare a provider quota window. The payload names the reason, the window,
	// what of it is used or projected, and when it resets.
	ToolEventQuotaDeferral = "quota_deferral"
	// ToolEventSetAside (Phase 40 step 14d) records a blocker whose attempts are
	// spent being set aside so that its stream goes on with other work. The
	// payload names the kind, subject, attempts and diagnosis.
	ToolEventSetAside = "set_aside"
	// ToolEventTakenUp (Phase 40 step 14d) records a set-aside blocker being
	// taken up again, or a stream stopped on a blocker being started again. The
	// payload names the kind, subject and cause: "resolved" when what was filed
	// for its kind is resolved, "ref_unlisted" when a stopped stream's ref is no
	// longer listed as unmergeable.
	ToolEventTakenUp = "taken_up"
	// ToolEventBaseline (Phase 41 step 7) records an at_start baseline being
	// measured once and frozen, or that measurement being inconclusive. One row
	// per criterion for the life of the objective, because a baseline that
	// could be measured again is one the work could choose.
	ToolEventBaseline = "baseline"
	// ToolEventTarget (Phase 41 step 8) records a person changing a measured
	// criterion's target through the API: the value it replaced, the new one,
	// who changed it, and when that restarted the criterion's sustain window.
	ToolEventTarget = "target"
	// ToolEventMeasurement (Phase 41 step 9) records one measurement an action
	// returned: the capability that took it, its parameters, the value, unit,
	// source and trust, and the commit it was taken at. One row per
	// measurement, whether or not it settled a criterion.
	ToolEventMeasurement = "measurement"
	// ToolEventRunEnd (Phase 38 step 1) records how a loop run ended and every
	// criterion as the last verify step left it, with how each was settled
	// (verifier_ran, verifier_never_ran, no_verifier, reserved_verifier). One
	// row per run that ended on its own; a stopped run has its stop row.
	ToolEventRunEnd = "run_end"
	// ToolEventPlan (Phase 40 step 14b) records a plan before its first action
	// runs: the reasoning the planner returned, its actions, and the blocker
	// the request carried, if any. A blocked pass's diagnosis is that
	// reasoning, so the owner can read what the stream believed before it
	// acted.
	ToolEventPlan = "plan"
	// ToolEventRefusal (Phase 40 step 2) records a plan the decide step
	// refused because an action was outside its bounds' action limits, at a
	// rung where a violation is refused rather than escalated. It carries
	// BoundsViolation and no checkpoint: nobody was asked, and none of the
	// plan ran. EscalationReason names each violation.
	ToolEventRefusal = "refusal"
	// ToolEventSupersession (Phase 40 step 5) records a checkpoint closed
	// because a newer plan was raised for the same objective while it was
	// open. The payload names both checkpoints.
	ToolEventSupersession = "supersession"
)

// ResolvedCheckpointFilter narrows the resolved-checkpoint listing. Empty
// TwinID matches every twin; a zero Since or Until leaves that end of the
// resolution window unbounded. A zero or negative Limit lists every match; a
// positive one keeps the Limit most recently resolved of them, still returned
// oldest decision first.
type ResolvedCheckpointFilter struct {
	TwinID       string
	Since, Until time.Time
	Limit        int
}

// ToolEventFilter narrows the audit log query. All fields are optional;
// CreatedAtSince applies an inclusive lower bound on event timestamps.
type ToolEventFilter struct {
	ObjectiveID string

	// ObjectiveIDs narrows to a set, which is how a caller scopes the audit
	// log to one tenant: tool_events carries no twin, so the only honest
	// route from a twin to its events is through the objectives it owns.
	//
	// Nil means unfiltered. Non-nil and empty means match nothing — a
	// caller whose scope resolved to no objectives must see no events, and
	// a filter that widens to everything when its input is empty is exactly
	// how a listing leaks across tenants.
	ObjectiveIDs []string

	// Capabilities narrows to a set of capability IDs. Nil means unfiltered,
	// non-nil and empty matches nothing, as ObjectiveIDs does.
	Capabilities  []string
	SucceededOnly bool // only rows of a successful action; false = ignore

	AgentID         string
	Kind            string
	Provider        string
	Model           string
	TemplateID      string
	BoundsViolation *bool      // tri-state: nil = ignore, &true = only violations, &false = only clean
	CreatedAtSince  *time.Time // events at or after this time only
	CreatedAtBefore *time.Time // events strictly before this time only (exclusive)
	OldestFirst     bool       // order by created_at ASC, id ASC instead of newest first
	Limit           int        // 0 = no cap (caller should usually set this)
}

// ToolEventCountFilter narrows a count of the audit log.
//
// The embedded fields narrow as they do for ListToolEvents. OldestFirst and
// Limit are ignored: a count covers every matching row.
type ToolEventCountFilter struct {
	ToolEventFilter

	// NoEscalationReason keeps only rows whose escalation reason is empty.
	NoEscalationReason bool
	// CreatedAtUntil counts events at or before this time (inclusive).
	CreatedAtUntil *time.Time
}

// ToolEventCount is how many audit rows share a capability and an outcome.
type ToolEventCount struct {
	Capability string
	Success    bool
	Count      int
}

// Worktree is the storage DTO for worktree records.
type Worktree struct {
	TaskID      string
	ObjectiveID string
	Path        string
	Branch      string
	CreatedAt   time.Time
}

// StorageAdapter is the single database abstraction for all Karakuri persistence.
type StorageAdapter interface {
	// Model calls (Phase 54 step 1a)
	RecordModelCall(ctx context.Context, record coreagent.ModelCallRecord) error
	// SumModelCalls returns one row per kind, sorted by kind.
	SumModelCalls(ctx context.Context, filter coreagent.ModelCallFilter) ([]coreagent.ModelCallSum, error)
	// SumIdleModelCalls totals, under the same filter, the calls of passes that
	// ended with no action and nothing filed.
	SumIdleModelCalls(ctx context.Context, filter coreagent.ModelCallFilter) (coreagent.ModelCallTotals, error)

	// Blobs (VFS)
	SaveBlob(ctx context.Context, sha string, content []byte, meta vfs.BlobMetadata) error
	GetBlob(ctx context.Context, sha string) ([]byte, vfs.BlobMetadata, error)
	ListBlobs(ctx context.Context, objectiveID, agentID string) ([]vfs.BlobMetadata, error)

	// Twins
	SaveTwin(ctx context.Context, t twin.DigitalTwin) error
	GetTwin(ctx context.Context, id string) (twin.DigitalTwin, error)
	ListTwins(ctx context.Context, f TwinFilter) ([]twin.DigitalTwin, error)
	UpdateTwin(ctx context.Context, t twin.DigitalTwin) error

	// Objectives
	SaveObjective(ctx context.Context, o objective.Objective) error
	GetObjective(ctx context.Context, id objective.ObjectiveID) (objective.Objective, error)
	ListObjectives(ctx context.Context, f ObjectiveFilter) ([]objective.Objective, error)
	UpdateObjectiveStatus(ctx context.Context, id objective.ObjectiveID, s objective.ObjectiveStatus) error

	// Loop iterations
	SaveLoopIteration(ctx context.Context, i LoopIteration) error
	ListLoopIterations(ctx context.Context, objectiveID objective.ObjectiveID) ([]LoopIteration, error)

	// Episodic memory
	SaveMemoryEpisodic(ctx context.Context, e memory.Entry) error
	QueryEpisodic(ctx context.Context, q memory.Query) ([]memory.Entry, error)
	DeleteMemoryEntry(ctx context.Context, id string) error

	// Semantic memory
	SaveMemorySemantic(ctx context.Context, e memory.Entry) error
	QuerySemantic(ctx context.Context, q memory.Query) ([]memory.Entry, error)

	// Procedural memory
	UpsertProcedural(ctx context.Context, r ProceduralRecord) error
	QueryProcedural(ctx context.Context, agentID, capabilityID string) (ProceduralRecord, error)

	// Checkpoints
	SaveCheckpoint(ctx context.Context, c checkpoint.Checkpoint) error
	GetCheckpoint(ctx context.Context, id string) (checkpoint.Checkpoint, error)
	ResolveCheckpoint(ctx context.Context, id string, d checkpoint.Decision) error
	ListPendingCheckpoints(ctx context.Context, twinID string) ([]checkpoint.Checkpoint, error)
	// ListResolvedCheckpoints is the judge-calibration corpus (Phase 30):
	// every checkpoint a human has decided, oldest decision first.
	ListResolvedCheckpoints(ctx context.Context, f ResolvedCheckpointFilter) ([]checkpoint.Checkpoint, error)

	// Worktrees: the rows the loop's own provisioning wrote before Phase 39
	// step 4. Nothing writes one now (the software pack keeps its worktrees
	// itself); the read stays for the rows already stored.
	ListWorktrees(ctx context.Context, objectiveID objective.ObjectiveID) ([]Worktree, error)

	// Tool events
	SaveToolEvent(ctx context.Context, e ToolEvent) error
	ListToolEvents(ctx context.Context, f ToolEventFilter) ([]ToolEvent, error)

	// CountToolEvents counts audit rows in the database, one entry for each
	// capability and success that has rows, without reading their payloads.
	CountToolEvents(ctx context.Context, f ToolEventCountFilter) ([]ToolEventCount, error)

	// GetToolEvent returns one audit row by ID, for a detail view reached by
	// link rather than by scrolling.
	GetToolEvent(ctx context.Context, id string) (ToolEvent, error)

	// Loop state (Phase 11 — durable execution across server restarts)
	SaveLoopState(ctx context.Context, s coreloop.State) error
	GetLoopState(ctx context.Context, loopID string) (coreloop.State, error)
	ListActiveLoopStates(ctx context.Context) ([]coreloop.State, error)
	DeleteLoopState(ctx context.Context, loopID string) error

	// Containers and scopes (Phase 17 — the tenancy tree and the flattened
	// closure authorization matches against).
	SaveContainer(ctx context.Context, c container.Container) error
	GetContainer(ctx context.Context, id string) (container.Container, error)
	ListContainers(ctx context.Context, f container.Filter) ([]container.Container, error)
	DeleteContainer(ctx context.Context, id string) error

	PutResourceScopes(ctx context.Context, s container.ResourceScopes) error
	GetResourceScopes(ctx context.Context, resourceType, resourceID string) (container.ResourceScopes, error)
	ListScopedResources(ctx context.Context, f container.ScopeFilter) ([]container.ResourceScopes, error)
	DeleteResourceScopes(ctx context.Context, resourceType, resourceID string) error

	// Reconcile state (Phase 20 — the outer control loop over standing
	// objectives).
	SaveReconcileState(ctx context.Context, s reconcile.State) error
	GetReconcileState(ctx context.Context, objectiveID objective.ObjectiveID) (reconcile.State, error)
	DeleteReconcileState(ctx context.Context, objectiveID objective.ObjectiveID) error

	// ListReconcileStateIDs names every objective holding a control-loop
	// state row. Adoption needs it to find rows whose objective has stopped
	// being standing: the due query only ever returns rows that are due, so
	// an orphan that is never due would otherwise live forever.
	ListReconcileStateIDs(ctx context.Context) ([]objective.ObjectiveID, error)

	// ListDueReconcileStates returns unpaused states whose next due time has
	// arrived and whose lease is free or held by holder. It is the
	// supervisor's hot path, run on every tick.
	ListDueReconcileStates(ctx context.Context, holder string, now time.Time, limit int) ([]reconcile.State, error)

	// PostponeReconcileState moves one objective's next due time to until,
	// which is earlier than the stored time when a hold ended early, and its
	// next reconcile time to reconcileAt unless that is nil. It writes only
	// those columns, and only while the objective is not paused and no other
	// holder has its lease, so a pause that landed meanwhile is kept. It
	// reports whether a row was written.
	PostponeReconcileState(ctx context.Context, objectiveID objective.ObjectiveID, holder string, now, until time.Time, reconcileAt *time.Time) (bool, error)

	// SetReconcileStateHeld stores what a stream that runs no pass because of
	// a hold is shown as: the idle phase and blockers. It writes only those
	// columns, and only while the objective is not paused, holds no loop and
	// has no live lease, whoever holds it: a live lease is a running pass. It
	// reports whether a row was written.
	SetReconcileStateHeld(ctx context.Context, objectiveID objective.ObjectiveID, now time.Time, blockers []reconcile.Blocker) (bool, error)

	// UpdateStoppedReconcileState writes what a look at a stream paused on a
	// blocker changes: the pause, the phase, the due times, the blockers, the
	// handovers and the last run. It writes only while the row is still paused
	// by no person with the blockers as read, and no other holder has its
	// lease, so a pause that landed meanwhile is kept. It reports whether a
	// row was written.
	UpdateStoppedReconcileState(ctx context.Context, read []reconcile.Blocker, next reconcile.State, holder string, now time.Time) (bool, error)

	// ClaimReconcileState takes the lease on one objective, returning false
	// when somebody else holds a live one.
	//
	// This is a conditional UPDATE rather than a read followed by a write:
	// the database arbitrates, which is what makes two replicas racing for
	// the same objective safe without a coordination service Karakuri does
	// not have. A crashed holder releases nothing — its lease simply runs
	// out, and the next replica to ask wins.
	ClaimReconcileState(ctx context.Context, objectiveID objective.ObjectiveID, holder string, now, until time.Time) (bool, error)

	// RenewReconcileLease extends a claim the caller already holds. It fails
	// rather than steals: a holder whose lease expired mid-run has to accept
	// that somebody else may have taken over.
	RenewReconcileLease(ctx context.Context, objectiveID objective.ObjectiveID, holder string, now, until time.Time) (bool, error)

	// ReleaseReconcileLease drops a claim on the ordinary path, so the next
	// due objective does not wait out a lease nobody is using.
	ReleaseReconcileLease(ctx context.Context, objectiveID objective.ObjectiveID, holder string) error

	SaveReconcileOutcome(ctx context.Context, o reconcile.Outcome) error
	ListReconcileOutcomes(ctx context.Context, objectiveID objective.ObjectiveID, limit int) ([]reconcile.Outcome, error)

	// Report schedules (Phase 21 — periodic digests). They carry a lease for
	// the same reason reconcile states do, and with more at stake: two
	// replicas reconciling one objective wastes money, while two replicas
	// sending one morning report send it to a person twice.
	SaveReportSchedule(ctx context.Context, s digest.Schedule) error
	GetReportSchedule(ctx context.Context, id string) (digest.Schedule, error)
	ListReportSchedules(ctx context.Context, twinID string) ([]digest.Schedule, error)
	DeleteReportSchedule(ctx context.Context, id string) error
	ListDueReportSchedules(ctx context.Context, holder string, now time.Time, limit int) ([]digest.Schedule, error)
	ClaimReportSchedule(ctx context.Context, id, holder string, now, until time.Time) (bool, error)
	ReleaseReportSchedule(ctx context.Context, id, holder string) error
}

func Now() time.Time { return time.Now().UTC() }
