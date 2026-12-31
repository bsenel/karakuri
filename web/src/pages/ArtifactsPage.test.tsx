import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { APIError } from '@/api/client';
import { ArtifactsPage } from './ArtifactsPage';

describe('ArtifactsPage', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup — it would call get().
  beforeEach(() => {
    get.mockReset();
  });

  it('says it is loading rather than that there are no artifacts', () => {
    // A request that never settles: the table must not claim to be empty.
    get.mockReturnValue(new Promise(() => {}));

    render(<ArtifactsPage />);
    expect(screen.getByRole('status')).toHaveTextContent('Loading…');
    expect(screen.queryByText(/No artifacts/)).not.toBeInTheDocument();
  });

  it('keeps the cell role around the loading line', () => {
    get.mockReturnValue(new Promise(() => {}));

    render(<ArtifactsPage />);
    const cell = screen.getByRole('status').closest('td');
    expect(cell).not.toBeNull();
    expect(cell).not.toHaveAttribute('role');
  });

  it('does not report a failed request as an empty list', async () => {
    get.mockRejectedValue(new Error('API 500: boom'));

    render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('API 500: boom'));
    expect(screen.getByRole('alert')).toHaveTextContent('Could not load artifacts: API 500: boom');
    // Said once, not again in the table.
    expect(screen.getAllByText(/Could not load artifacts/)).toHaveLength(1);
    expect(screen.queryByText(/No artifacts/)).not.toBeInTheDocument();
  });

  it("shows the server's message rather than the raw response", async () => {
    get.mockRejectedValue(new APIError(503, '{"error":"artifact store unavailable"}'));

    render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('artifact store unavailable'));
    expect(screen.getByRole('alert')).not.toHaveTextContent('API 503');
  });

  it('offers a retry when the list could not be read, and loads it again', async () => {
    get.mockRejectedValueOnce(new Error('API 503: store unavailable'));
    get.mockResolvedValueOnce([]);

    render(<ArtifactsPage />);
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('Could not load artifacts: API 503: store unavailable'),
    );

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(screen.getByText(/No artifacts yet/)).toBeInTheDocument());
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();
    expect(get).toHaveBeenCalledTimes(2);
    expect(get).toHaveBeenLastCalledWith('/artifacts');
  });

  it('says the list is empty once the server has answered with none', async () => {
    // The server answers a nil slice as null.
    get.mockResolvedValue(null);

    render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByText(/No artifacts yet/)).toBeInTheDocument());
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('labels the filter and diff fields and names the per-row diff buttons', async () => {
    const sha = 'abcdef0123456789abcdef0123456789';
    get.mockResolvedValue([
      { sha, objective_id: 'obj-1', agent_id: 'agent-1', created_at: '2026-03-04T12:00:00Z' },
    ]);

    render(<ArtifactsPage />);

    // The visible labels are tied to their fields, so each has a name.
    expect(screen.getByLabelText('Objective ID')).toBeInTheDocument();
    // A bare "A" says nothing in a list of buttons; the name carries the
    // artifact and the side of the diff it fills.
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Use abcdef0123456789 as SHA A' })).toBeInTheDocument(),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Use abcdef0123456789 as SHA A' }));
    fireEvent.click(screen.getByRole('button', { name: 'Use abcdef0123456789 as SHA B' }));

    expect(screen.getByLabelText('SHA A')).toHaveValue(sha);
    expect(screen.getByLabelText('SHA B')).toHaveValue(sha);
  });

  const fillShas = () => {
    fireEvent.change(screen.getByLabelText('SHA A'), { target: { value: 'aaa' } });
    fireEvent.change(screen.getByLabelText('SHA B'), { target: { value: 'bbb' } });
  };

  it('runs the diff when the diff form is submitted, as Enter in a field does', () => {
    get.mockReturnValue(new Promise(() => {}));

    render(<ArtifactsPage />);
    fillShas();
    const form = screen.getByLabelText('SHA B').closest('form') as HTMLFormElement;
    expect(form).toContainElement(screen.getByRole('button', { name: 'Diff' }));
    expect(screen.getByRole('button', { name: 'Diff' })).toHaveAttribute('type', 'submit');
    fireEvent.submit(form);

    expect(get).toHaveBeenLastCalledWith('/artifacts/aaa/diff/bbb');
  });

  it('says it is diffing while the diff request is pending', async () => {
    get.mockImplementation((path: string) =>
      path === '/artifacts' ? Promise.resolve([]) : new Promise(() => {}),
    );

    render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByText(/No artifacts yet/)).toBeInTheDocument());
    fillShas();
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));

    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Diffing…'));
    expect(get).toHaveBeenLastCalledWith('/artifacts/aaa/diff/bbb');
    expect(screen.getByRole('button', { name: 'Diff' })).toBeDisabled();
  });

  it('says the diff failed, beside the diff, and lets it be run again', async () => {
    get.mockImplementation((path: string) =>
      path === '/artifacts' ? Promise.resolve([]) : Promise.reject(new Error('API 404: artifact not found')),
    );

    render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByText(/No artifacts yet/)).toBeInTheDocument());
    fillShas();
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'Could not diff these artifacts: API 404: artifact not found',
      ),
    );
    // The list did load; its own failure line must not appear.
    expect(screen.queryByText(/Could not load artifacts/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Diff' })).not.toBeDisabled();
  });

  it('says two artifacts do not differ instead of showing nothing', async () => {
    get.mockImplementation((path: string) => Promise.resolve(path === '/artifacts' ? [] : { diff: '' }));

    render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByText(/No artifacts yet/)).toBeInTheDocument());
    fillShas();
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));

    await waitFor(() =>
      expect(screen.getByText('No differences between these two artifacts.')).toBeInTheDocument(),
    );
  });

  it('shows a diff of several lines as text, not as JSON', async () => {
    const text = '--- a\n+++ b\n-old line\n+new line\n';
    get.mockImplementation((path: string) => Promise.resolve(path === '/artifacts' ? [] : { diff: text }));

    const { container } = render(<ArtifactsPage />);
    await waitFor(() => expect(screen.getByText(/No artifacts yet/)).toBeInTheDocument());
    fillShas();
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));

    await waitFor(() => expect(container.querySelector('pre')).not.toBeNull());
    expect(container.querySelector('pre')?.textContent).toBe(text);
  });
});
