import { useState } from 'react';
import { api } from '@/api/client';
import { describe } from '@/api/useApi';
import type { MemoryEntry, MemoryQuery } from '@/api/types';

const TIERS = ['working', 'episodic', 'semantic', 'procedural'] as const;

export function MemoryPage() {
  const [agent, setAgent] = useState('');
  const [twin, setTwin] = useState('');
  const [text, setText] = useState('');
  // Kept as typed: Number('') is 0, which would refill a cleared field.
  const [topK, setTopK] = useState('10');
  const [selected, setSelected] = useState<string[]>(['episodic', 'semantic']);
  const [results, setResults] = useState<MemoryEntry[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  // How the last recall ended; null until one has been run.
  const [ran, setRan] = useState<'ok' | 'failed' | null>(null);

  // The server reads top_k 0 as its own default and no tiers as every tier,
  // so neither is sent: the results would not be what the form shows.
  const topKError = Number.isInteger(Number(topK)) && Number(topK) >= 1
    ? null
    : 'Enter a whole number of 1 or more for Top K.';
  const tiersError = selected.length > 0 ? null : 'Tick at least one tier.';

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (topKError || tiersError) return;
    setLoading(true);
    // The rows on screen answer the previous query, not this one.
    setResults([]);
    try {
      const q: MemoryQuery = {
        agent_id: agent || undefined,
        twin_id: twin || undefined,
        query: text || undefined,
        tiers: selected,
        top_k: Number(topK),
      };
      const r = await api.post<MemoryEntry[]>('/memory/recall', q);
      setResults(r ?? []);
      setErr(null);
      setRan('ok');
    } catch (e) {
      setResults([]);
      setErr(describe(e));
      setRan('failed');
    }
    finally { setLoading(false); }
  };

  return (
    <>
      <h1>Memory recall</h1>
      {/* noValidate: the inline messages replace the browser's own bubble. */}
      <form onSubmit={submit} className="card col" noValidate>
        <div className="row">
          <div className="grow">
            <label htmlFor="memory-agent">Agent ID</label>
            <input id="memory-agent" value={agent} onChange={(e) => setAgent(e.target.value)} placeholder="(any)" />
          </div>
          <div className="grow">
            <label htmlFor="memory-twin">Twin ID</label>
            <input id="memory-twin" value={twin} onChange={(e) => setTwin(e.target.value)} placeholder="(any)" />
          </div>
          <div>
            <label htmlFor="memory-top-k">Top K</label>
            <input
              id="memory-top-k"
              type="number"
              min={1}
              value={topK}
              onChange={(e) => setTopK(e.target.value)}
              aria-invalid={topKError !== null}
              aria-describedby={topKError ? 'memory-top-k-error' : undefined}
            />
          </div>
        </div>
        <div>
          <label htmlFor="memory-query">Query</label>
          <input
            id="memory-query"
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="search text…"
            aria-describedby="memory-query-hint"
          />
          {/* The words krk memory recall --help uses for --query. */}
          <p id="memory-query-hint" className="muted small">
            Text sent with the request; the server does not filter by it yet, so leaving it out returns
            the same entries.
          </p>
        </div>
        <div>
          <label id="memory-tiers">Tiers</label>
          <div
            className="row"
            role="group"
            aria-labelledby="memory-tiers"
            aria-describedby={tiersError ? 'memory-tiers-error' : undefined}
          >
            {TIERS.map((t) => (
              <label key={t} className="row small" style={{ display: 'inline-flex', margin: 0 }}>
                <input
                  type="checkbox"
                  style={{ width: 'auto' }}
                  checked={selected.includes(t)}
                  onChange={(e) =>
                    setSelected(e.target.checked ? [...selected, t] : selected.filter((x) => x !== t))
                  }
                />
                <span style={{ marginLeft: 4 }}>{t}</span>
              </label>
            ))}
          </div>
        </div>
        {topKError && <p id="memory-top-k-error" className="error" role="alert">{topKError}</p>}
        {tiersError && <p id="memory-tiers-error" className="error" role="alert">{tiersError}</p>}
        <button className="primary" type="submit" disabled={loading}>Recall</button>
      </form>

      {/* Names the request, as the other pages do: the server's text alone may not say what was asked. */}
      {err && <p className="pill red" role="alert">Could not recall memories: {err}</p>}

      {/* No count while recalling: a 0 would read as the answer. */}
      <h2>{loading ? 'Results' : `Results (${results.length})`}</h2>
      <table aria-label="Memory results">
        <thead><tr><th>Tier</th><th>Agent</th><th>Twin</th><th>Content</th><th>Confidence</th><th>When</th></tr></thead>
        <tbody>
          {results.map((r) => (
            <tr key={r.id}>
              <td><span className="pill accent">{r.tier}</span></td>
              <td className="mono small">{r.agent_id}</td>
              <td className="mono small">{r.twin_id ?? '—'}</td>
              <td style={{ maxWidth: 480 }}>{r.content}</td>
              <td className="mono small">{r.confidence?.toFixed?.(2) ?? '—'}</td>
              <td className="muted small">{new Date(r.created_at).toLocaleString()}</td>
            </tr>
          ))}
          {loading && (
            // The role sits on a span: on the cell it would replace the cell role.
            <tr><td colSpan={6} className="muted"><span role="status">Recalling…</span></td></tr>
          )}
          {!loading && results.length === 0 && (
            // A live region, as Recalling… is: a recall that found nothing
            // otherwise ends in silence for a screen reader.
            <tr><td colSpan={6} className="muted"><span role="status">
              {ran === 'ok' && 'No memories matched. Try more tiers, or clear the agent and twin filters.'}
              {ran === 'failed' && 'The recall failed, so there are no results to show.'}
              {ran === null && 'No results yet — run a recall query.'}
            </span></td></tr>
          )}
        </tbody>
      </table>
    </>
  );
}
