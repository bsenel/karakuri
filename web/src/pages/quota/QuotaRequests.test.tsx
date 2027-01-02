import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { get, post, del } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), del: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post, put: vi.fn(), del } };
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
    del.mockReset();
  });

  it.each([
    ['Approve llm-tokens for twin-1', 'approve llm-tokens for twin-1', 'Approved llm-tokens for twin-1.'],
    ['Reject llm-tokens for twin-1', 'reject llm-tokens for twin-1', 'Rejected llm-tokens for twin-1.'],
    ['Revoke capability for twin-3', 'revoke capability for twin-3', 'Revoked capability for twin-3.'],
  ])('says what happened after "%s"', async (button, failed, succeeded) => {
    const override = { subject: 'twin-3', name: 'capability', cap: 2000 };
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/quota/requests' ? [pending] : [override]),
    );
    const refusal = new APIError(500, '{"message":"store unavailable"}');
    post.mockRejectedValueOnce(refusal).mockResolvedValue({});
    del.mockRejectedValueOnce(refusal).mockResolvedValue({});

    render(<QuotaRequests />);
    fireEvent.click(await screen.findByRole('button', { name: button }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      `Could not ${failed}: store unavailable`,
    );

    await waitFor(() => expect(screen.getByRole('button', { name: button })).toBeEnabled());
    fireEvent.click(screen.getByRole('button', { name: button }));
    expect(await screen.findByText(succeeded)).toHaveAttribute('role', 'status');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('does not send a cap or a reason the server would refuse', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/twins' ? [{ id: 'twin-1', name: 'Ann' }] : []),
    );
    post.mockResolvedValue({});

    render(<QuotaRequests />);
    fireEvent.click(await screen.findByRole('button', { name: 'Ask for more' }));
    await screen.findByRole('option', { name: 'Ann' });
    fireEvent.change(screen.getByLabelText('Twin'), { target: { value: 'twin-1' } });
    const cap = screen.getByLabelText('Cap');
    const reason = screen.getByLabelText('Reason');
    fireEvent.change(cap, { target: { value: '0' } });
    fireEvent.change(reason, { target: { value: '   ' } });
    fireEvent.click(screen.getByRole('button', { name: 'Submit' }));

    expect(cap).toHaveAccessibleDescription('Cap must be a whole number above 0.');
    expect(reason).toHaveAccessibleDescription('Give a reason; spaces alone do not count.');
    expect(post).not.toHaveBeenCalled();

    fireEvent.change(cap, { target: { value: '10' } });
    fireEvent.change(reason, { target: { value: 'migration' } });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Submit' }));
    await waitFor(() => expect(post).toHaveBeenCalledTimes(1));
  });

  it('says whether asking for more worked', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/twins' ? [{ id: 'twin-1', name: 'Ann' }] : []),
    );
    post
      .mockRejectedValueOnce(new APIError(400, '{"message":"store unavailable"}'))
      .mockResolvedValue({});

    render(<QuotaRequests />);
    fireEvent.click(await screen.findByRole('button', { name: 'Ask for more' }));
    await screen.findByRole('option', { name: 'Ann' });
    fireEvent.change(screen.getByLabelText('Twin'), { target: { value: 'twin-1' } });
    fireEvent.change(screen.getByLabelText('Cap'), { target: { value: '10' } });
    fireEvent.change(screen.getByLabelText('Reason'), { target: { value: 'migration' } });
    fireEvent.click(screen.getByRole('button', { name: 'Submit' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not ask for more llm-tokens for Ann: store unavailable',
    );

    await waitFor(() => expect(screen.getByRole('button', { name: 'Submit' })).toBeEnabled());
    fireEvent.click(screen.getByRole('button', { name: 'Submit' }));
    expect(
      await screen.findByText(
        'Asked for more llm-tokens for Ann. Nothing changes until somebody approves it.',
      ),
    ).toHaveAttribute('role', 'status');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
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
      'Reject llm-tokens for twin-1',
      'Approve adapter for twin-2',
      'Reject adapter for twin-2',
      'Revoke capability for twin-3',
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

  it('says why the twin picker is empty when there are no twins', async () => {
    get.mockResolvedValue([]);

    render(<QuotaRequests />);
    fireEvent.click(await screen.findByRole('button', { name: 'Ask for more' }));

    expect(await screen.findByText(/No twins yet/)).toHaveTextContent(
      'No twins yet. Create one on the Twins page, or run krk twin create --name "Platform team".',
    );

    fireEvent.change(screen.getByLabelText('Tier'), { target: { value: 'request' } });
    expect(screen.queryByText(/No twins yet/)).not.toBeInTheDocument();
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
