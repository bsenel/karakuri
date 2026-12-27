import { useEffect, useState } from 'react';
import { api } from '@/api/client';
import { describe } from '@/api/useApi';
import type { HealthResponse } from '@/api/types';

export function HealthPage() {
  const [h, setH] = useState<HealthResponse | null>(null);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    const load = async () => {
      try {
        setH(await api.get<HealthResponse>('/health/details'));
        setErr(null);
      } catch (e) { setErr(describe(e)); }
    };
    void load();
    const id = setInterval(load, 5000);
    return () => clearInterval(id);
  }, []);

  // Only before the first answer: a later failed poll keeps what was read.
  if (err && !h) {
    return (
      <>
        <h1>Health</h1>
        {/* Live regions: text that appears on its own is silent to a screen
            reader, so a failed read would go unnoticed. */}
        <p><span className="pill red" role="alert">{err}</span></p>
        <p className="muted">
          Could not read the server's health. Check that the server is running.
          Trying again every 5 seconds.
        </p>
      </>
    );
  }
  if (!h) {
    return (
      <>
        <h1>Health</h1>
        <p className="muted" role="status">Loading…</p>
      </>
    );
  }

  const bySlot = new Map<string, typeof h.adapters>();
  for (const a of h.adapters ?? []) {
    const cur = bySlot.get(a.slot) ?? [];
    cur.push(a);
    bySlot.set(a.slot, cur);
  }

  // "down" is not a failed connection: the server only reports whether it set up
  // a way to call each provider (an API key or a command-line tool).
  const down = Object.entries(h.providers ?? {}).filter(([, ok]) => !ok).map(([name]) => name);
  // These two are never up: they run as CLI agents, not as providers.
  const agentOnly: string[] = down.filter((n) => n === 'cursor' || n === 'copilot');
  const unset = down.filter((n) => !agentOnly.includes(n));

  return (
    <>
      <h1>Health</h1>
      {err && (
        <>
          <p><span className="pill red" role="alert">{err}</span></p>
          <p className="muted">
            Could not read the server's health. Check that the server is running.
            Trying again every 5 seconds. What is below is from the last successful read.
          </p>
        </>
      )}

      <h2>Providers</h2>
      <div className="row" style={{ flexWrap: 'wrap' }}>
        {Object.entries(h.providers ?? {}).map(([name, ok]) => (
          <span key={name} className={`pill ${ok ? 'green' : ''}`}>{name}: {ok ? 'up' : 'down'}</span>
        ))}
      </div>
      {unset.length > 0 && (
        <p className="muted">
          Down: {unset.join(', ')}. The server has no API key or command-line tool for it. Set
          one in the server's environment, then restart the server.
        </p>
      )}
      {agentOnly.length > 0 && (
        <p className="muted">
          Always down here: {agentOnly.join(', ')}. They work only as CLI agents
          (tools.cli_agents in the server's configuration).
        </p>
      )}
      {/* A bare heading over nothing reads as a page still loading. */}
      {Object.keys(h.providers ?? {}).length === 0 && (
        <p className="muted">No providers are configured.</p>
      )}

      <h2>Adapters</h2>
      {bySlot.size === 0 && <p className="muted">No adapters are configured.</p>}
      {Array.from(bySlot.entries()).map(([slot, list]) => (
        <div key={slot} className="card" style={{ marginBottom: 12 }}>
          <h3>{slot}</h3>
          {/* One table per slot: the name tells a screen reader which one it is in. */}
          <table aria-label={`${slot} adapters`}>
            <thead><tr><th>Instance</th><th>Type</th><th>Active</th><th>Default</th></tr></thead>
            <tbody>
              {list.map((a) => (
                <tr key={a.instance}>
                  <td className="mono small">{a.instance}</td>
                  <td>{a.type}</td>
                  <td>{a.active ? <span className="pill green">yes</span> : <span className="pill">no</span>}</td>
                  {/* A bare star is read as "black star" or skipped, and says
                      nothing about what it marks; an empty cell reads as unknown. */}
                  <td>
                    {a.is_default
                      ? <span role="img" aria-label="default" title="Default">★</span>
                      : <span role="img" aria-label="not default" />}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ))}

      <h2>Git + Exporters</h2>
      <pre className="payload">{JSON.stringify({ git: h.git, exporters: h.exporters }, null, 2)}</pre>
    </>
  );
}
