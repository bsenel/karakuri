import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { TwinDetailPage } from './TwinDetailPage';

const twin = { id: 't1', name: 'Platform team', kind: 'team', domain: 'software', adapter_bindings: { code: 'a' } };
const health = {
  adapters: [{ slot: 'code', instance: 'a', type: 'github', active: true, is_default: true }],
};
const failedHealth = (t: object) => (path: string) =>
  path === '/health/details' ? Promise.reject(new Error('boom')) : Promise.resolve(t);

const renderPage = () =>
  render(
    <MemoryRouter initialEntries={['/twins/t1']}>
      <Routes>
        <Route path="/twins/:id" element={<TwinDetailPage />} />
      </Routes>
    </MemoryRouter>,
  );

describe('TwinDetailPage adapters that cannot be read', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
    get.mockImplementation(failedHealth(twin));
  });

  it('shows the twin and its saved binding, and says why the adapters are missing', async () => {
    renderPage();

    expect(await screen.findByRole('heading', { name: 'Platform team' })).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Could not read the adapters: boom. Only saved bindings are listed.',
    );
    expect(screen.getByRole('combobox', { name: 'Instance for code' })).toHaveValue('a');
    expect(screen.queryByText(/not configured on this server/)).not.toBeInTheDocument();
  });

  it('does not say the server has no adapters, which is not known', async () => {
    get.mockImplementation(failedHealth({ ...twin, adapter_bindings: {} }));
    renderPage();

    await screen.findByRole('alert');
    expect(screen.queryByText(/No adapters are configured on this server/)).not.toBeInTheDocument();
  });

  it('lists the adapters after a retry', async () => {
    renderPage();
    const retry = await screen.findByRole('button', { name: 'Retry' });

    get.mockImplementation((path: string) => Promise.resolve(path === '/health/details' ? health : twin));
    fireEvent.click(retry);

    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
    expect(screen.getByRole('option', { name: 'a (github)' })).toBeInTheDocument();
  });
});
