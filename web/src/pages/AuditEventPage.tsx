import { Link, useParams } from 'react-router-dom';
import { useFetch } from '@/api/useApi';
import { Actions } from '@/auth/permissions';
import { RequirePermission } from '@/components/RequirePermission';

interface AuditEvent {
  id: string;
  objective_id: string;
  agent_id?: string;
  capability?: string;
  adapter?: string;
  success: boolean;
  outcome_unknown?: boolean;
  confidence?: number;
  payload_json?: string;
  kind: string;
  escalation_reason?: string;
  approver?: string;
  bounds_violation?: boolean;
  created_at: string;
}

export function AuditEventPage() {
  return (
    <RequirePermission action={Actions.auditRead} what="the audit log">
      <AuditEvent />
    </RequirePermission>
  );
}

/**
 * One audit row, reached by link.
 *
 * The list page expands a row inline, which is the right interaction while
 * scanning. This exists for the other case: a link in a ticket, a bookmark, a
 * row that has since scrolled past the page limit. Filtering the list to find
 * it would not work — the row may be older than the limit — which is why
 * GET /audit/{id} exists rather than being a query parameter.
 */
function AuditEvent() {
  const { id = '' } = useParams();
  const event = useFetch<AuditEvent>(`/audit/${encodeURIComponent(id)}`, [id]);

  // Loading and failure keep a heading, so the page is never without one.
  if (event.loading) {
    return (
      <>
        <h1>Audit event</h1>
        <p className="muted" role="status">Loading…</p>
      </>
    );
  }
  if (event.error) {
    const actions = (
      <div className="row" style={{ marginTop: 12 }}>
        <button onClick={event.reload}>Retry</button>
        <Link to="/audit">Back to the audit log</Link>
      </div>
    );
    // 403 reads as 404 does, so the page does not reveal which IDs exist.
    if (event.errorStatus === 404 || event.errorStatus === 403) {
      return (
        <>
          <h1>Audit event</h1>
          <div className="card" role="alert">
            <h2>Not found</h2>
            <p className="muted">
              No audit event with this ID, or none you may read. The two answer alike on
              purpose — an audit log that distinguished them would tell a prober which IDs
              exist.
            </p>
            {actions}
          </div>
        </>
      );
    }
    return (
      <>
        <h1>Audit event</h1>
        <div className="card" role="alert">
          <p>Could not load this audit event: {event.error}</p>
          {actions}
        </div>
      </>
    );
  }
  const e = event.data;
  if (!e) return null;

  let payload: unknown = null;
  try {
    payload = e.payload_json ? JSON.parse(e.payload_json) : null;
  } catch {
    payload = e.payload_json;
  }

  // The sweep closed a quota question: nothing was escalated or approved.
  const lapsed = e.escalation_reason === 'quota_question_expired';
  // A stop closed the checkpoint: nobody judged the plan.
  const closed = lapsed || e.escalation_reason === 'closed_by_stop';
  // Refusals, stops, promotions and the rest carry a reason but escalated nothing.
  const reasonLabel = closed
    ? 'Closed because'
    : e.kind === 'escalation' ? 'Escalated because' : 'Reason';

  return (
    <>
      <h1>
        {e.kind}
        {e.bounds_violation && <span className="pill red">bounds violation</span>}
      </h1>
      <p className="muted small">
        <span className="mono">{e.id}</span> · {new Date(e.created_at).toLocaleString()}
      </p>

      {/* A named region, as TwinsPage names its table, so a screen reader can jump to the details. */}
      <section className="card" aria-label="Audit event details">
        <dl>
          {/* A refused API request is recorded against no objective. */}
          {e.objective_id && (
            <Field label="Objective">
              <Link to={`/objectives/${e.objective_id}`}>{e.objective_id}</Link>
            </Field>
          )}
          {e.agent_id && <Field label="Agent">{e.agent_id}</Field>}
          {e.capability && <Field label="Capability">{e.capability}</Field>}
          {e.adapter && <Field label="Adapter">{e.adapter}</Field>}
          <Field label="Outcome">
            {/* A cut write has success false, but was not seen to fail. */}
            {e.outcome_unknown ? (
              <span className="pill amber">unknown</span>
            ) : (
              <span className={e.success ? 'pill green' : 'pill red'}>
                {e.success ? 'succeeded' : 'failed'}
              </span>
            )}
          </Field>
          {e.confidence !== undefined && e.confidence > 0 && (
            <Field label="Confidence">{e.confidence.toFixed(2)}</Field>
          )}
          {e.escalation_reason && (
            <Field label={reasonLabel}>{e.escalation_reason}</Field>
          )}
          {e.approver && <Field label={closed ? 'Closed by' : approverLabel(e, payload)}>{e.approver}</Field>}
        </dl>
      </section>

      {payload != null && (
        <>
          <h2>Payload</h2>
          <pre className="card mono small" style={{ overflowX: 'auto' }}>
            {typeof payload === 'string' ? payload : JSON.stringify(payload, null, 2)}
          </pre>
        </>
      )}

      <p style={{ marginTop: 16 }}>
        {e.objective_id ? (
          <Link to={`/audit?objective=${encodeURIComponent(e.objective_id)}`}>
            Everything else on this objective
          </Link>
        ) : (
          <Link to="/audit">Back to the audit log</Link>
        )}
      </p>
    </>
  );
}

// Who the row names, in the words of what they did.
function approverLabel(e: AuditEvent, payload: unknown): string {
  // The run ends when the revised plan is not approved, whether the person
  // rejected it or asked for one change too many; the payload says which.
  if (e.escalation_reason === 'modify_loop_exceeded') {
    // The payload may be absent, unreadable text or not an object.
    const choice = (payload as { choice?: unknown } | null)?.choice;
    if (choice === 'reject') return 'Rejected by';
    return choice === 'modify' ? 'Modified by' : 'Decided by';
  }
  switch (e.kind) {
    case 'approval': return 'Approved by';
    case 'rejection': return 'Rejected by';
    case 'modification': return 'Modified by';
    // A stop names who stopped, already_delivered who answered.
    default: return 'Decided by';
  }
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="row" style={{ alignItems: 'baseline', marginBottom: 6 }}>
      <dt className="muted small" style={{ minWidth: 140 }}>
        {label}
      </dt>
      <dd style={{ margin: 0 }}>{children}</dd>
    </div>
  );
}
