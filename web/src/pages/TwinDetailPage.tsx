import { useEffect, useRef, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api } from '@/api/client';
import { describe } from '@/api/useApi';
import type { HealthAdapter, HealthResponse, Twin } from '@/api/types';

// Drill-down for one twin. Shows core fields, child twins, and an inline
// editor for adapter bindings (slot → instance) that PUTs to /twins/:id/bindings.
export function TwinDetailPage() {
  const { id = '' } = useParams();
  // Keyed by id, so another twin starts from clean state and is never shown, or
  // saved over, with this one's data.
  return <TwinDetail key={id} id={id} />;
}

function TwinDetail({ id }: { id: string }) {
  const [twin, setTwin] = useState<Twin | null>(null);
  const [adapters, setAdapters] = useState<HealthAdapter[]>([]);
  // Why the adapters are unknown, or null. Kept apart from err: the twin can be
  // read, and saved, without them.
  const [adaptersErr, setAdaptersErr] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [reloadErr, setReloadErr] = useState<string | null>(null);
  const [savingBindings, setSavingBindings] = useState(false);
  const [saved, setSaved] = useState(false);
  const [draftBindings, setDraftBindings] = useState<Record<string, string>>({});
  // True while the draft holds a choice that was not sent, so a reload must not
  // overwrite it. A ref and not state, because load runs in a closure made
  // before the edit.
  const edited = useRef(false);

  // Returns why it failed, or null: each caller words the failure its own way.
  const load = async (): Promise<string | null> => {
    try {
      const [t, h] = await Promise.all([
        api.get<Twin>(`/twins/${id}`),
        api.get<HealthResponse>('/health/details').then(
          (res) => ({ adapters: res.adapters, error: null }),
          (e: unknown) => ({ adapters: [] as HealthAdapter[], error: describe(e) }),
        ),
      ]);
      setTwin(t);
      setAdapters(h.adapters);
      setAdaptersErr(h.error);
      if (!edited.current) setDraftBindings(t.adapter_bindings ?? {});
      setErr(null);
      setReloadErr(null);
      return null;
    } catch (e) {
      return describe(e);
    }
  };

  useEffect(() => { void load().then(setErr); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [id]);

  // A bound slot with no adapter is listed too: saving still sends its binding.
  const bindings = [...Object.entries(twin?.adapter_bindings ?? {}), ...Object.entries(draftBindings)]
    .filter(([, instance]) => instance);
  const slots = Array.from(new Set([...adapters.map((a) => a.slot), ...bindings.map(([slot]) => slot)])).sort();

  const saveBindings = async () => {
    setSavingBindings(true);
    setSaved(false);
    setErr(null);
    setReloadErr(null);
    try {
      edited.current = false;
      await api.put<Twin>(`/twins/${id}/bindings`, { adapter_bindings: draftBindings });
      // The save stands even if reading it back fails.
      setReloadErr(await load());
      setSaved(true);
    } catch (e) {
      // A refused save leaves the choices unsent.
      edited.current = true;
      // Say which request failed and that the choices are still there to resend.
      setErr(`Could not save bindings: ${describe(e)}. Your choices are kept; save again to retry.`);
    } finally {
      setSavingBindings(false);
    }
  };

  if (!twin) {
    // A live region: text that appears on its own is silent to a screen reader.
    if (!err) return <p className="muted" role="status">Loading…</p>;
    return (
      <>
        <p className="muted small"><Link to="/twins">← Twins</Link></p>
        <p className="pill red" role="alert">
          Could not load this twin: {err}. Check that the server is running, then retry.
        </p>
        <div className="row" style={{ marginTop: 12 }}>
          <button onClick={() => void load().then(setErr)}>Retry</button>
        </div>
      </>
    );
  }

  return (
    <>
      <p className="muted small"><Link to="/twins">← Twins</Link></p>
      {/* A failed save keeps the page, so the bindings being edited are not lost. */}
      {err && <p className="pill red" role="alert">{err}</p>}
      {reloadErr && (
        <div className="row">
          <p className="pill red" role="alert">
            Could not reload this twin: {reloadErr}. What is shown may be out of date.
          </p>
          <button onClick={() => void load().then(setReloadErr)}>Retry</button>
        </div>
      )}
      <h1>{twin.name}</h1>
      <div className="row" style={{ marginBottom: 16 }}>
        <span className="pill">{twin.kind}</span>
        <span className="pill accent">{twin.domain}</span>
        <span className="muted small mono">id: {twin.id}</span>
      </div>

      <div className="card">
        <h3 id="twin-bindings-title">Adapter Bindings</h3>
        <p className="muted small">Map slot → instance. Empty means fall back to the slot's default.</p>
        {adaptersErr && (
          <div className="row">
            <p className="pill red" role="alert">
              Could not read the adapters: {adaptersErr}. Only saved bindings are listed.
            </p>
            <button onClick={() => void load().then(setReloadErr)}>Retry</button>
          </div>
        )}
        {/* Named by its heading, as the other tables are, so a screen reader
            listing tables says which one this is. */}
        <table style={{ marginTop: 12 }} aria-labelledby="twin-bindings-title">
          <thead>
            <tr><th>Slot</th><th>Instance</th><th>Active types</th></tr>
          </thead>
          <tbody>
            {slots.map((slot) => {
              const slotAdapters = adapters.filter((a) => a.slot === slot);
              // Bound instances the server lacks, saved or chosen. Without an
              // option the select cannot show them.
              const unknown = Array.from(
                new Set(bindings.filter(([s]) => s === slot).map(([, instance]) => instance)),
              ).filter((instance) => !slotAdapters.some((a) => a.instance === instance));
              return (
                <tr key={slot}>
                  <td className="mono small">{slot}</td>
                  <td>
                    <select
                      aria-label={`Instance for ${slot}`}
                      value={draftBindings[slot] ?? ''}
                      onChange={(e) => {
                        setSaved(false);
                        edited.current = true;
                        setDraftBindings({ ...draftBindings, [slot]: e.target.value });
                      }}
                    >
                      <option value="">(default)</option>
                      {slotAdapters.map((a) => (
                        <option key={a.instance} value={a.instance}>{a.instance} ({a.type})</option>
                      ))}
                      {unknown.map((instance) => (
                        <option key={instance} value={instance}>
                          {adaptersErr ? instance : `${instance} (not configured on this server)`}
                        </option>
                      ))}
                    </select>
                  </td>
                  <td className="small muted">{slotAdapters.map((a) => a.type).join(', ')}</td>
                </tr>
              );
            })}
            {/* Without this the table is a header over nothing, which reads as
                a page that failed to load rather than a server with no adapters. */}
            {slots.length === 0 && !adaptersErr && (
              <tr><td colSpan={3} className="muted">No adapters are configured on this server, so there is nothing to bind.</td></tr>
            )}
          </tbody>
        </table>
        <div className="row" style={{ marginTop: 12 }}>
          <button className="primary" onClick={() => void saveBindings()} disabled={savingBindings}>
            {savingBindings ? 'Saving…' : 'Save bindings'}
          </button>
          {/* Saving reloads the same values, so without this a success looks like nothing happened. */}
          {saved && <span className="muted small" role="status">Bindings saved.</span>}
        </div>
      </div>

      {twin.children && twin.children.length > 0 && (
        <div className="card" style={{ marginTop: 16 }}>
          <h3>Child twins</h3>
          <ul>
            {twin.children.map((c) => <li key={c}><Link to={`/twins/${c}`}>{c}</Link></li>)}
          </ul>
        </div>
      )}
    </>
  );
}
