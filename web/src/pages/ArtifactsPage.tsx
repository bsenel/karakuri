import { useEffect, useRef, useState } from 'react';
import { api } from '@/api/client';
import { describe } from '@/api/useApi';
import type { Artifact } from '@/api/types';

export function ArtifactsPage() {
  const [items, setItems] = useState<Artifact[]>([]);
  const [filter, setFilter] = useState('');
  const [err, setErr] = useState<string | null>(null);
  // null until the first answer, so "not loaded" never reads as "none exist".
  const [loaded, setLoaded] = useState<'ok' | 'failed' | null>(null);
  // The objective the shown list was filtered by, '' for all of them, so an
  // empty filtered list is not reported as there being no artifacts at all.
  const [shownFor, setShownFor] = useState('');

  // Diff state
  const [sha1, setSha1] = useState('');
  const [sha2, setSha2] = useState('');
  const [diff, setDiff] = useState<string | null>(null);
  const [diffing, setDiffing] = useState(false);
  // Kept apart from err: a failed diff is reported beside the Diff button,
  // not above the list, which it says nothing about.
  const [diffErr, setDiffErr] = useState<string | null>(null);

  // Numbers the list requests, so a slow answer for an older filter is ignored.
  const listRun = useRef(0);

  const load = async (objectiveID?: string) => {
    const run = ++listRun.current;
    try {
      const q = objectiveID ? `?objective_id=${encodeURIComponent(objectiveID)}` : '';
      const list = await api.get<Artifact[]>(`/artifacts${q}`);
      if (run !== listRun.current) return;
      setItems(list ?? []);
      setShownFor(objectiveID ?? '');
      setErr(null);
      setLoaded('ok');
    } catch (e) {
      if (run !== listRun.current) return;
      setItems([]);
      setErr(describe(e));
      setLoaded('failed');
    }
  };

  useEffect(() => { void load(); }, []);

  // The filter last asked for, '' for none, whether or not it has answered.
  const [applied, setApplied] = useState('');

  const show = (objectiveID: string) => {
    setApplied(objectiveID);
    setErr(null);
    setLoaded(null);
    void load(objectiveID || undefined);
  };

  // Trimmed as the SHAs are: a pasted ID often carries a space.
  const retry = () => show(filter.trim());

  // Clears the old rows first: left up while the filtered list loads, they
  // read as the answer to the new filter.
  const apply = () => {
    setItems([]);
    retry();
  };

  const clear = () => {
    setFilter('');
    setItems([]);
    show('');
  };

  // A pasted SHA often carries a space, which would go into the path as it is.
  const shaA = sha1.trim();
  const shaB = sha2.trim();

  // Numbers the diff requests, so an answer for an older pair is ignored.
  const diffRun = useRef(0);

  // A diff answers for one pair: once either SHA changes it is dropped, as is
  // the request still in flight.
  const changeSha = (set: (v: string) => void, old: string, next: string) => {
    set(next);
    if (next.trim() === old.trim()) return;
    diffRun.current += 1;
    setDiff(null);
    setDiffErr(null);
    setDiffing(false);
  };

  const runDiff = async () => {
    if (!shaA || !shaB) return;
    const run = ++diffRun.current;
    setDiffing(true);
    setDiffErr(null);
    try {
      const res = await api.get<{ diff: string }>(
        `/artifacts/${encodeURIComponent(shaA)}/diff/${encodeURIComponent(shaB)}`,
      );
      if (run !== diffRun.current) return;
      setDiff(res.diff);
    } catch (e) {
      if (run !== diffRun.current) return;
      setDiff(null);
      setDiffErr(describe(e));
    } finally {
      if (run === diffRun.current) setDiffing(false);
    }
  };

  return (
    <>
      <h1>Artifacts</h1>

      <div className="card" style={{ marginBottom: 16 }}>
        <h3>Filter</h3>
        {/* A form, so Enter in the field applies the filter rather than doing
            nothing. */}
        <form className="row" onSubmit={(e) => { e.preventDefault(); apply(); }}>
          <div className="grow">
            <label htmlFor="artifact-objective">Objective ID</label>
            <input id="artifact-objective" value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="(all)" />
          </div>
          <button type="submit">Apply</button>
          {applied && <button type="button" onClick={clear}>Clear</button>}
        </form>
      </div>

      {err && (
        <p>
          <span className="pill red" role="alert">Could not load artifacts: {err}</span>{' '}
          <button onClick={retry}>Retry</button>
        </p>
      )}

      {/* Named, as the other pages' tables are. */}
      <table aria-label="Artifacts">
        <thead><tr><th>SHA</th><th>Objective</th><th>Agent</th><th>Kind</th><th>Size</th><th>Created</th></tr></thead>
        <tbody>
          {items.map((a) => (
            <tr key={a.sha}>
              <td className="mono small">
                {/* krk takes the whole SHA. A summary is reached by keyboard and
                    screen reader, unlike a title attribute. */}
                <details>
                  <summary><code>{a.sha.slice(0, 16)}…</code></summary>
                  <code style={{ wordBreak: 'break-all' }}>{a.sha}</code>
                </details>
                {/* "A" alone names nothing out of context; the name says which
                    artifact goes into which side of the diff below. */}
                <button onClick={() => changeSha(setSha1, sha1, a.sha)} className="small" aria-label={`Use ${a.sha.slice(0, 16)} as SHA A`}>A</button>{' '}
                <button onClick={() => changeSha(setSha2, sha2, a.sha)} className="small" aria-label={`Use ${a.sha.slice(0, 16)} as SHA B`}>B</button>
              </td>
              <td className="mono small">{a.objective_id}</td>
              <td className="mono small">{a.agent_id}</td>
              <td>{a.kind ?? '—'}</td>
              <td className="mono small">{a.size ?? '—'}</td>
              <td className="muted small">{new Date(a.created_at).toLocaleString()}</td>
            </tr>
          ))}
          {loaded === null && (
            // The role sits on a span: on the cell it would replace the cell role.
            <tr><td colSpan={6} className="muted"><span role="status">Loading…</span></td></tr>
          )}
          {loaded === 'ok' && items.length === 0 && (
            <tr><td colSpan={6} className="muted">
              {shownFor
                ? `No artifacts for objective ${shownFor}. Check the ID, or clear the filter to see them all.`
                : 'No artifacts yet. Agents store them as objectives run.'}
            </td></tr>
          )}
        </tbody>
      </table>

      <h2>Diff</h2>
      <div className="card">
        {/* A form, as the filter is, so Enter in either field runs the diff. */}
        <form className="row" onSubmit={(e) => { e.preventDefault(); void runDiff(); }}>
          <div className="grow">
            <label htmlFor="artifact-sha-a">SHA A</label>
            <input id="artifact-sha-a" value={sha1} onChange={(e) => changeSha(setSha1, sha1, e.target.value)} className="mono" />
          </div>
          <div className="grow">
            <label htmlFor="artifact-sha-b">SHA B</label>
            <input id="artifact-sha-b" value={sha2} onChange={(e) => changeSha(setSha2, sha2, e.target.value)} className="mono" />
          </div>
          <button type="submit" className="primary" disabled={!shaA || !shaB || diffing}>Diff</button>
        </form>
        {diffing && <p className="muted" role="status">Diffing…</p>}
        {diffErr && <p className="pill red" role="alert">Could not diff these artifacts: {diffErr}</p>}
        {!diffing && diff === '' && <p className="muted">No differences between these two artifacts.</p>}
        {/* It scrolls on its own, so it takes focus: the keyboard can then
            scroll it, and the name says what has been reached. */}
        {diff && (
          <pre
            className="payload"
            role="region"
            aria-label="Diff result"
            tabIndex={0}
            style={{ marginTop: 12, maxHeight: 480 }}
          >
            {diff}
          </pre>
        )}
      </div>
    </>
  );
}
