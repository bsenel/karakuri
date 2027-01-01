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

const bindings = { code: 'gone', chat: 'slack-old' };
const twin = { id: 't1', name: 'Platform team', kind: 'team', domain: 'software', adapter_bindings: bindings };
const health = {
  adapters: [{ slot: 'code', instance: 'a', type: 'github', active: true, is_default: true }],
};

const renderPage = () =>
  render(
    <MemoryRouter initialEntries={['/twins/t1']}>
      <Routes>
        <Route path="/twins/:id" element={<TwinDetailPage />} />
      </Routes>
    </MemoryRouter>,
  );

describe('TwinDetailPage binding the server does not have', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
    get.mockImplementation((path: string) => Promise.resolve(path === '/health/details' ? health : twin));
    put.mockResolvedValue({});
  });

  it('shows the bound instance, marked as not configured', async () => {
    renderPage();

    const code = await screen.findByRole('combobox', { name: 'Instance for code' });
    expect(code).toHaveValue('gone');
    expect(screen.getByRole('option', { name: 'gone (not configured on this server)' })).toBeInTheDocument();
  });

  it('shows a bound slot that has no adapter at all', async () => {
    renderPage();

    const chat = await screen.findByRole('combobox', { name: 'Instance for chat' });
    expect(chat).toHaveValue('slack-old');
    expect(screen.getByRole('option', { name: 'slack-old (not configured on this server)' })).toBeInTheDocument();
    expect(screen.queryByText(/No adapters are configured on this server/)).not.toBeInTheDocument();
  });

  it('sends the same bindings when saved without a change', async () => {
    renderPage();

    fireEvent.click(await screen.findByRole('button', { name: 'Save bindings' }));

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/twins/t1/bindings', { adapter_bindings: bindings }),
    );
  });
});
