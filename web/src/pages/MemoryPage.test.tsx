import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { post } = vi.hoisted(() => ({ post: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get: vi.fn(), post, put: vi.fn(), del: vi.fn() } };
});

import { APIError } from '@/api/client';
import { MemoryPage } from './MemoryPage';

const recall = () => fireEvent.click(screen.getByRole('button', { name: 'Recall' }));

describe('MemoryPage', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup — it would call post().
  beforeEach(() => {
    post.mockReset();
  });

  it('asks for a query before one has been run', () => {
    render(<MemoryPage />);
    expect(screen.getByText('No results yet — run a recall query.')).toBeInTheDocument();
  });

  it('says nothing matched, rather than asking for a query that was just run', async () => {
    // The server answers a nil slice as null.
    post.mockResolvedValue(null);

    render(<MemoryPage />);
    recall();
    await waitFor(() => expect(screen.getByText(/No memories matched/)).toBeInTheDocument());
    expect(screen.queryByText(/run a recall query/)).not.toBeInTheDocument();
  });

  it('says that the query text does not filter, as krk memory recall --help does', async () => {
    post.mockResolvedValue([]);

    render(<MemoryPage />);
    expect(screen.getByLabelText('Query')).toHaveAccessibleDescription(
      'Text sent with the request; the server does not filter by it yet, so leaving it out returns the same entries.',
    );
    recall();
    await waitFor(() => expect(screen.getByText(/No memories matched/)).toBeInTheDocument());
    expect(screen.queryByText(/broader query/)).not.toBeInTheDocument();
  });

  it('tells a screen reader that nothing matched', async () => {
    post.mockResolvedValue([]);

    render(<MemoryPage />);
    recall();
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent(/No memories matched/));
  });

  it('does not report a failed recall as no results yet', async () => {
    post.mockRejectedValue(new Error('API 500: boom'));

    render(<MemoryPage />);
    recall();
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Could not recall memories: API 500: boom'));
    expect(screen.getByText(/The recall failed/)).toBeInTheDocument();
    expect(screen.queryByText(/run a recall query/)).not.toBeInTheDocument();
  });

  it("shows the server's message rather than the raw response", async () => {
    post.mockRejectedValue(new APIError(400, '{"error":"top_k must be positive"}'));

    render(<MemoryPage />);
    recall();
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('top_k must be positive'));
    expect(screen.getByRole('alert')).not.toHaveTextContent('API 400');
  });

  it('names each filter by its label and sends what was typed there', async () => {
    post.mockResolvedValue([]);

    render(<MemoryPage />);
    fireEvent.change(screen.getByLabelText('Agent ID'), { target: { value: 'a_1' } });
    fireEvent.change(screen.getByLabelText('Twin ID'), { target: { value: 't_7f2a' } });
    fireEvent.change(screen.getByLabelText('Top K'), { target: { value: '3' } });
    fireEvent.change(screen.getByLabelText('Query'), { target: { value: 'deploy' } });
    expect(screen.getByRole('group', { name: 'Tiers' })).toBeInTheDocument();
    recall();
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith('/memory/recall', expect.objectContaining({
        agent_id: 'a_1', twin_id: 't_7f2a', top_k: 3, query: 'deploy',
      })),
    );
  });

  it('names the results table', () => {
    render(<MemoryPage />);

    expect(screen.getByRole('table', { name: 'Memory results' })).toBeInTheDocument();
  });

  it('says it is recalling while the request is pending', async () => {
    post.mockReturnValue(new Promise(() => {}));

    render(<MemoryPage />);
    recall();
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Recalling…'));
  });

  it('keeps the cell role around the status lines', async () => {
    post.mockReturnValue(new Promise(() => {}));

    render(<MemoryPage />);
    expect(screen.getByRole('status').closest('td')).not.toHaveAttribute('role');
    recall();
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Recalling…'));
    expect(screen.getByRole('status').closest('td')).not.toHaveAttribute('role');
  });

  it('drops the previous rows and count while a new recall runs', async () => {
    post.mockResolvedValueOnce([
      { id: 'm-1', tier: 'episodic', agent_id: 'a_1', content: 'first memory', created_at: '2026-10-01T10:00:00Z' },
    ]);
    post.mockReturnValueOnce(new Promise(() => {}));

    render(<MemoryPage />);
    recall();
    expect(await screen.findByText('first memory')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Results (1)' })).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole('button', { name: 'Recall' })).toBeEnabled());

    recall();
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('Recalling…'));
    expect(screen.queryByText('first memory')).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Results' })).toBeInTheDocument();
  });

  it('ties each form error to its control', () => {
    render(<MemoryPage />);
    const topK = screen.getByLabelText('Top K');
    const tiers = screen.getByRole('group', { name: 'Tiers' });
    expect(topK).toHaveAttribute('aria-invalid', 'false');
    expect(topK).not.toHaveAttribute('aria-describedby');
    expect(tiers).not.toHaveAttribute('aria-describedby');

    fireEvent.change(topK, { target: { value: '0' } });
    fireEvent.click(screen.getByRole('checkbox', { name: 'episodic' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'semantic' }));

    expect(topK).toHaveAttribute('aria-invalid', 'true');
    expect(topK).toHaveAttribute('aria-describedby', 'memory-top-k-error');
    expect(document.getElementById('memory-top-k-error')).toHaveTextContent('Enter a whole number of 1 or more for Top K.');
    expect(tiers).toHaveAttribute('aria-describedby', 'memory-tiers-error');
    expect(document.getElementById('memory-tiers-error')).toHaveTextContent('Tick at least one tier.');
  });

  it('asks for a Top K rather than sending a cleared one', () => {
    render(<MemoryPage />);
    fireEvent.change(screen.getByLabelText('Top K'), { target: { value: '' } });
    recall();

    expect(screen.getByRole('alert')).toHaveTextContent('Enter a whole number of 1 or more for Top K.');
    expect(post).not.toHaveBeenCalled();
  });

  it('asks for a tier rather than sending a recall with none', () => {
    render(<MemoryPage />);
    fireEvent.click(screen.getByRole('checkbox', { name: 'episodic' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'semantic' }));
    recall();

    expect(screen.getByRole('alert')).toHaveTextContent('Tick at least one tier.');
    expect(post).not.toHaveBeenCalled();
  });
});
