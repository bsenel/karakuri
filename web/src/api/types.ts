// TypeScript types matching the Go core structs. Names + tags mirror the
// `json:"..."` field tags in internal/core/*; keep these in sync when the Go
// side changes shape.

export interface Twin {
  id: string;
  name: string;
  kind: 'person' | 'team' | 'organization';
  domain: string;
  agents?: unknown[];
  environments?: string[];
  objectives?: string[];
  memory?: Record<string, unknown>;
  children?: string[];
  adapter_bindings?: Record<string, string>;
  created_at: string;
  updated_at: string;
}

/** What the last verify step settled about a criterion (Phase 41). */
export type CriterionState = 'met' | 'not_met' | 'inconclusive';

/** Why a criterion could not be settled. */
export type InconclusiveReason =
  | 'verifier_error'
  | 'no_data'
  | 'not_run'
  | 'unsupported'
  | 'too_few_samples'
  | 'no_baseline'
  | 'measure_changed'
  | 'timeout';

export interface Criterion {
  id: string;
  description: string;
  /** What settles the criterion: judged, verified or measured. */
  kind?: string;
  verifier?: string;
  /** A measured criterion is `metric op target unit`. */
  metric?: string;
  op?: string;
  target?: number | null;
  unit?: string;
  /** What a relative target is measured against: at_start, or a number fixed by hand. */
  baseline?: 'at_start' | number | null;
  /** The frozen baseline; absent for at_start until it has been measured. */
  baseline_value?: number | null;
  /** How the measured value is set against the baseline. */
  change?: 'absolute' | 'percent';
  weight?: number;
  /** Absent means required, so a criterion written before the field still gates. */
  required?: boolean;
  /** Absent means no verify step has settled it yet. */
  state?: CriterionState;
  reason?: InconclusiveReason;
  /** Derived from state on the server; true only when state is met. */
  met?: boolean;
}

export type ObjectiveStatus =
  | 'pending'
  | 'active'
  // Where a standing objective rests: desired and actual agree, and the
  // supervisor is watching for them to stop agreeing. Deliberately not
  // 'completed', which says the work is over.
  | 'converged'
  // A standing objective the circuit breaker or the stall detector stopped.
  | 'blocked'
  | 'completed'
  | 'failed'
  | 'cancelled'
  // A one-shot run somebody stopped. It has ended, and it is not a failure.
  | 'stopped';

/** Empty means oneshot — every objective written before standing mode. */
export type ObjectiveMode = '' | 'oneshot' | 'standing';

/**
 * When a standing objective is looked at, and when it is acted on.
 *
 * Two intervals rather than one because the tiers cost wildly different
 * amounts: `sense` is adapter calls, and the reconcile schedule is where the
 * model spend goes.
 */
export interface Cadence {
  sense?: string;
  every?: string;
  cron?: string;
  daily_at?: string;
  timezone?: string;
  resync?: string;
  min_interval?: string;
  quiet?: string[];
}

/** The autonomy ladder. `ceiling` is the rung an objective may never pass. */
export type AutonomyLevel = 'sense' | 'propose' | 'act_with_notice' | 'act';

export interface Autonomy {
  level?: AutonomyLevel;
  ceiling?: AutonomyLevel;
  promote_after?: number;
  demote_on_failure?: boolean;
}

/**
 * What one objective may spend, separately from its twin's allowance.
 *
 * `daily` bounds the month's bill; `per_reconcile` bounds the blast radius of
 * one pass that goes wrong — a run that spends a day's allowance in a single
 * pass has stayed inside its daily ceiling and still wants stopping. Zero
 * means no ceiling of that kind.
 */
export interface Budget {
  daily?: number;
  per_reconcile?: number;
}

export interface Objective {
  id: string;
  title: string;
  description?: string;
  domain: string;
  twin_id?: string;
  status: ObjectiveStatus;
  success_criteria?: Criterion[];
  constraints?: unknown[];
  max_iterations?: number;
  mode?: ObjectiveMode;
  cadence?: Cadence;
  autonomy?: Autonomy;
  budget?: Budget;
  created_at: string;
  updated_at: string;
}

export type ReconcilePhase = 'idle' | 'sensing' | 'reconciling' | 'waiting' | 'paused';
export type ReconcileTrigger = 'schedule' | 'drift' | 'resync' | 'manual' | 'event';

export interface Drift {
  changed: boolean;
  environments?: string[];
  from?: string;
  to?: string;
  blind: boolean;
}

/** One completed pass of the outer loop, cheap or expensive. */
export interface ReconcileOutcome {
  id: string;
  objective_id: string;
  trigger: ReconcileTrigger;
  /** Empty on a sense-only pass, which is the majority and the point. */
  loop_id?: string;
  drift: Drift;
  autonomy?: AutonomyLevel;
  criteria_met: number;
  converged: boolean;
  escalated: boolean;
  checkpoint_id?: string;
  /** The choice made on an escalated pass's checkpoint, once its loop ended. */
  decision?: string;
  /** When such a pass escalated, set once `ended_at` has moved to when the loop's end was read. */
  escalated_at?: string;
  error?: string;
  /**
   * Why an expensive pass that was due did not happen — `budget_exhausted`
   * or a quiet window. Deliberately not an error: an objective that ran out
   * of money has not misbehaved, so the circuit breaker never sees it and
   * earned autonomy survives.
   */
  deferred?: string;
  /** When the deferral clears on its own. Nobody has to do anything first. */
  deferred_until?: string;
  started_at: string;
  ended_at: string;
}

/** The durable state of one standing objective's control loop. */
export interface ReconcileState {
  objective_id: string;
  twin_id?: string;
  phase: ReconcilePhase;
  paused: boolean;
  paused_reason?: string;
  /** Empty when the breaker or the stall detector paused it (Phase 37 step 6). */
  paused_by?: string;
  paused_at?: string | null;
  /** Null means never due on its own — it reconciles only when asked. */
  next_due_at?: string | null;
  next_sense_at?: string | null;
  next_reconcile_at?: string | null;
  last_converged_at?: string | null;
  last_run_at?: string | null;
  last_reconciled_at?: string | null;
  last_trigger?: ReconcileTrigger;
  last_error?: string;
  criteria_met: number;
  score_streak: number;
  consecutive_failures: number;
  autonomy?: AutonomyLevel;
  clean_runs: number;
  holder?: string;
}

export interface ReconcileView {
  state: ReconcileState;
  history: ReconcileOutcome[];
}

export interface ObjectiveTemplate {
  id: string;
  title: string;
  description: string;
  domain: string;
  success_criteria?: Criterion[];
}

export type LoopStep = 'observe' | 'reason' | 'decide' | 'act' | 'verify' | 'learn';

export interface LoopStatus {
  loop_id: string;
  objective_id: string;
  iteration: number;
  paused: boolean;
  completed: boolean;
  checkpoint_id?: string;
  weighted_score?: number;
  last_step?: LoopStep;
  /** Set when somebody stopped the run: who, why and when (Phase 37 step 6). */
  stopped?: boolean;
  stopped_by?: string;
  stop_reason?: string;
  stopped_at?: string | null;
}

// StopAllResult mirrors the answer of POST /stop-all (Phase 37 step 4).
// Each list is null when empty, as the server encodes it.
export interface StopAllResult {
  loops_stopped: { loop_id: string; found: string }[] | null;
  objectives_paused: { objective_id: string; pass_cancelled: boolean }[] | null;
  not_reached: { kind: string; id: string; reason: string }[] | null;
}

// CheckpointAction mirrors internal/core/checkpoint.Action — the planner
// draft surfaced to reviewers on a pending checkpoint (Phase 13.5).
export interface CheckpointAction {
  capability: string;
  params?: Record<string, unknown>;
  reason?: string;
  env_id?: string;
}

// CheckpointModifications mirrors internal/core/checkpoint.Modifications
// — the structured edits an operator can submit when resolving with
// decision="modify" (Phase 13.5).
export interface CheckpointModifications {
  removed_actions?: string[];
  added_constraints?: string[];
  revised_confidence?: number;
  /** quota_tradeoff only: another reserve priority until the reset. */
  quota_reserve_priority?: number;
  /** quota_tradeoff only: objective IDs that run first until the reset. */
  quota_order?: string[];
}

export interface CheckpointDecision {
  choice: string;
  note?: string;
  approver?: string;
  modifications?: CheckpointModifications;
}

export interface Checkpoint {
  id: string;
  objective_id: string;
  agent_id?: string;
  twin_id?: string;
  reason: string;
  summary?: string;
  options?: string[];
  capability?: string;
  confidence?: number;
  actions?: CheckpointAction[];
  audit_event_id?: string;
  context?: Record<string, unknown>;
  status: 'pending' | 'resolved';
  decision?: CheckpointDecision;
  created_at: string;
  resolved_at?: string;
}

// AuditEvent mirrors storage.ToolEvent — the audit log row served by
// GET /api/v1/audit (Phase 13 + Phase 13.5).
export interface AuditEvent {
  id: string;
  objective_id: string;
  agent_id?: string;
  capability?: string;
  adapter?: string;
  success: boolean;
  confidence?: number;
  kind: 'execute' | 'escalation' | 'approval' | 'modification' | 'rejection' | string;
  escalation_reason?: string;
  approver?: string;
  bounds_violation?: boolean;
  payload_json?: string;
  provider?: string;
  // The model id that was requested, and the one the provider's response
  // named; either is absent when unknown.
  model?: string;
  answered_model?: string;
  outcome_unknown?: boolean;
  created_at: string;
}

export interface Artifact {
  sha: string;
  objective_id: string;
  agent_id: string;
  kind?: string;
  size?: number;
  mime?: string;
  created_at: string;
}

export interface MemoryEntry {
  id: string;
  agent_id: string;
  twin_id?: string;
  tier: 'working' | 'episodic' | 'semantic' | 'procedural';
  domain?: string;
  content: string;
  confidence?: number;
  sources?: string[];
  created_at: string;
  expires_at?: string;
}

export interface MemoryQuery {
  agent_id?: string;
  twin_id?: string;
  tiers?: string[];
  query?: string;
  top_k?: number;
  domain?: string;
}

export interface HealthAdapter {
  slot: string;
  instance: string;
  type: string;
  active: boolean;
  is_default: boolean;
}

/** GET /health/details, which needs a session. The public /health says only `status`. */
export interface HealthResponse {
  status: string;
  adapters: HealthAdapter[];
  providers: Record<string, boolean>;
  exporters?: string[] | null;
  git?: { repo_path: string };
}

// SSE event envelope. Type is enumerated in internal/core/event/event.go.
export interface SSEEvent {
  type: string;
  objective_id?: string;
  twin_id?: string;
  loop_id?: string;
  payload?: Record<string, unknown>;
  timestamp: string;
}

export interface Domain {
  id: string;
  name: string;
  description: string;
  version: string;
}

export interface ConformanceResult {
  check: string;
  passed: boolean;
  message: string;
}

/** Why a stream cannot make progress (Phase 40 step 14). */
export type BlockKind =
  | 'waiting_for_quota'
  | 'bounds_violation'
  | 'remote_unreadable'
  | 'verify_failed'
  | 'plan_refused'
  | 'plan_error'
  | 'unmergeable_pr'
  | 'deferred_quota'
  | 'pushed_refs_violation'
  | 'no_progress'
  | 'waiting_draft';

/** One plan or action the bounds refused. */
export interface Refusal {
  at: string;
  capability?: string;
  reason?: string;
}

/** One thing a stream is blocked on; `until` is absent when nothing says when it clears. */
export interface Block {
  kind: BlockKind;
  reason?: string;
  at: string;
  until?: string;
  /** What a reconcile blocker is about, and how many passes saw it (step 14a). */
  subject?: string;
  count?: number;
}

/** A stream's open pull request waiting for a merge (internal/core/digest). */
export interface WaitingPullRequest {
  number: number;
  title: string;
  url?: string;
  /** The latest review: "approved", "changes_requested", "commented" or "none". */
  review: string;
  /** Whether that review was left at the pull request's current head. */
  reviewed_head: boolean;
}

/** One standing objective's window in a digest (internal/core/digest). */
export interface DigestObjective {
  id: string;
  title: string;
  status: ObjectiveStatus;
  senses: number;
  reconciles: number;
  drift_detected: number;
  converged: number;
  escalations: number;
  failures: number;
  actions: number;
  waiting_proposals?: WaitingPullRequest[];
  refusals?: Refusal[];
  blocks?: Block[];
  autonomy?: AutonomyLevel;
  criteria_met: number;
  paused?: boolean;
  paused_why?: string;
  last_error?: string;
}

/** What GET /reports/preview answers. */
export interface Digest {
  twin_id: string;
  twin_name?: string;
  since: string;
  until: string;
  objectives?: DigestObjective[];
}
