import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '@/api/client';
import { describe } from '@/api/useApi';
import { StatusPill } from '@/components/StatusPill';
import type { Objective, ObjectiveTemplate, Twin } from '@/api/types';

// Reads one of the create form's choice lists. It fails on its own: a person
// who may not list twins can still read and create objectives.
async function readChoice<T>(
  path: string,
  keep: (items: T[]) => void,
  report: (why: string | null) => void,
) {
  try {
    keep((await api.get<T[]>(path)) ?? []);
    report(null);
  } catch (e) {
    report(describe(e));
  }
}

// The twin by name where it is known; otherwise the ID, which is still
// something to search for.
function TwinCell({ id, twins }: { id?: string; twins: Twin[] }) {
  const twin = twins.find((t) => t.id === id);
  if (twin) return <Link to={`/twins/${twin.id}`}>{twin.name}</Link>;
  return <span className="mono small">{id ?? '—'}</span>;
}

export function ObjectivesPage() {
  const [items, setItems] = useState<Objective[]>([]);
  const [templates, setTemplates] = useState<ObjectiveTemplate[]>([]);
  const [twins, setTwins] = useState<Twin[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const [templatesErr, setTemplatesErr] = useState<string | null>(null);
  const [twinsErr, setTwinsErr] = useState<string | null>(null);
  // Whether the list has been read at least once. `err` alone cannot say:
  // a failed create sets it too, and the list is still known then.
  const [loaded, setLoaded] = useState(false);
  // Title of the objective just created, so a successful create is announced
  // rather than leaving the user to spot a new row in the table.
  const [created, setCreated] = useState<string | null>(null);
  // A create in flight: the button stays disabled so a second press cannot
  // make a duplicate objective.
  const [creating, setCreating] = useState(false);

  // Create form
  const [title, setTitle] = useState('');
  const [twinID, setTwinID] = useState('');
  const [domain, setDomain] = useState('software');
  const [templateID, setTemplateID] = useState('');
  // Kept as typed: Number('') is 0, which would refill a cleared field.
  const [maxIter, setMaxIter] = useState('20');
  // Set by a refused submit. `required` accepts a title of spaces, and `min`
  // says nothing about a cleared number field.
  const [titleRefused, setTitleRefused] = useState(false);
  const [maxIterRefused, setMaxIterRefused] = useState(false);

  const load = async () => {
    const list = api.get<Objective[]>('/objectives');
    void readChoice('/objectives/templates', setTemplates, setTemplatesErr);
    void readChoice('/twins', setTwins, setTwinsErr);
    try {
      setItems((await list) ?? []);
      setErr(null);
      setLoaded(true);
    } catch (e) {
      // The load and the create share one alert, so each says which it was.
      setErr(`Could not load objectives: ${describe(e)}`);
    }
  };

  useEffect(() => { void load(); }, []);

  // Clears the alert first, so the table shows "Loading…" while the retry is
  // in flight; leaving it up made a second failure look like the click did nothing.
  const retry = () => {
    setErr(null);
    void load();
  };

  const validMaxIter = (value: string) => Number.isInteger(Number(value)) && Number(value) >= 1;

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    setCreated(null);
    const blankTitle = !title.trim();
    const badMaxIter = !validMaxIter(maxIter);
    setTitleRefused(blankTitle);
    setMaxIterRefused(badMaxIter);
    if (blankTitle || badMaxIter) return;
    setCreating(true);
    try {
      await api.post<Objective>('/objectives/', {
        title,
        domain,
        twin_id: twinID || undefined,
        template_id: templateID || undefined,
        max_iterations: Number(maxIter),
      });
      setCreated(title);
      setTitle('');
      await load();
    } catch (e) {
      setErr(`Could not create objective “${title}”: ${describe(e)}`);
    } finally {
      setCreating(false);
    }
  };

  return (
    <>
      <h1>Objectives</h1>

      <div className="card" style={{ marginBottom: 16 }}>
        <h3>Create</h3>
        <form onSubmit={create} className="col">
          <div className="row">
            <div className="grow">
              <label htmlFor="objective-title">Title</label>
              <input
                id="objective-title"
                value={title}
                onChange={(e) => {
                  setTitle(e.target.value);
                  if (e.target.value.trim()) setTitleRefused(false);
                }}
                required
                aria-invalid={titleRefused || undefined}
                aria-describedby={titleRefused ? 'objective-title-error' : undefined}
              />
            </div>
            <div>
              <label htmlFor="objective-max-iterations">Max iterations</label>
              <input
                id="objective-max-iterations"
                type="number"
                min={1}
                value={maxIter}
                onChange={(e) => {
                  setMaxIter(e.target.value);
                  if (validMaxIter(e.target.value)) setMaxIterRefused(false);
                }}
                aria-invalid={maxIterRefused || undefined}
                aria-describedby={maxIterRefused ? 'objective-max-iterations-error' : undefined}
              />
            </div>
          </div>
          {titleRefused && (
            <p id="objective-title-error" className="error" role="alert">
              Title is blank; give the objective a name, e.g. Ship the export endpoint.
            </p>
          )}
          {maxIterRefused && (
            <p id="objective-max-iterations-error" className="error" role="alert">
              Enter a whole number of 1 or more for Max iterations.
            </p>
          )}
          <div className="row">
            <div className="grow">
              <label htmlFor="objective-twin">Twin</label>
              <select id="objective-twin" value={twinID} onChange={(e) => setTwinID(e.target.value)}>
                <option value="">(none)</option>
                {twins.map((t) => <option key={t.id} value={t.id}>{t.name} ({t.kind})</option>)}
              </select>
            </div>
            <div className="grow">
              <label htmlFor="objective-domain">Domain</label>
              <input id="objective-domain" value={domain} onChange={(e) => setDomain(e.target.value)} />
            </div>
            <div className="grow">
              <label htmlFor="objective-template">Template</label>
              <select id="objective-template" value={templateID} onChange={(e) => setTemplateID(e.target.value)}>
                <option value="">(none)</option>
                {templates.map((t) => <option key={t.id} value={t.id}>{t.title}</option>)}
              </select>
            </div>
            <button className="primary" type="submit" disabled={creating}>
              {creating ? 'Creating…' : 'Create'}
            </button>
          </div>
          {/* Held back until the list is read: if that failed too, its alert
              and Retry are the thing to act on. */}
          {loaded && templatesErr && (
            <p className="muted small" role="status">Could not load templates: {templatesErr}</p>
          )}
          {loaded && twinsErr && (
            <p className="muted small" role="status">Could not load twins: {twinsErr}</p>
          )}
          {created && <p className="muted small" role="status">Created objective “{created}”.</p>}
        </form>
      </div>

      {err && (
        <p>
          {/* Live regions: text that appears on its own is silent to a screen
              reader, so a failed load or create would go unnoticed. */}
          <span className="pill red" role="alert">{err}</span>{' '}
          {!loaded && <button onClick={retry}>Retry</button>}
        </p>
      )}
      <table aria-label="Objectives">
        <thead><tr><th>Title</th><th>Domain</th><th>Status</th><th>Twin</th><th>Created</th></tr></thead>
        <tbody>
          {items.map((o) => (
            <tr key={o.id}>
              <td><Link to={`/objectives/${o.id}`}>{o.title}</Link></td>
              <td>{o.domain}</td>
              <td><StatusPill status={o.status} /></td>
              <td><TwinCell id={o.twin_id} twins={twins} /></td>
              <td className="muted small">{new Date(o.created_at).toLocaleString()}</td>
            </tr>
          ))}
          {/* Neither "not loaded yet" nor "could not load" is "no objectives". */}
          {!loaded && !err && (
            <tr><td colSpan={5} className="muted"><span role="status">Loading…</span></td></tr>
          )}
          {loaded && items.length === 0 && (
            <tr>
              <td colSpan={5} className="muted">
                No objectives yet. Create one above, or run <code>krk objective create</code>.
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </>
  );
}
