import { useMemo, useState } from 'react';
import { api } from '@/api/client';
import { describe, useFetch } from '@/api/useApi';
import { useAuth } from '@/auth/AuthProvider';
import { Actions } from '@/auth/permissions';
import { RequirePermission } from '@/components/RequirePermission';

interface Container {
  id: string;
  kind: 'org' | 'team' | 'project' | string;
  name: string;
  parent_id?: string;
}

export function OrgsPage() {
  return (
    <RequirePermission action={Actions.containerRead} what="the tenancy tree">
      <Orgs />
    </RequirePermission>
  );
}

/**
 * The tenancy tree: organisations, the teams inside them, and projects.
 *
 * Projects are rendered apart from the tree rather than inside it, because that
 * is what they are — a project can hold twins from more than one organisation,
 * which is the case a path-shaped hierarchy cannot express and the reason
 * Phase 17 chose scope sets (ADR 010). Drawing one inside a single org would be
 * drawing a lie.
 */
function Orgs() {
  const { can } = useAuth();
  const containers = useFetch<Container[]>('/containers');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  // A new or vanished row says nothing to a screen reader on its own.
  const [done, setDone] = useState<string | null>(null);

  const mayWrite = can(Actions.containerWrite);
  const { orgs, teamsByOrg, projects } = useMemo(() => {
    const all = containers.data ?? [];
    const orgs = all.filter((c) => c.kind === 'org').sort(byName);
    const projects = all.filter((c) => c.kind === 'project').sort(byName);
    const teamsByOrg = new Map<string, Container[]>();
    for (const team of all.filter((c) => c.kind === 'team')) {
      const key = team.parent_id ?? '';
      teamsByOrg.set(key, [...(teamsByOrg.get(key) ?? []), team].sort(byName));
    }
    return { orgs, teamsByOrg, projects };
  }, [containers.data]);

  const create = async (kind: string, name: string, parentID: string) => {
    setError(null);
    setDone(null);
    try {
      await api.post('/containers', { kind, name, parent_id: parentID });
      setDone(`Added ${noun(kind)} "${name}".`);
      containers.reload();
      return true;
    } catch (e) {
      // Three add rows share this one alert, so it says which add failed.
      setError(`Could not add ${noun(kind)} "${name}": ${describe(e)}`);
      return false;
    }
  };

  const remove = async (c: Container) => {
    if (!window.confirm(`Delete ${noun(c.kind)} "${c.name}"?`)) return;
    setBusy(c.id);
    setError(null);
    setDone(null);
    try {
      await api.del(`/containers/${encodeURIComponent(c.id)}`);
      setDone(`Deleted ${noun(c.kind)} "${c.name}".`);
      containers.reload();
    } catch (e) {
      // The server refuses a container with anything in it, which is the
      // message worth showing rather than a generic failure; the prefix says
      // which row it was about.
      setError(`Could not delete ${noun(c.kind)} "${c.name}": ${describe(e)}`);
    } finally {
      setBusy(null);
    }
  };

  if (containers.error && !containers.data) {
    return (
      <>
        <p className="error" role="alert">Could not load organisations: {containers.error}</p>
        <div className="row" style={{ marginTop: 12 }}>
          <button onClick={containers.reload}>Retry</button>
        </div>
      </>
    );
  }
  // Only the first read, loading or failed, replaces the page: a reload after a
  // write keeps the rows, the status line and whatever is typed in the other add
  // fields.
  if (containers.loading && !containers.data) return <p className="muted" role="status">Loading…</p>;

  return (
    <>
      <h1>Organisations</h1>
      <p className="muted small">
        The tenancy tree. A binding scoped to an organisation covers everything inside it,
        and the label a binding stores is the container's ID — so renaming one here
        rewrites no policy.
      </p>

      {error && <p className="error" role="alert">{error}</p>}
      {done && <p className="muted small" role="status">{done}</p>}
      {containers.error && (
        <div className="row">
          <p className="error" role="alert">
            Could not refresh organisations: {containers.error}. What is shown may be out of date.
          </p>
          <button onClick={containers.reload}>Retry</button>
        </div>
      )}

      {mayWrite && <CreateRow noun="organisation" onCreate={(name) => create('org', name, '')} />}

      {orgs.length === 0 && (
        <p className="muted">
          No organisations yet. Add one above, or run <code>krk org create --name acme</code>.
        </p>
      )}

      {orgs.map((org) => (
        <div className="card" key={org.id} style={{ marginTop: 12 }}>
          <div className="row">
            <strong>{org.name}</strong>
            <span className="mono muted small">{org.id}</span>
            <div className="grow" />
            {mayWrite && (
              <button
                className="linklike small"
                disabled={busy === org.id}
                onClick={() => void remove(org)}
                aria-label={`Delete organisation ${org.name}`}
              >
                delete
              </button>
            )}
          </div>

          <ul style={{ margin: '8px 0 0 0' }}>
            {(teamsByOrg.get(org.id) ?? []).map((team) => (
              <li key={team.id} className="row">
                <span>{team.name}</span>
                <span className="mono muted small">{team.id}</span>
                <div className="grow" />
                {mayWrite && (
                  <button
                    className="linklike small"
                    disabled={busy === team.id}
                    onClick={() => void remove(team)}
                    aria-label={`Delete team ${team.name}`}
                  >
                    delete
                  </button>
                )}
              </li>
            ))}
            {(teamsByOrg.get(org.id) ?? []).length === 0 && (
              <li className="muted small">no teams</li>
            )}
          </ul>

          {mayWrite && (
            <CreateRow
              noun="team"
              parent={org.name}
              onCreate={(name) => create('team', name, org.id)}
            />
          )}
        </div>
      ))}

      <h2>Projects</h2>
      <p className="muted small">
        A project can hold twins from more than one organisation, which is why it sits
        beside the tree rather than inside it.
      </p>
      {mayWrite && <CreateRow noun="project" onCreate={(name) => create('project', name, '')} />}
      {/* Says what fills the list, as the organisations empty state does. */}
      {projects.length === 0 && (
        <p className="muted">
          No projects yet. Add one above, or run <code>krk project create --name platform</code>.
        </p>
      )}
      <ul>
        {projects.map((p) => (
          <li key={p.id} className="row">
            <span>{p.name}</span>
            <span className="mono muted small">{p.id}</span>
            <div className="grow" />
            {mayWrite && (
              <button
                className="linklike small"
                disabled={busy === p.id}
                onClick={() => void remove(p)}
                aria-label={`Delete project ${p.name}`}
              >
                delete
              </button>
            )}
          </li>
        ))}
      </ul>
    </>
  );
}

// Three of these share a page, so each button names what it adds.
function CreateRow({
  noun,
  parent,
  onCreate,
}: {
  noun: string;
  /** Names the organisation, since every organisation has its own add row. */
  parent?: string;
  onCreate: (name: string) => Promise<boolean>;
}) {
  const [name, setName] = useState('');
  const [pending, setPending] = useState(false);
  const label = `New ${noun}`;
  const submit = async () => {
    const sent = name.trim();
    if (!sent || pending) return;
    setPending(true);
    // A refused name stays in the field, to be corrected and sent again.
    if (await onCreate(sent)) setName((now) => (now.trim() === sent ? '' : now));
    setPending(false);
  };
  return (
    // A form, so Enter in the field adds rather than doing nothing.
    <form
      className="row"
      style={{ marginTop: 8 }}
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <input
        placeholder={label}
        value={name}
        onChange={(e) => setName(e.target.value)}
        aria-label={parent ? `${label} in ${parent}` : label}
      />
      <button
        type="submit"
        disabled={!name.trim() || pending}
        aria-label={parent ? `Add ${noun} to ${parent}` : undefined}
      >
        Add {noun}
      </button>
    </form>
  );
}

// The API says "org"; the page says "organisation", as its buttons do.
function noun(kind: string) {
  return kind === 'org' ? 'organisation' : kind;
}

function byName(a: Container, b: Container) {
  return a.name.localeCompare(b.name);
}
