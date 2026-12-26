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

describe('TwinDetailPage failed save', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
  });

  it('says the save failed and what to do next', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/health/details'
          ? { adapters: [] }
          : { id: 't1', name: 'Platform team', kind: 'team', domain: 'software' },
      ),
    );
    put.mockRejectedValue(new Error('boom'));

    render(
      <MemoryRouter initialEntries={['/twins/t1']}>
        <Routes>
          <Route path="/twins/:id" element={<TwinDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Save bindings' }));

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'Could not save bindings: boom. Your choices are kept; save again to retry.',
      ),
    );
  });

  it('says the bindings were saved but could not be read back, and retries', async () => {
    const answer = (path: string) =>
      Promise.resolve(
        path === '/health/details'
          ? { adapters: [] }
          : { id: 't1', name: 'Platform team', kind: 'team', domain: 'software' },
      );
    get.mockImplementation(answer);
    put.mockResolvedValue({});

    render(
      <MemoryRouter initialEntries={['/twins/t1']}>
        <Routes>
          <Route path="/twins/:id" element={<TwinDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );
    const save = await screen.findByRole('button', { name: 'Save bindings' });
    get.mockRejectedValue(new Error('boom'));
    fireEvent.click(save);

    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Bindings saved.'));
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not reload this twin: boom. What is shown may be out of date.',
    );

    get.mockImplementation(answer);
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
    expect(screen.getByRole('status')).toHaveTextContent('Bindings saved.');
  });
});
