import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stubs have to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get, put } = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put, del: vi.fn() } };
});

import { TwinDetailPage } from './TwinDetailPage';

const parent = { id: 't1', name: 'Platform team', kind: 'team', domain: 'software', children: ['t2'] };

describe('TwinDetailPage moving to another twin', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
  });

  it('drops the parent twin while the child loads, and when it cannot', async () => {
    let fail: (e: unknown) => void = () => {};
    const child = new Promise((_, reject) => { fail = reject; });
    get.mockImplementation((path: string) => {
      if (path === '/twins/t2') return child;
      return Promise.resolve(path === '/health/details' ? { adapters: [] } : parent);
    });

    render(
      <MemoryRouter initialEntries={['/twins/t1']}>
        <Routes>
          <Route path="/twins/:id" element={<TwinDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole('link', { name: 't2' }));

    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Loading…'));
    expect(screen.queryByRole('heading', { name: 'Platform team' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Save bindings' })).not.toBeInTheDocument();

    fail(new Error('boom'));
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('Could not load this twin: boom'),
    );
    expect(screen.queryByRole('button', { name: 'Save bindings' })).not.toBeInTheDocument();
    expect(put).not.toHaveBeenCalled();
  });
});
