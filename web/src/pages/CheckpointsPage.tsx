import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '@/api/client';
import { describe } from '@/api/useApi';
import type { Checkpoint, CheckpointModifications } from '@/api/types';
import { ModifyCheckpointDialog } from '@/components/ModifyCheckpointDialog';

export function CheckpointsPage() {
  const [items, setItems] = useState<Checkpoint[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  // Whether the queue has been read at least once. `err` alone cannot say:
  // a failed resolve sets it too, and the queue is still known then.
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [modifying, setModifying] = useState<Checkpoint | null>(null);
  // The decided card leaves the queue, and a card that vanishes says nothing
  // on its own: this line is what tells the operator the decision went through.
  const [decided, setDecided] = useState<string | null>(null);

  // The checkpoint whose decision went through while the queue could not be
  // read again. The id, since a later decision may fail before a retry.
  const [stale, setStale] = useState<string | null>(null);

  const load = async (decidedID: string | null = null) => {
    try {
      const list = await api.get<Checkpoint[]>('/checkpoints');
      setItems(list ?? []);
      setErr(null);
      setLoaded(true);
      setStale(null);
      // Say which request failed: a bare server message does not tell an
      // operator whether the queue or their decision is what broke.
    } catch (e) {
      setStale(decidedID);
      setErr(
        decidedID !== null
          ? `The decision on checkpoint ${decidedID} was recorded, but the list could not be refreshed: ${describe(e)}`
          : `Could not load checkpoints: ${describe(e)}`,
      );
    }
    finally { setLoading(false); }
  };
  useEffect(() => { void load(); }, []);

  const retry = () => {
    setErr(null);
    setLoading(true);
    void load(stale);
  };

  // A decided card leaves at once: if the reload fails, its live buttons would
  // invite a second decision.
  const drop = (id: string) => setItems((now) => now.filter((c) => c.id !== id));

  const resolve = async (id: string, decision: 'approve' | 'reject') => {
    setBusy(id);
    setDecided(null);
    try {
      await api.post(`/checkpoints/${id}/resolve`, { decision });
      setDecided(`${decision === 'approve' ? 'Approved' : 'Rejected'} checkpoint ${id}.`);
      drop(id);
      await load(id);
    } catch (e) { setErr(`Could not ${decision} checkpoint ${id}: ${describe(e)}`); }
    finally { setBusy(null); }
  };

  const submitModify = async (id: string, note: string, modifications: CheckpointModifications) => {
    setDecided(null);
    await api.post(`/checkpoints/${id}/resolve`, { decision: 'modify', note, modifications });
    setDecided(`Sent checkpoint ${id} back with changes.`);
    drop(id);
    await load(id);
  };

  return (
    <>
      <h1>Checkpoints</h1>
      {/* The words krk uses for each decision (cli/command/checkpoint.go). */}
      <p className="muted small">
        Pending escalations. Where a loop is waiting: approve, and the loop goes on
        and runs the drafted plan; reject, and the loop ends without running the
        plan; modify, and the plan is revised with your changes (if it escalates
        again, anything but approve ends the loop). A checkpoint for a spent LLM
        budget offers only approve (one more iteration) and reject (stop).
      </p>
      <p className="muted small">
        A quota_tradeoff checkpoint has no loop waiting on it. It decides which
        streams get what is left of the provider's quota, until the window resets:
        approve keeps the hold and reject releases the held streams. To set another
        reserve priority or the streams that run first, use{' '}
        <code>krk checkpoint resolve</code>.
      </p>

      {err && <p className="pill red" role="alert">{err}</p>}
      {err && (!loaded || stale !== null) && <p><button onClick={retry}>Retry</button></p>}
      {decided && <p className="muted small" role="status">{decided}</p>}

      <div className="col" style={{ marginTop: 16 }}>
        {/* Neither "not loaded yet" nor "could not load" is "nothing pending":
            saying so would tell an operator no loop is waiting on them. */}
        {loading && <p className="muted" role="status">Loading…</p>}
        {!loading && !err && items.length === 0 && (
          <p className="muted">
            No pending checkpoints. One appears here when a running loop
            escalates for approval.
          </p>
        )}
        {items.map((c) => {
          // A checkpoint that names no options is a plan's, which takes modify
          // (corecheckpoint.ValidateChoice).
          const offersModify = !c.options?.length || c.options.includes('modify');
          // A quota modify takes fields the dialog does not have.
          const quota = c.reason === 'quota_tradeoff';
          return (
          // A named group: every card has the same Approve and Reject buttons,
          // and a screen reader landing on one has to hear which escalation it
          // decides.
          <div key={c.id} className="card" role="group" aria-label={`Checkpoint: ${c.reason}`}>
            <div className="row">
              <span className="pill amber">pending</span>
              <span className="muted small">{new Date(c.created_at).toLocaleString()}</span>
              <span className="grow" />
              <Link
                to={`/objectives/${c.objective_id}`}
                className="small"
                aria-label={`objective of checkpoint ${c.id}`}
              >
                objective ↗
              </Link>
              {c.audit_event_id && (
                <Link
                  to={`/audit?event=${c.audit_event_id}`}
                  className="small"
                  style={{ marginLeft: 8 }}
                  aria-label={`audit of checkpoint ${c.id}`}
                >
                  audit ↗
                </Link>
              )}
            </div>
            <h3 style={{ marginTop: 8 }}>{c.reason}</h3>

            {(c.capability || c.confidence !== undefined) && (
              <div className="row small" style={{ marginTop: 4, gap: 12 }}>
                {c.capability && <span><strong>capability:</strong> <code>{c.capability}</code></span>}
                {c.confidence !== undefined && <span><strong>confidence:</strong> {c.confidence.toFixed(2)}</span>}
              </div>
            )}

            {c.actions && c.actions.length > 0 && (
              <details style={{ marginTop: 8 }}>
                <summary className="small">Proposed actions ({c.actions.length})</summary>
                <ul style={{ marginTop: 4 }}>
                  {c.actions.map((a, i) => (
                    <li key={i}>
                      <code>{a.capability}</code>
                      {a.reason && <span className="muted small"> — {a.reason}</span>}
                    </li>
                  ))}
                </ul>
              </details>
            )}

            {quota && offersModify && (
              <p className="muted small" style={{ marginTop: 8 }}>
                To modify, run{' '}
                <code>krk checkpoint resolve {c.id} --decision modify --quota-priority &lt;n&gt;</code>
                , or name the streams that run first with <code>--quota-first</code>.
              </p>
            )}

            <div className="row" style={{ marginTop: 12 }}>
              <button className="primary" disabled={busy === c.id} onClick={() => void resolve(c.id, 'approve')}>Approve</button>
              {offersModify && !quota && (
                <button disabled={busy === c.id} onClick={() => setModifying(c)}>Modify…</button>
              )}
              <button className="danger" disabled={busy === c.id} onClick={() => void resolve(c.id, 'reject')}>Reject</button>
              <span className="grow" />
              <span className="mono small muted">{c.id}</span>
            </div>
          </div>
          );
        })}
      </div>

      {modifying && (
        <ModifyCheckpointDialog
          checkpoint={modifying}
          onClose={() => setModifying(null)}
          onSubmit={(note, mods) => submitModify(modifying.id, note, mods)}
        />
      )}
    </>
  );
}
