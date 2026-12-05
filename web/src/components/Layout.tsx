import { NavLink, Outlet } from 'react-router-dom';
import { useAuth } from '@/auth/AuthProvider';
import { visibleNavigation } from '@/auth/permissions';
import { StopAllControl } from './StopAllControl';

const count = (n: number, noun: string) => `${n} ${noun}${n === 1 ? '' : 's'}`;

export function Layout() {
  const { health, identity, can, logout } = useAuth();
  // The navigation shows what this principal can actually open. Hiding a link
  // is a courtesy rather than a control — the server refuses either way — but a
  // menu full of items that answer 403 teaches people to ignore errors.
  const links = visibleNavigation(can);

  return (
    <div className="layout">
      <nav className="topnav" aria-label="Main">
        {/* The glyph is decoration; a screen reader may read out its Unicode name. */}
        <span className="brand"><span aria-hidden="true">⌬</span> Karakuri</span>
        {links.map((entry) => (
          <NavLink
            key={entry.to}
            to={entry.to}
            className={({ isActive }) => (isActive ? 'active' : '')}
          >
            {entry.label}
          </NavLink>
        ))}
        <div className="grow" />
        {health && (
          <span className="small muted">
            {count(Object.values(health.providers).filter(Boolean).length, 'provider')} ·{' '}
            {count(health.adapters.filter((a) => a.active).length, 'adapter')}
          </span>
        )}
        {identity && (
          <span className="small muted" title={identity.roles.join(', ')}>
            {identity.principal.name || identity.principal.id}
          </span>
        )}
        {/* On every page, for the moment something is wrong everywhere. */}
        <StopAllControl />
        <button className="linklike small" onClick={() => void logout()}>
          Sign out
        </button>
      </nav>
      <main className="main">
        <Outlet />
      </main>
    </div>
  );
}
