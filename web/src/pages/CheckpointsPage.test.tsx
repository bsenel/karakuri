import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post, put: vi.fn(), del: vi.fn() } };
});

import { APIError } from '@/api/client';
import { CheckpointsPage } from './CheckpointsPage';

describe('CheckpointsPage', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup — it would call get().
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  it('says it is loading rather than that nothing is pending', () => {
    // Never resolves: the page is still waiting on its first answer.
    get.mockReturnValue(new Promise(() => {}));

    render(<CheckpointsPage />);
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(screen.queryByText(/No pending checkpoints/)).not.toBeInTheDocument();
  });

  it('says what the queue is once it is known to be empty', async () => {
    get.mockResolvedValue([]);

    render(<CheckpointsPage />);
    await waitFor(() => expect(screen.getByText(/No pending checkpoints/)).toBeInTheDocument());
    expect(screen.getByText(/escalates for approval/)).toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('says what each decision does in the words krk uses, quota checkpoints included', () => {
    get.mockReturnValue(new Promise(() => {}));

    render(<CheckpointsPage />);
    expect(screen.getByText(/the loop ends without running the\s+plan/)).toBeInTheDocument();
    expect(screen.getByText(/the loop goes on\s+and runs the drafted plan/)).toBeInTheDocument();
    expect(screen.getByText(/quota_tradeoff checkpoint has no loop waiting/)).toHaveTextContent(
      'approve keeps the hold and reject releases the held streams',
    );
    expect(screen.queryByText(/terminate the loop/)).not.toBeInTheDocument();
  });

  it('shows the message of a failed request, and does not claim the queue is empty', async () => {
    get.mockRejectedValue(new APIError(403, '{"message":"checkpoint:read is not granted"}'));

    render(<CheckpointsPage />);
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'Could not load checkpoints: checkpoint:read is not granted',
      ),
    );
    expect(screen.queryByText(/No pending checkpoints/)).not.toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('tells a screen reader that it is loading, and then what went wrong', async () => {
    // Text that appears on its own is silent unless it sits in a live region.
    let fail: (e: unknown) => void = () => {};
    get.mockReturnValue(new Promise((_, reject) => { fail = reject; }));

    render(<CheckpointsPage />);
    expect(screen.getByRole('status')).toHaveTextContent('Loading…');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    fail(new APIError(403, '{"message":"checkpoint:read is not granted"}'));
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('checkpoint:read is not granted'),
    );
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('offers a retry when the queue could not be read, and loads it again', async () => {
    get.mockRejectedValueOnce(new APIError(503, '{"message":"store unavailable"}'));
    get.mockResolvedValueOnce([]);

    render(<CheckpointsPage />);
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('store unavailable'));

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(screen.getByText(/No pending checkpoints/)).toBeInTheDocument());
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();
    expect(get).toHaveBeenCalledTimes(2);
  });

  it('does not offer a retry once the queue has loaded', async () => {
    get.mockResolvedValue([]);

    render(<CheckpointsPage />);
    await waitFor(() => expect(screen.getByText(/No pending checkpoints/)).toBeInTheDocument());
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();
  });

  it('names each checkpoint card by its reason, so its buttons say what they decide', async () => {
    get.mockResolvedValue([
      {
        id: 'cp-1',
        objective_id: 'obj-1',
        reason: 'Deploy to production',
        status: 'pending',
        created_at: '2026-11-01T10:00:00Z',
      },
    ]);

    // The card links to its objective, and a Link needs a router.
    render(
      <MemoryRouter>
        <CheckpointsPage />
      </MemoryRouter>,
    );
    await waitFor(() =>
      expect(screen.getByRole('group', { name: 'Checkpoint: Deploy to production' })).toBeInTheDocument(),
    );
    expect(screen.getByRole('button', { name: 'Approve' })).toBeInTheDocument();
  });

  it('says which decision failed, rather than only the server message', async () => {
    get.mockResolvedValue([
      {
        id: 'cp-1',
        objective_id: 'obj-1',
        reason: 'Deploy to production',
        status: 'pending',
        created_at: '2026-11-01T10:00:00Z',
      },
    ]);
    post.mockRejectedValue(new APIError(409, '{"message":"checkpoint already resolved"}'));

    render(
      <MemoryRouter>
        <CheckpointsPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Reject' }));
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'Could not reject checkpoint cp-1: checkpoint already resolved',
      ),
    );
    // The queue was read, so a failed decision does not offer to reload it.
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();
  });

  it('tells a screen reader that a decision went through, as its card leaves the queue', async () => {
    get.mockResolvedValueOnce([
      {
        id: 'cp-1',
        objective_id: 'obj-1',
        reason: 'Deploy to production',
        status: 'pending',
        created_at: '2026-11-01T10:00:00Z',
      },
    ]);
    get.mockResolvedValueOnce([]);
    post.mockResolvedValue({});

    render(
      <MemoryRouter>
        <CheckpointsPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Approve' }));
    await waitFor(() =>
      expect(screen.getByRole('status')).toHaveTextContent('Approved checkpoint cp-1.'),
    );
    expect(post).toHaveBeenCalledWith('/checkpoints/cp-1/resolve', { decision: 'approve' });
    expect(
      screen.queryByRole('group', { name: 'Checkpoint: Deploy to production' }),
    ).not.toBeInTheDocument();
  });

  const pending = {
    id: 'cp-1',
    objective_id: 'obj-1',
    audit_event_id: 'ev-1',
    reason: 'Deploy to production',
    status: 'pending',
    created_at: '2026-11-01T10:00:00Z',
  };

  it('removes a decided card when the list cannot be refreshed, and offers a retry', async () => {
    get.mockResolvedValueOnce([pending]);
    get.mockRejectedValueOnce(new APIError(503, '{"message":"store unavailable"}'));
    get.mockResolvedValueOnce([]);
    post.mockResolvedValue({});

    render(
      <MemoryRouter>
        <CheckpointsPage />
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Approve' }));

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'The decision on checkpoint cp-1 was recorded, but the list could not be refreshed: store unavailable',
      ),
    );
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument();
    expect(screen.queryByText(/No pending checkpoints/)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(screen.getByText(/No pending checkpoints/)).toBeInTheDocument());
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(post).toHaveBeenCalledTimes(1);
  });

  it('names the recorded decision after a later one fails', async () => {
    const second = { ...pending, id: 'cp-2', audit_event_id: 'ev-2', reason: 'Rotate the signing key' };
    const unavailable = () => new APIError(503, '{"message":"store unavailable"}');
    const recorded =
      'The decision on checkpoint cp-1 was recorded, but the list could not be refreshed: store unavailable';
    get.mockResolvedValueOnce([pending, second]);
    get.mockRejectedValueOnce(unavailable());
    post.mockResolvedValueOnce({});
    post.mockRejectedValueOnce(new APIError(409, '{"message":"checkpoint already resolved"}'));

    render(
      <MemoryRouter>
        <CheckpointsPage />
      </MemoryRouter>,
    );
    const first = await screen.findByRole('group', { name: 'Checkpoint: Deploy to production' });
    fireEvent.click(within(first).getByRole('button', { name: 'Approve' }));
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent(recorded));

    fireEvent.click(screen.getByRole('button', { name: 'Approve' }));
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('Could not approve checkpoint cp-2'),
    );

    get.mockRejectedValueOnce(unavailable());
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent(recorded));
    const left = screen.getByRole('group', { name: 'Checkpoint: Rotate the signing key' });
    expect(within(left).getByRole('button', { name: 'Approve' })).toBeInTheDocument();
  });

  const card = async (over: Record<string, unknown>) => {
    get.mockResolvedValue([{ ...pending, ...over }]);
    render(
      <MemoryRouter>
        <CheckpointsPage />
      </MemoryRouter>,
    );
    return within(await screen.findByRole('group', { name: /^Checkpoint: / }));
  };

  it('offers no Modify where the checkpoint does not offer modify', async () => {
    const group = await card({ options: ['approve', 'reject'] });
    expect(group.queryByRole('button', { name: 'Modify…' })).not.toBeInTheDocument();
    expect(group.getByRole('button', { name: 'Approve' })).toBeInTheDocument();
    expect(group.getByRole('button', { name: 'Reject' })).toBeInTheDocument();
  });

  it('sends a quota_tradeoff modify to krk, which has the quota fields', async () => {
    const group = await card({ reason: 'quota_tradeoff', options: ['approve', 'modify', 'reject'] });
    expect(group.queryByRole('button', { name: 'Modify…' })).not.toBeInTheDocument();
    expect(
      group.getByText('krk checkpoint resolve cp-1 --decision modify --quota-priority <n>'),
    ).toBeInTheDocument();
    expect(group.getByRole('button', { name: 'Approve' })).toBeInTheDocument();
    expect(group.getByRole('button', { name: 'Reject' })).toBeInTheDocument();
  });

  it('offers Modify where the checkpoint lists it', async () => {
    const group = await card({ options: ['approve', 'reject', 'modify'] });
    expect(group.getByRole('button', { name: 'Modify…' })).toBeInTheDocument();
  });

  it.each([[undefined], [[]]])('keeps Modify when the options are %j', async (options) => {
    const group = await card({ options });
    expect(group.getByRole('button', { name: 'Modify…' })).toBeInTheDocument();
  });

  it('names the checkpoint in each card link', async () => {
    get.mockResolvedValue([pending]);

    render(
      <MemoryRouter>
        <CheckpointsPage />
      </MemoryRouter>,
    );
    expect(await screen.findByRole('link', { name: 'objective of checkpoint cp-1' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'audit of checkpoint cp-1' })).toBeInTheDocument();
  });
});
