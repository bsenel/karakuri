import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { api } from '@/api/client';
import { describe } from '@/api/useApi';
import type { AuditEvent } from '@/api/types';
import { approverLabel } from './approverLabel';

// The kinds `krk audit --kind` documents, in its order.
const KINDS = [
  'execute', 'escalation', 'approval', 'modification', 'rejection', 'authz_denied',
  'promotion', 'demotion', 'clean_run_withheld', 'stop', 'baseline', 'target',
  'measurement', 'run_end', 'plan', 'refusal', 'supersession', 'quota_deferral',
  'already_delivered', 'delegation_credential_issued', 'set_aside', 'taken_up',
];

// The server ignores a since it cannot parse and answers with unfiltered rows,
// so only a timestamp it will accept is sent.
const RFC3339 = /^(\d{4})-(0[1-9]|1[0-2])-(\d{2})T([01]\d|2[0-3]):[0-5]\d:[0-5]\d(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$/;

function isRFC3339(value: string): boolean {
  const match = RFC3339.exec(value);
  if (!match) return false;
  const [year, month, day] = [Number(match[1]), Number(match[2]), Number(match[3])];
  // A day the month does not have rolls over into the next one.
  return new Date(Date.UTC(year, month - 1, day)).getUTCDate() === day;
}

// AuditPage surfaces the authority-bounds audit log served by
// GET /api/v1/audit (Phase 13). Filter set matches `krk audit`:
//   --objective, --agent, --kind, --bounds-violation, --since, --limit
//
// Row click expands the payload JSON inline. Modification rows (Phase
// 13.5) render the structured diff (removed_actions, added_constraints,
// revised_confidence) in human form on top of the raw payload.
export function AuditPage() {
  const [params, setParams] = useSearchParams();
  const [events, setEvents] = useState<AuditEvent[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [expanded, setExpanded] = useState<string | null>(params.get('event'));

  const objective = params.get('objective') ?? '';
  const agent = params.get('agent') ?? '';
  const kind = params.get('kind') ?? '';
  const violationsOnly = params.get('bounds_violation') === 'true';
  const since = params.get('since') ?? '';
  const limit = params.get('limit') ?? '100';
  const appliedSince = isRFC3339(since) ? since : '';
  const sinceIgnored = since !== '' && appliedSince === '';
  // The server takes 100 for a limit that is not a positive whole number.
  const limitInUse = /^\+?\d+$/.test(limit) && Number(limit) > 0 ? Number(limit) : 100;
  // Limit is not a filter: on its own it never hides every event.
  const filtered = Boolean(objective || agent || kind || violationsOnly || appliedSince);

  const queryString = useMemo(() => {
    const qs = new URLSearchParams();
    if (objective) qs.set('objective_id', objective);
    if (agent) qs.set('agent_id', agent);
    if (kind) qs.set('kind', kind);
    if (violationsOnly) qs.set('bounds_violation', 'true');
    if (appliedSince) qs.set('since', appliedSince);
    if (limit) qs.set('limit', limit);
    return qs.toString();
  }, [objective, agent, kind, violationsOnly, appliedSince, limit]);

  // Each request is numbered, so only the newest one may write to the page: an
  // earlier answer can arrive later, and belongs to another filter.
  const latest = useRef(0);

  const load = async () => {
    const request = ++latest.current;
    setLoading(true);
    try {
      const list = await api.get<AuditEvent[]>('/audit' + (queryString ? '?' + queryString : ''));
      if (request !== latest.current) return;
      setEvents(list ?? []);
      setErr(null);
    } catch (e) {
      if (request !== latest.current) return;
      // Drop the previous answer: rows from another search under this error
      // would read as the result of the one that failed.
      setEvents([]);
      setErr(describe(e));
    }
    finally { if (request === latest.current) setLoading(false); }
  };
  useEffect(() => { void load(); }, [queryString]);

  const setParam = (k: string, v: string) => {
    const next = new URLSearchParams(params);
    if (v) next.set(k, v); else next.delete(k);
    setParams(next, { replace: true });
  };

  // One update for all of them: each setParam starts from the same URL, so
  // calling it per filter would keep only the last removal. The limit stays.
  const clearFilters = () => {
    const next = new URLSearchParams(params);
    for (const k of ['objective', 'agent', 'kind', 'bounds_violation', 'since']) next.delete(k);
    setParams(next, { replace: true });
  };

  return (
    <>
      <h1>Audit Log</h1>
      <p className="muted small">
        Authority-bounds escalations, approvals, modifications, rejections, and tool executions
        — same filters as <code>krk audit</code>.
      </p>

      <div className="card" style={{ marginTop: 12 }}>
        <div className="row" style={{ gap: 8, flexWrap: 'wrap' }}>
          <label className="col" style={{ flex: '1 1 180px' }}>
            <span className="small muted">Objective</span>
            <input value={objective} onChange={(e) => setParam('objective', e.target.value)} placeholder="objective ID" />
          </label>
          <label className="col" style={{ flex: '1 1 180px' }}>
            <span className="small muted">Agent</span>
            <input value={agent} onChange={(e) => setParam('agent', e.target.value)} placeholder="agent ID" />
          </label>
          <label className="col" style={{ flex: '1 1 140px' }}>
            <span className="small muted">Kind</span>
            <select value={kind} onChange={(e) => setParam('kind', e.target.value)}>
              <option value="">all</option>
              {KINDS.map((k) => <option key={k} value={k}>{k}</option>)}
            </select>
          </label>
          <label className="col" style={{ flex: '1 1 200px' }}>
            <span className="small muted">Since (RFC3339)</span>
            <input
              value={since}
              onChange={(e) => setParam('since', e.target.value)}
              placeholder="2026-06-01T00:00:00Z"
              aria-invalid={sinceIgnored}
              aria-describedby={sinceIgnored ? 'audit-since-hint' : undefined}
            />
          </label>
          <label className="row" style={{ alignItems: 'center', marginTop: 16 }}>
            <input
              type="checkbox"
              checked={violationsOnly}
              onChange={(e) => setParam('bounds_violation', e.target.checked ? 'true' : '')}
            />
            <span style={{ marginLeft: 6 }}>violations only</span>
          </label>
          {/* A since that is not applied counts too: it is still in the field. */}
          {(filtered || since !== '') && (
            <button type="button" style={{ alignSelf: 'flex-end' }} onClick={clearFilters}>Clear filters</button>
          )}
        </div>
        {/* Not a live region: it changes on each key while a timestamp is typed. */}
        {sinceIgnored && (
          <p id="audit-since-hint" className="small" style={{ marginTop: 8 }}>
            Since is not a complete timestamp, so it is not applied. Example: <code>2026-06-01T00:00:00Z</code>
          </p>
        )}
      </div>

      {err && (
        <div className="row" style={{ marginTop: 12 }}>
          <p className="pill red" role="alert">
            Could not load audit events: {err}. Check that the server is running, then retry.
          </p>
          <button onClick={() => void load()}>Retry</button>
        </div>
      )}
      {/* A live region: text that appears on its own is silent to a screen reader. */}
      {loading && <p className="muted small" role="status" style={{ marginTop: 12 }}>Loading…</p>}

      {/* A full page is not the whole log; the server does not say how much is left. */}
      {!loading && events.length === limitInUse && (
        <p className="muted small" role="status" style={{ marginTop: 12 }}>
          Only {limitInUse} {limitInUse === 1 ? 'event is' : 'events are'} shown; there may be more. A filter narrows them.
        </p>
      )}

      {/* A named region, as TwinsPage names its table, so a screen reader can jump to the events. */}
      <section className="col" aria-label="Audit events" style={{ marginTop: 16 }}>
        {!loading && !err && events.length === 0 && (
          filtered ? (
            <p className="muted">No matching audit events. Clear the filters above to see every event.</p>
          ) : (
            <p className="muted">
              No audit events yet. They appear when an agent runs a tool or a checkpoint is resolved;{' '}
              <code>krk audit</code> reads the same log.
            </p>
          )
        )}
        {events.map((ev) => (
          <AuditEventRow
            key={ev.id}
            ev={ev}
            expanded={expanded === ev.id}
            onToggle={() => setExpanded(expanded === ev.id ? null : ev.id)}
          />
        ))}
      </section>
    </>
  );
}

interface RowProps {
  ev: AuditEvent;
  expanded: boolean;
  onToggle: () => void;
}

function AuditEventRow({ ev, expanded, onToggle }: RowProps) {
  const payload = useMemo(() => {
    if (!ev.payload_json) return null;
    try { return JSON.parse(ev.payload_json) as Record<string, unknown>; } catch { return null; }
  }, [ev.payload_json]);

  const mods = payload && typeof payload.modifications === 'object' && payload.modifications !== null
    ? (payload.modifications as Record<string, unknown>)
    : null;

  return (
    <div className="card">
      {/* A row of spans rather than a <button>, to keep the layout — so it
          carries the role, the focus stop and the keys a button would have. */}
      <div
        className="row"
        style={{ cursor: 'pointer' }}
        role="button"
        tabIndex={0}
        aria-expanded={expanded}
        // Only while expanded: the payload is not in the page otherwise.
        aria-controls={expanded ? `audit-payload-${ev.id}` : undefined}
        onClick={onToggle}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onToggle();
          }
        }}
      >
        <KindPill kind={ev.kind} bounds={ev.bounds_violation} />
        <span className="muted small">{new Date(ev.created_at).toLocaleString()}</span>
        {ev.escalation_reason && <span className="small">{ev.escalation_reason}</span>}
        <span className="grow" />
        {ev.approver && <span className="small">{approverLabel(ev, payload)} <strong>{ev.approver}</strong></span>}
        <span className="mono small muted">{ev.id}</span>
      </div>
      {/* A refused API request has an agent and a capability but no objective. */}
      {(ev.objective_id || ev.agent_id || ev.capability) && (
        <div className="row small muted" style={{ marginTop: 4 }}>
          {ev.objective_id && <>objective: <code>{ev.objective_id}</code></>}
          {ev.agent_id && <>{ev.objective_id && ' · '}agent: <code>{ev.agent_id}</code></>}
          {ev.capability && <>{(ev.objective_id || ev.agent_id) && ' · '}capability: <code>{ev.capability}</code></>}
        </div>
      )}
      {expanded && (
        <div id={`audit-payload-${ev.id}`} style={{ marginTop: 12 }}>
          {mods && <ModificationDiff mods={mods} />}
          {payload ? (
            <pre className="payload" style={{ maxHeight: 360, overflow: 'auto' }}>
              {JSON.stringify(payload, null, 2)}
            </pre>
          ) : (
            <p className="muted small">no payload</p>
          )}
          {/* The event's own page, for a ticket or a bookmark. Down here because a
              link may not sit inside the row, which is a button. */}
          <p className="small" style={{ marginTop: 8 }}>
            <Link to={`/audit/${encodeURIComponent(ev.id)}`}>Open this event</Link>
          </p>
        </div>
      )}
    </div>
  );
}

function KindPill({ kind, bounds }: { kind: string; bounds?: boolean }) {
  let cls = 'pill';
  switch (kind) {
    case 'escalation': cls += ' amber'; break;
    case 'approval': cls += ' green'; break;
    case 'modification': cls += ' blue'; break;
    case 'rejection': cls += ' red'; break;
    // A refused API request (Phase 14). Same colour as a rejection: both are
    // "this did not happen, and here is who wanted it to".
    case 'authz_denied': cls += ' red'; break;
    case 'execute':
    default: cls += ' grey'; break;
  }
  return (
    <span className={cls}>
      {kind}{bounds ? ' · bounds' : ''}
    </span>
  );
}

function ModificationDiff({ mods }: { mods: Record<string, unknown> }) {
  const removed = Array.isArray(mods.removed_actions) ? (mods.removed_actions as string[]) : [];
  const constraints = Array.isArray(mods.added_constraints) ? (mods.added_constraints as string[]) : [];
  const floor = typeof mods.revised_confidence === 'number' ? mods.revised_confidence : undefined;
  return (
    <div className="card" style={{ background: 'var(--panel-2, #1a1a1a)', marginBottom: 12 }}>
      <strong className="small">Modification diff</strong>
      {removed.length > 0 && (
        <div className="small" style={{ marginTop: 4 }}>
          <span className="muted">dropped:</span> {removed.map((r) => <code key={r} style={{ marginRight: 6 }}>{r}</code>)}
        </div>
      )}
      {constraints.length > 0 && (
        <div className="small" style={{ marginTop: 4 }}>
          <span className="muted">constraints:</span>
          <ul style={{ marginTop: 4 }}>
            {constraints.map((c, i) => <li key={i}>{c}</li>)}
          </ul>
        </div>
      )}
      {floor !== undefined && (
        <div className="small" style={{ marginTop: 4 }}>
          <span className="muted">confidence floor:</span> <strong>{floor.toFixed(2)}</strong>
        </div>
      )}
    </div>
  );
}
