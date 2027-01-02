import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useFetch } from '@/api/useApi';
import { StatusPill } from '@/components/StatusPill';
import type { Block, BlockKind, Digest, DigestObjective } from '@/api/types';

interface TwinOption {
  id: string;
  name: string;
}

const windows = [
  // The server covers 24 hours when no window is sent.
  { label: 'default (24 hours)', value: '' },
  { label: '7 days', value: '168h' },
  { label: '30 days', value: '720h' },
];

// A person reads these, not the enum the API carries.
const blockLabels: Partial<Record<BlockKind, string>> = {
  waiting_for_quota: 'Waiting for quota',
  bounds_violation: 'Bounds violation',
  remote_unreadable: 'Remote unreadable',
  verify_failed: 'Verification failed',
  plan_refused: 'Plan refused',
  plan_error: 'Planning failed',
  unmergeable_pr: 'Pull request cannot merge',
  deferred_quota: 'Waiting for quota',
  pushed_refs_violation: 'Pushed to a ref it never named',
  no_progress: 'No progress',
  waiting_draft: 'Waiting draft',
};

const reviewLabels: Record<string, string> = {
  approved: 'Approved',
  changes_requested: 'Changes requested',
  commented: 'Commented',
  none: 'No review yet',
};

const when = (iso: string) => new Date(iso).toLocaleString();

export function OversightPage() {
  const [twinId, setTwinId] = useState('');
  const [window, setWindow] = useState('');
  const twins = useFetch<TwinOption[]>('/twins');

  const params = new URLSearchParams({ twin_id: twinId });
  if (window) params.set('window', window);
  // No twin picked, no request: an empty digest would read as "nothing happened".
  const digest = useFetch<Digest>(twinId ? `/reports/preview?${params.toString()}` : null);

  const objectives = digest.data?.objectives ?? [];
  const noTwins = (twins.data ?? []).length === 0;

  return (
    <>
      <h1>Oversight</h1>
      <p className="muted small">
        What each standing objective did in the window: its passes, what the bounds refused and
        what it is blocked on.
      </p>
      <div className="row" style={{ marginBottom: 16, flexWrap: 'wrap' }}>
        <select value={twinId} onChange={(e) => setTwinId(e.target.value)} aria-label="Twin">
          <option value="">pick a twin</option>
          {(twins.data ?? []).map((t) => (
            <option key={t.id} value={t.id}>
              {t.name}
            </option>
          ))}
        </select>
        <select value={window} onChange={(e) => setWindow(e.target.value)} aria-label="Window">
          {windows.map((w) => (
            <option key={w.value} value={w.value}>
              {w.label}
            </option>
          ))}
        </select>
      </div>

      {twins.loading && <p className="muted" role="status">Loading twins…</p>}
      {!twinId && !twins.loading && !twins.error &&
        (noTwins ? (
          <p className="muted">
            There are no twins yet. Create one on the <Link to="/twins">Twins page</Link>.
          </p>
        ) : (
          <p className="muted">Pick a twin to see its oversight report.</p>
        ))}

      {twins.error && (
        <div className="row">
          <p className="error" role="alert">Could not load twins: {twins.error}</p>
          <button onClick={twins.reload}>Retry</button>
        </div>
      )}
      {digest.error ? (
        <div className="row">
          <p className="error" role="alert">Could not load the oversight report: {digest.error}</p>
          <button onClick={digest.reload}>Retry</button>
        </div>
      ) : digest.loading ? (
        <p className="muted" role="status">Loading…</p>
      ) : digest.data && objectives.length === 0 ? (
        <p className="muted">
          This twin has no standing objectives. Make one of its objectives standing with{' '}
          <code>krk objective standing &lt;id&gt;</code>.
        </p>
      ) : (
        objectives.map((o) => <Stream key={o.id} objective={o} />)
      )}
    </>
  );
}

function Stream({ objective: o }: { objective: DigestObjective }) {
  const headingId = `oversight-${o.id}`;
  const refusals = [...(o.refusals ?? [])].sort((a, b) => a.at.localeCompare(b.at));
  const blocks: Block[] = o.blocks ?? [];
  // The digest orders them; the page does not sort.
  const waiting = o.waiting_proposals ?? [];
  const quiet = refusals.length === 0 && blocks.length === 0;

  return (
    <section className="card" aria-labelledby={headingId} style={{ marginBottom: 12 }}>
      {/* Beside the heading, not in it: the region is named by the title alone. */}
      <div className="row">
        <h3 id={headingId}>{o.title}</h3>
        <StatusPill status={o.status} />
      </div>
      {o.paused && <p className="small">Paused{o.paused_why ? `: ${o.paused_why}` : ''}</p>}
      <p className="small muted">
        <span>Senses: {o.senses}</span> · <span>Reconciles: {o.reconciles}</span> ·{' '}
        <span>Converged: {o.converged}</span> · <span>Escalations: {o.escalations}</span> ·{' '}
        <span>Failures: {o.failures}</span>
      </p>
      {quiet && <p className="muted">No refusals and no blocks in this window.</p>}
      {waiting.length > 0 && (
        <ul aria-label="Waiting pull requests">
          {waiting.map((pr) => (
            <li key={pr.number}>
              <span className="mono">#{pr.number}</span>{' '}
              {pr.url ? <a href={pr.url}>{pr.title}</a> : pr.title}:{' '}
              <strong>{reviewLabels[pr.review] ?? pr.review}</strong>
              {pr.review !== 'none' && !pr.reviewed_head && (
                <span className="muted"> · older than the current head</span>
              )}
            </li>
          ))}
        </ul>
      )}
      {refusals.length > 0 && (
        <ul aria-label="Refusals">
          {refusals.map((r, i) => (
            <li key={`${r.at}-${i}`}>
              <span className="muted">{when(r.at)}</span>{' '}
              <span className="mono">{r.capability}</span> {r.reason}
            </li>
          ))}
        </ul>
      )}
      {blocks.length > 0 && (
        <ul aria-label="Blocks">
          {blocks.map((b, i) => (
            <li key={`${b.at}-${i}`}>
              <strong>{blockLabels[b.kind] ?? b.kind}</strong> {b.subject} {b.reason}{' '}
              {b.count ? <span>· seen {b.count} {b.count === 1 ? 'pass' : 'passes'} </span> : null}
              <span className="muted">{when(b.at)}</span>
              {b.until && <span> · until {when(b.until)}</span>}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
