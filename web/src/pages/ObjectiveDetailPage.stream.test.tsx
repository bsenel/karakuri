import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { Link, MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { get, post, stream } = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  stream: { emit: (() => {}) as (e: { type: string; timestamp: string }) => void },
}));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post, put: vi.fn(), del: vi.fn() } };
});
vi.mock('@/auth/AuthProvider', () => ({ useAuth: () => ({ can: () => true }) }));
// Keeps the handler so the test can push events down the stream.
vi.mock('@/api/sse', () => ({
  streamObjective: (_id: string, onEvent: typeof stream.emit) => {
    stream.emit = onEvent;
    return { close: () => {} };
  },
}));
vi.mock('@/components/StandingPanel', () => ({ StandingPanel: () => null }));

import { ObjectiveDetailPage } from './ObjectiveDetailPage';

const objective = { id: 'o1', title: 'Ship the docs', domain: 'software', status: 'active', created_at: '', updated_at: '' };

describe('ObjectiveDetailPage stream', () => {
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    // jsdom has no scrollTo; the page scrolls the event list after each event.
    if (!Element.prototype.scrollTo) Element.prototype.scrollTo = vi.fn() as never;
  });

  it('says live updates are disconnected, and drops the notice once events resume', async () => {
    get.mockResolvedValue(objective);
    // The page reads its id from the route; without one it never subscribes to the stream.
    render(
      <MemoryRouter initialEntries={['/objectives/o1']}>
        <Routes>
          <Route path="/objectives/:id" element={<ObjectiveDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Ship the docs' })).toBeInTheDocument());

    act(() => stream.emit({ type: 'stream_error', timestamp: '2026-11-22T10:00:00Z' }));
    expect(screen.getByText(/Live updates are disconnected/)).toBeInTheDocument();

    act(() => stream.emit({ type: 'step', timestamp: '2026-11-22T10:00:05Z' }));
    expect(screen.queryByText(/Live updates are disconnected/)).not.toBeInTheDocument();
  });

  // One route with a link beside it, so the page is reused as the router reuses it.
  const renderWithNext = () =>
    render(
      <MemoryRouter initialEntries={['/objectives/o1']}>
        <Link to="/objectives/o2">Next objective</Link>
        <Routes>
          <Route path="/objectives/:id" element={<ObjectiveDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );
  const second = { ...objective, id: 'o2', title: 'Fix the build' };

  it("leaves one objective's events and loop behind when the route moves to another", async () => {
    const running = { loop_id: 'l1', objective_id: 'o1', iteration: 3, paused: false, completed: false };
    get.mockImplementation((path: string) =>
      Promise.resolve(path.startsWith('/loops/') ? running : path === '/objectives/o2' ? second : objective),
    );
    post.mockResolvedValue({ loop_id: 'l1' });
    renderWithNext();
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Ship the docs' })).toBeInTheDocument());
    act(() => stream.emit({ type: 'step', timestamp: '2026-11-22T10:00:00Z' }));
    fireEvent.click(screen.getByRole('button', { name: 'Start loop' }));
    await waitFor(() => expect(screen.getByText(/iteration 3/)).toBeInTheDocument());

    fireEvent.click(screen.getByRole('link', { name: 'Next objective' }));

    await waitFor(() => expect(screen.getByRole('heading', { name: 'Fix the build' })).toBeInTheDocument());
    expect(screen.queryByText(/iteration 3/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Start loop' })).toBeEnabled();
    expect(screen.getByText(/No events yet/)).toBeInTheDocument();
  });

  it('ignores an answer for the objective the route has left', async () => {
    let answerOld: (o: unknown) => void = () => {};
    get.mockImplementation((path: string) =>
      path === '/objectives/o1'
        ? new Promise((resolve) => { answerOld = resolve; })
        : Promise.resolve(second),
    );
    renderWithNext();
    fireEvent.click(screen.getByRole('link', { name: 'Next objective' }));
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Fix the build' })).toBeInTheDocument());

    await act(async () => answerOld(objective));

    expect(screen.getByRole('heading', { name: 'Fix the build' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Ship the docs' })).not.toBeInTheDocument();
  });

  it('drops the notice once the stream reconnects, even when no event follows', async () => {
    get.mockResolvedValue(objective);
    render(
      <MemoryRouter initialEntries={['/objectives/o1']}>
        <Routes>
          <Route path="/objectives/:id" element={<ObjectiveDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Ship the docs' })).toBeInTheDocument());

    act(() => stream.emit({ type: 'stream_error', timestamp: '2026-11-22T10:00:00Z' }));
    expect(screen.getByText(/Live updates are disconnected/)).toBeInTheDocument();

    // An idle standing objective sends nothing between passes; the reconnect alone must clear it.
    act(() => stream.emit({ type: 'stream_open', timestamp: '2026-11-22T10:00:03Z' }));
    expect(screen.queryByText(/Live updates are disconnected/)).not.toBeInTheDocument();
  });
});
