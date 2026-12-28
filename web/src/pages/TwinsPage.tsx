import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '@/api/client';
import { describe } from '@/api/useApi';
import type { Twin } from '@/api/types';

export function TwinsPage() {
  const [twins, setTwins] = useState<Twin[]>([]);
  const [loading, setLoading] = useState(true);
  // Separate, because only a failed load is worth a Retry: loading again does
  // not repeat a create.
  const [loadErr, setLoadErr] = useState<string | null>(null);
  const [createErr, setCreateErr] = useState<string | null>(null);
  // Whether the list has been read at least once. Without it a failed first
  // load renders the empty table, which says there are no twins.
  const [loaded, setLoaded] = useState(false);
  // Name of the twin just created, so a successful create is announced
  // rather than leaving the user to spot a new row in the table.
  const [created, setCreated] = useState<string | null>(null);
  // A create in flight: the button stays disabled so a second press cannot
  // make a duplicate twin.
  const [creating, setCreating] = useState(false);

  // Create form state
  const [name, setName] = useState('');
  // Set by a submit with a blank name: `required` accepts a field of spaces.
  const [nameRefused, setNameRefused] = useState(false);
  const [kind, setKind] = useState<'person' | 'team' | 'organization'>('team');
  const [domain, setDomain] = useState('software');

  const load = async () => {
    setLoading(true);
    try {
      const list = await api.get<Twin[]>('/twins');
      setTwins(list ?? []);
      setLoaded(true);
      setLoadErr(null);
    } catch (e) {
      setLoadErr(`Could not load twins: ${describe(e)}`);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { void load(); }, []);

  // Clears the alert first, so a second failure does not look like the click
  // did nothing.
  const retry = () => {
    setLoadErr(null);
    void load();
  };

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    setCreated(null);
    if (!name.trim()) {
      setNameRefused(true);
      return;
    }
    setCreating(true);
    setCreateErr(null);
    try {
      await api.post<Twin>('/twins/', { name, kind, domain });
      setCreated(name);
      setName('');
      await load();
    } catch (e) {
      setCreateErr(`Could not create twin “${name}”: ${describe(e)}`);
    } finally {
      setCreating(false);
    }
  };

  return (
    <>
      <h1>Twins</h1>

      <div className="card" style={{ marginBottom: 16 }}>
        <h3>Create</h3>
        <form onSubmit={create} className="row" style={{ alignItems: 'flex-end' }}>
          {/* htmlFor/id rather than a bare <label>: without the association a
              screen reader reads the field as unlabelled, and so does anything
              else driving the page by accessible name. */}
          <div className="grow">
            <label htmlFor="twin-name">Name</label>
            <input
              id="twin-name"
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                if (e.target.value.trim()) setNameRefused(false);
              }}
              required
              aria-invalid={nameRefused || undefined}
              aria-describedby={nameRefused ? 'twin-name-error' : undefined}
            />
          </div>
          <div>
            <label htmlFor="twin-kind">Kind</label>
            <select
              id="twin-kind"
              value={kind}
              onChange={(e) => setKind(e.target.value as typeof kind)}
            >
              <option value="person">person</option>
              <option value="team">team</option>
              <option value="organization">organization</option>
            </select>
          </div>
          <div>
            <label htmlFor="twin-domain">Domain</label>
            <input id="twin-domain" value={domain} onChange={(e) => setDomain(e.target.value)} />
          </div>
          <button className="primary" type="submit" disabled={creating}>
            {creating ? 'Creating…' : 'Create'}
          </button>
        </form>
        {nameRefused && (
          <p id="twin-name-error" className="error" role="alert">
            Name is blank; give the twin a name, e.g. Platform team.
          </p>
        )}
        {created && <p className="muted small" role="status">Created twin “{created}”.</p>}
      </div>

      {/* Live regions: text that appears on its own is silent to a screen
          reader, so a failed load or create would go unnoticed. */}
      {createErr && <p><span className="pill red" role="alert">{createErr}</span></p>}
      {loadErr && (
        <p>
          <span className="pill red" role="alert">{loadErr}</span>{' '}
          <button onClick={retry}>Retry</button>
        </p>
      )}
      {loading ? <p className="muted" role="status">Loading…</p> : loaded && (
        <table aria-label="Twins">
          <thead>
            <tr><th>Name</th><th>Kind</th><th>Domain</th><th>Bindings</th><th>Created</th></tr>
          </thead>
          <tbody>
            {twins.map((t) => (
              <tr key={t.id}>
                <td><Link to={`/twins/${t.id}`}>{t.name}</Link></td>
                <td><span className="pill">{t.kind}</span></td>
                <td>{t.domain}</td>
                <td className="mono small">
                  {Object.entries(t.adapter_bindings ?? {}).length === 0
                    ? <span className="muted">—</span>
                    : Object.entries(t.adapter_bindings ?? {}).map(([k, v]) => (
                        <div key={k}>{k}={v}</div>
                      ))}
                </td>
                <td className="muted small">{new Date(t.created_at).toLocaleString()}</td>
              </tr>
            ))}
            {twins.length === 0 && (
              <tr>
                <td colSpan={5} className="muted">
                  No twins yet. Create one above, or run <code>krk twin create --name "Platform team"</code>.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      )}
    </>
  );
}
