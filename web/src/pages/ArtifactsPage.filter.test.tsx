import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { ArtifactsPage } from './ArtifactsPage';

const artifact = {
  sha: 'abcdef0123456789abcdef',
  objective_id: 'obj-1',
  agent_id: 'agent-1',
  kind: 'plan',
  size: 12,
  created_at: '2026-11-27T10:00:00Z',
};

describe('ArtifactsPage filter', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
  });

  it('clears the old rows and says it is loading while a filter is applied', async () => {
    get.mockResolvedValueOnce([artifact]);

    render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByText('obj-1')).toBeInTheDocument());

    // The filtered request is still in flight: it never resolves.
    get.mockReturnValue(new Promise(() => {}));
    fireEvent.change(screen.getByLabelText('Objective ID'), { target: { value: 'obj-2' } });
    fireEvent.click(screen.getByText('Apply'));

    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(screen.queryByText('obj-1')).not.toBeInTheDocument();
    expect(get).toHaveBeenLastCalledWith('/artifacts?objective_id=obj-2');
  });

  it('ignores a slower answer for an older filter', async () => {
    let answerOld: (list: unknown) => void = () => {};
    get.mockImplementationOnce(() => new Promise((resolve) => { answerOld = resolve; }));
    get.mockResolvedValue([{ ...artifact, objective_id: 'obj-2' }]);

    render(<ArtifactsPage />);
    fireEvent.change(screen.getByLabelText('Objective ID'), { target: { value: 'obj-2' } });
    fireEvent.click(screen.getByText('Apply'));
    await waitFor(() => expect(screen.getByText('obj-2')).toBeInTheDocument());

    await act(async () => answerOld([artifact]));

    expect(screen.getByText('obj-2')).toBeInTheDocument();
    expect(screen.queryByText('obj-1')).not.toBeInTheDocument();
  });

  it('sends a pasted objective ID without the spaces around it', async () => {
    get.mockResolvedValue([]);

    render(<ArtifactsPage />);
    fireEvent.change(screen.getByLabelText('Objective ID'), { target: { value: '  obj-2 ' } });
    fireEvent.click(screen.getByText('Apply'));

    expect(get).toHaveBeenLastCalledWith('/artifacts?objective_id=obj-2');
    await waitFor(() => expect(screen.getByText(/No artifacts for objective obj-2\./)).toBeInTheDocument());
  });

  it('offers Clear only while a filter is applied, and lists everything again', async () => {
    get.mockResolvedValue([]);

    render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByText(/No artifacts yet/)).toBeInTheDocument());
    expect(screen.queryByRole('button', { name: 'Clear' })).not.toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('Objective ID'), { target: { value: 'obj-2' } });
    fireEvent.click(screen.getByText('Apply'));
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));

    expect(get).toHaveBeenLastCalledWith('/artifacts');
    expect(screen.getByLabelText('Objective ID')).toHaveValue('');
    expect(screen.queryByRole('button', { name: 'Clear' })).not.toBeInTheDocument();
    await waitFor(() => expect(screen.getByText(/No artifacts yet/)).toBeInTheDocument());
  });

  it('names the objective when a filtered list is empty, rather than saying none exist', async () => {
    get.mockResolvedValueOnce([artifact]);

    render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByText('obj-1')).toBeInTheDocument());

    get.mockResolvedValue([]);
    fireEvent.change(screen.getByLabelText('Objective ID'), { target: { value: 'obj-2' } });
    fireEvent.click(screen.getByText('Apply'));

    await waitFor(() => expect(screen.getByText(/No artifacts for objective obj-2/)).toBeInTheDocument());
    expect(screen.queryByText(/No artifacts yet/)).not.toBeInTheDocument();
  });
});
