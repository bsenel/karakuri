import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { get, put, del } = vi.hoisted(() => ({ get: vi.fn(), put: vi.fn(), del: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put, del } };
});
vi.mock('@/auth/AuthProvider', () => ({ useAuth: () => ({ can: () => true }) }));

import { APIError } from '@/api/client';
import { QuotaSettings } from './QuotaSettings';

const config = (overrides: Record<string, unknown> = {}) => ({
  request: { algorithm: 'token_bucket', limit: 20, window: '1m0s', per_second: 1 },
  capability: { cap: 1000, period: 'daily' },
  llm_tokens: { cap: 5_000_000, period: 'daily' },
  adapter: { cap: 5000, period: 'daily' },
  pressure_threshold: 0.8,
  editable: true,
  configured: {
    request: { algorithm: 'token_bucket', limit: 20, window: '1m0s', per_second: 1 },
    capability: { cap: 1000, period: 'daily' },
    llm_tokens: { cap: 1_000_000, period: 'daily' },
    adapter: { cap: 5000, period: 'daily' },
  },
  ...overrides,
});

describe('QuotaSettings', () => {
  // A block body, not an expression: mockReset returns the mock itself, and a
  // function returned from beforeEach is run and awaited as a teardown, which
  // never settles when a test made get return a pending promise.
  beforeEach(() => {
    get.mockReset();
    put.mockReset();
    del.mockReset();
  });

  it.each(['LLM tokens', 'Request rate'])('says whether saving %s worked', async (limit) => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota' ? config() : { stored: [], editable: true }),
    );
    put
      .mockRejectedValueOnce(new APIError(400, '{"message":"store unavailable"}'))
      .mockResolvedValue({});

    render(<QuotaSettings />);
    fireEvent.click(await screen.findByRole('button', { name: `change ${limit} limit` }));
    fireEvent.change(screen.getByLabelText('Reason'), { target: { value: 'the team grew' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      `Could not save the ${limit} limit: store unavailable`,
    );

    await waitFor(() => expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled());
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByText(`Saved the ${limit} limit.`)).toHaveAttribute('role', 'status');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('does not send a cap or a reason the server would refuse', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota' ? config() : { stored: [], editable: true }),
    );

    render(<QuotaSettings />);
    fireEvent.click(await screen.findByRole('button', { name: 'change Adapter limit' }));
    const cap = screen.getByLabelText('New cap');
    const reason = screen.getByLabelText('Reason');
    fireEvent.change(cap, { target: { value: '-1' } });
    fireEvent.change(reason, { target: { value: '  ' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));

    expect(cap).toHaveAccessibleDescription('Cap must be a whole number above 0.');
    expect(reason).toHaveAccessibleDescription('Give a reason; spaces alone do not count.');
    expect(put).not.toHaveBeenCalled();
  });

  it('stops an empty rate or burst, and still sends a typed rate of 0', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota' ? config() : { stored: [], editable: true }),
    );
    put.mockResolvedValue({});

    render(<QuotaSettings />);
    fireEvent.click(await screen.findByRole('button', { name: 'change Request rate limit' }));
    const rate = screen.getByLabelText('Requests per minute');
    const burst = screen.getByLabelText('Burst');
    fireEvent.change(rate, { target: { value: '' } });
    fireEvent.change(burst, { target: { value: '' } });
    fireEvent.change(screen.getByLabelText('Reason'), { target: { value: 'quieter' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));

    expect(rate).toHaveAccessibleDescription(/Requests per minute must be 0 or more/);
    expect(burst).toHaveAccessibleDescription('Burst must be a whole number above 0.');
    expect(put).not.toHaveBeenCalled();

    fireEvent.change(rate, { target: { value: '0' } });
    fireEvent.change(burst, { target: { value: '5' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/quota/tiers/request', {
        cap: 5,
        window: '1m0s',
        rate: 0,
        reason: 'quieter',
      }),
    );
  });

  it('says whether resetting a limit worked', async () => {
    const row = { name: 'adapter', cap: 10, reason: 'grew', updated_by: 'ann', updated_at: '' };
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota' ? config() : { stored: [row], editable: true }),
    );
    del
      .mockRejectedValueOnce(new APIError(500, '{"message":"store unavailable"}'))
      .mockResolvedValue(undefined);
    const name = 'reset to configured: Adapter limit';

    render(<QuotaSettings />);
    fireEvent.click(await screen.findByRole('button', { name }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not reset the Adapter limit: store unavailable',
    );

    fireEvent.click(screen.getByRole('button', { name }));
    expect(await screen.findByText('Reset the Adapter limit to configured.')).toHaveAttribute(
      'role',
      'status',
    );
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  // The pairing is the whole reason the database-backed tiers needed care: an
  // operator reading the YAML file is reading the seed, not the limit.
  it('shows what is in force beside what was configured, when they differ', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/quota'
          ? config()
          : {
              stored: [
                {
                  name: 'llm-tokens',
                  cap: 5_000_000,
                  reason: 'the team grew',
                  updated_by: 'ann',
                  updated_at: '2026-08-13T09:00:00Z',
                },
              ],
              editable: true,
            },
      ),
    );

    render(<QuotaSettings />);
    await waitFor(() => expect(screen.getByText('5,000,000')).toBeInTheDocument());

    // Both numbers, and who moved it and why — the audit trail is the point of
    // requiring a reason at write time.
    expect(screen.getByText('1,000,000')).toBeInTheDocument();
    expect(screen.getByText(/Set by ann — the team grew/)).toBeInTheDocument();
  });

  it('shows one number when nothing has been changed', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/quota'
          ? config({ llm_tokens: { cap: 1_000_000, period: 'daily' } })
          : { stored: [], editable: true },
      ),
    );

    render(<QuotaSettings />);
    await waitFor(() => expect(screen.getAllByText('1,000,000')).toHaveLength(1));
    expect(screen.queryByText(/Set by/)).not.toBeInTheDocument();
  });

  // The same visible words repeat on every limit, so the name is what says which
  // one a button changes.
  it('names the limit on each change and reset button', async () => {
    const stored = ['llm-tokens', 'capability', 'adapter', 'request'].map((name) => ({
      name,
      cap: 10,
      reason: 'the team grew',
      updated_by: 'ann',
      updated_at: '2026-08-13T09:00:00Z',
    }));
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota' ? config() : { stored, editable: true }),
    );

    render(<QuotaSettings />);
    for (const limit of ['LLM tokens', 'Capability', 'Adapter', 'Request rate']) {
      expect(
        await screen.findByRole('button', { name: `change ${limit} limit` }),
      ).toBeInTheDocument();
      expect(
        await screen.findByRole('button', { name: `reset to configured: ${limit} limit` }),
      ).toBeInTheDocument();
    }
  });

  it('names the open edit form after the limit being edited', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota' ? config() : { stored: [], editable: true }),
    );

    render(<QuotaSettings />);
    for (const limit of ['LLM tokens', 'Request rate']) {
      fireEvent.click(await screen.findByRole('button', { name: `change ${limit} limit` }));
      expect(screen.getByRole('group', { name: `Edit ${limit} limit` })).toBeInTheDocument();
    }
  });

  it('says it is loading, and announces it', () => {
    get.mockReturnValue(new Promise(() => {}));

    render(<QuotaSettings />);
    expect(screen.getByRole('status')).toHaveTextContent('Loading…');
  });

  it('shows the server message when the limits cannot be read, and retries', async () => {
    get.mockImplementation((path: string) =>
      path === '/quota'
        ? Promise.reject(new APIError(403, '{"message":"quota:read is not granted"}'))
        : Promise.resolve({ stored: [], editable: true }),
    );

    render(<QuotaSettings />);
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'Could not load the quota limits: quota:read is not granted',
      ),
    );
    expect(screen.queryByText(/API 403/)).not.toBeInTheDocument();

    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota' ? config() : { stored: [], editable: true }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(screen.getByText('5,000,000')).toBeInTheDocument());
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  // A deployment with no database is told why rather than offered a form whose
  // result would vanish on the next restart.
  it('explains itself when limits cannot be edited', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/quota' ? config({ editable: false }) : { stored: [], editable: false },
      ),
    );

    render(<QuotaSettings />);
    await waitFor(() =>
      expect(screen.getByText(/keeps no database/)).toBeInTheDocument(),
    );
    expect(screen.queryByText('change')).not.toBeInTheDocument();
  });

  // The limits still render without the stored tiers, so the page looked
  // complete while the reset buttons and "Set by" lines were missing.
  it('says when the changed limits cannot be read, and retries them', async () => {
    get.mockImplementation((path: string) =>
      path === '/quota'
        ? Promise.resolve(config())
        : Promise.reject(new APIError(500, '{"message":"database unavailable"}')),
    );

    render(<QuotaSettings />);
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not load the limits changed here: database unavailable.',
    );
    expect(screen.getByText('5,000,000')).toBeInTheDocument();

    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/quota'
          ? config()
          : {
              stored: [
                {
                  name: 'llm-tokens',
                  cap: 5_000_000,
                  reason: 'the team grew',
                  updated_by: 'ann',
                  updated_at: '2026-08-13T09:00:00Z',
                },
              ],
              editable: true,
            },
      ),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByText(/Set by ann — the team grew/)).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });
});
