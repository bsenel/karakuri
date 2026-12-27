import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post, put: vi.fn(), del: vi.fn() } };
});
vi.mock('@/auth/AuthProvider', () => ({ useAuth: () => ({ can: () => true }) }));

import { APIError } from '@/api/client';
import { StandingPanel } from './StandingPanel';

const view = {
  state: {
    objective_id: 'obj-1', phase: 'idle', paused: false,
    criteria_met: 1, score_streak: 0, consecutive_failures: 0, clean_runs: 0,
  },
  history: [],
};

describe('StandingPanel feedback', () => {
  // Braces matter: vitest runs a function returned from beforeEach as cleanup.
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  it('keeps the panel when a refresh fails, and does not blame the action', async () => {
    get.mockResolvedValueOnce(view);
    get.mockRejectedValueOnce(new APIError(500, 'database is down'));
    get.mockResolvedValue(view);
    post.mockResolvedValue({});

    render(<StandingPanel objectiveID="obj-1" />);
    fireEvent.click(await screen.findByRole('button', { name: 'Reconcile now' }));

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Could not refresh the control loop: database is down');
    expect(alert).toHaveTextContent('may be out of date');
    expect(screen.queryByText(/Could not reconcile/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Pause' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
  });

  it('says what was accepted, and clears it when the next action starts', async () => {
    get.mockResolvedValue(view);
    post.mockResolvedValueOnce({});
    post.mockReturnValue(new Promise(() => {}));

    render(<StandingPanel objectiveID="obj-1" />);
    const button = await screen.findByRole('button', { name: 'Reconcile now' });
    fireEvent.click(button);
    expect(await screen.findByRole('status')).toHaveTextContent('Reconcile requested.');

    await waitFor(() => expect(button).toBeEnabled());
    fireEvent.click(button);
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('shows what the autonomy level means without a hover', async () => {
    get.mockResolvedValue({ ...view, state: { ...view.state, autonomy: 'propose' } });

    render(<StandingPanel objectiveID="obj-1" />);
    expect(await screen.findByText('proposes, never acts')).toBeVisible();
    expect(screen.getByText('propose')).toBeInTheDocument();
  });

  it('draws no empty table when there are no passes', async () => {
    get.mockResolvedValue({ ...view, history: null });

    render(<StandingPanel objectiveID="obj-1" />);
    expect(await screen.findByText(/No passes yet/)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });
});
