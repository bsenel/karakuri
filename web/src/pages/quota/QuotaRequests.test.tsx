import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post, put: vi.fn(), del: vi.fn() } };
});
vi.mock('@/auth/AuthProvider', () => ({ useAuth: () => ({ can: () => true }) }));

import { APIError } from '@/api/client';
import { QuotaRequests } from './QuotaRequests';

const pending = {
  id: 'r1',
  subject: 'twin-1',
  name: 'llm-tokens',
  cap: 2_000_000,
  reason: 'a long migration',
  status: 'pending',
  requested_by: 'ann',
  created_at: '2026-11-08T09:00:00Z',
};

describe('QuotaRequests', () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  // The refusal is the tenancy rule explaining itself, so it is announced
  // rather than left for somebody to notice above the table.
  it('announces a refused decision', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota/requests' ? [pending] : []),
    );
    post.mockRejectedValue(
      new APIError(403, '{"message":"you can only approve a raise for a subject you already hold"}'),
    );

    render(<QuotaRequests />);
    await waitFor(() => expect(screen.getByText('a long migration')).toBeInTheDocument());

    fireEvent.click(screen.getByRole('button', { name: 'Approve llm-tokens for twin-1' }));
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'you can only approve a raise for a subject you already hold',
      ),
    );
  });

  // Every row has the same visible buttons, so the name is what says which one
  // a button decides.
  it('names the tier and the subject on each row button', async () => {
    const second = { ...pending, id: 'r2', subject: 'twin-2', name: 'adapter' };
    const override = { subject: 'twin-3', name: 'capability', cap: 2000 };
    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/quota/requests'
          ? [pending, second]
          : path === '/quota/overrides'
            ? [override]
            : [],
      ),
    );

    render(<QuotaRequests />);
    for (const name of [
      'Approve llm-tokens for twin-1',
      'reject llm-tokens for twin-1',
      'Approve adapter for twin-2',
      'reject adapter for twin-2',
      'revoke capability for twin-3',
    ]) {
      expect(await screen.findByRole('button', { name })).toBeInTheDocument();
    }
  });

  it('labels the requests table', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota/requests' ? [pending] : []),
    );

    render(<QuotaRequests />);
    await waitFor(() =>
      expect(screen.getByRole('table', { name: 'Requests' })).toBeInTheDocument(),
    );
    expect(
      screen.getByText('No raises in force — every subject is on the configured tier.'),
    ).toBeInTheDocument();
  });

  it('says why the twin picker is empty when twins cannot be loaded', async () => {
    get.mockImplementation((path: string) =>
      path === '/twins' ? Promise.reject(new Error('twins unavailable')) : Promise.resolve([]),
    );

    render(<QuotaRequests />);
    fireEvent.click(await screen.findByRole('button', { name: 'Ask for more' }));

    expect(await screen.findByText('Could not load twins: twins unavailable')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument();
  });

  it('offers a retry when the requests cannot be loaded', async () => {
    get.mockImplementation((path: string) =>
      path === '/quota/requests'
        ? Promise.reject(new Error('requests unavailable'))
        : Promise.resolve([]),
    );

    render(<QuotaRequests />);
    expect(await screen.findByText('requests unavailable')).toBeInTheDocument();

    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota/requests' ? [pending] : []),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));

    expect(await screen.findByText('a long migration')).toBeInTheDocument();
  });

  it('says how to make the first request when there are none', async () => {
    get.mockResolvedValue([]);

    render(<QuotaRequests />);
    await waitFor(() =>
      expect(screen.getByText(/No requests you can see/)).toHaveTextContent(
        'No requests you can see. You see your own, and any you could approve. Ask with Ask for more above, or run krk quota request.',
      ),
    );
  });
});
