import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { ArtifactsPage } from './ArtifactsPage';

const fill = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

describe('ArtifactsPage diff', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
  });

  it('trims and encodes the SHAs, and treats a blank one as missing', async () => {
    get.mockImplementation((path: string) => Promise.resolve(path === '/artifacts' ? [] : { diff: '' }));

    render(<ArtifactsPage />);
    await screen.findByText(/No artifacts yet/);

    fill('SHA A', '   ');
    fill('SHA B', 'bbb');
    expect(screen.getByRole('button', { name: 'Diff' })).toBeDisabled();

    fill('SHA A', ' a/a ');
    fill('SHA B', 'bbb ');
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));

    await screen.findByText('No differences between these two artifacts.');
    expect(get).toHaveBeenLastCalledWith('/artifacts/a%2Fa/diff/bbb');
  });

  it('drops a shown diff when a SHA changes, also through the A button', async () => {
    const sha = 'abcdef0123456789abcdef';
    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/artifacts'
          ? [{ sha, objective_id: 'obj-1', agent_id: 'agent-1', created_at: '2026-03-04T12:00:00Z' }]
          : { diff: '+new line' },
      ),
    );

    render(<ArtifactsPage />);
    await screen.findByText('obj-1');
    fill('SHA A', 'aaa');
    fill('SHA B', 'bbb');
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));
    await screen.findByText('+new line');

    fill('SHA B', 'ccc');
    expect(screen.queryByText('+new line')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));
    await screen.findByText('+new line');
    fireEvent.click(screen.getByRole('button', { name: 'Use abcdef0123456789 as SHA A' }));
    expect(screen.queryByText('+new line')).not.toBeInTheDocument();
  });

  it('lets the keyboard reach the diff, under a name', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/artifacts' ? [] : { diff: '+new line' }),
    );

    render(<ArtifactsPage />);
    await screen.findByText(/No artifacts yet/);
    fill('SHA A', 'aaa');
    fill('SHA B', 'bbb');
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));

    const result = await screen.findByRole('region', { name: 'Diff result' });
    expect(result).toHaveTextContent('+new line');
    expect(result).toHaveAttribute('tabindex', '0');
  });

  it('ignores an answer that arrives for an older pair', async () => {
    let answer!: (v: { diff: string }) => void;
    get.mockImplementation((path: string) =>
      path === '/artifacts'
        ? Promise.resolve([])
        : new Promise<{ diff: string }>((resolve) => { answer = resolve; }),
    );

    render(<ArtifactsPage />);
    await screen.findByText(/No artifacts yet/);
    fill('SHA A', 'aaa');
    fill('SHA B', 'bbb');
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));
    fill('SHA A', 'ccc');
    expect(screen.queryByText('Diffing…')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Diff' })).not.toBeDisabled();

    await act(async () => answer({ diff: '+old pair' }));
    expect(screen.queryByText('+old pair')).not.toBeInTheDocument();
  });

  it('gives the full SHA behind the shortened one', async () => {
    const sha = 'abcdef0123456789abcdef';
    get.mockResolvedValue([
      { sha, objective_id: 'obj-1', agent_id: 'agent-1', created_at: '2026-03-04T12:00:00Z' },
    ]);

    render(<ArtifactsPage />);
    const summary = (await screen.findByText('abcdef0123456789…')).closest('summary');
    expect(summary).not.toBeNull();
    expect(screen.getByText(sha).closest('details')).toBe(summary?.parentElement);
  });
});
