import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});
vi.mock('@/auth/AuthProvider', () => ({ useAuth: () => ({ can: () => true, identity: null }) }));

import { UsersPage } from './UsersPage';

describe('UsersPage accessibility', () => {
  beforeEach(() => {
    get.mockReset();
  });

  it('names the principal on each delete and revoke button', async () => {
    get.mockImplementation((path: string) => {
      if (path === '/auth/users') return Promise.resolve([{ id: 'alice' }, { id: 'bob' }]);
      if (path === '/auth/bindings') {
        return Promise.resolve([
          { id: 'b1', principal_id: 'alice', role: 'viewer', scope: '*' },
          { id: 'b2', principal_id: 'bob', role: 'viewer', scope: '*' },
        ]);
      }
      return Promise.resolve([]);
    });

    render(<UsersPage />);
    expect(await screen.findByRole('button', { name: 'Delete alice' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Delete bob' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Revoke viewer from alice' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Revoke viewer from bob' })).toBeInTheDocument();
  });
});
