import { fireEvent, render, screen, waitFor } from '@testing-library/react';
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
import { ObjectivesPage } from './ObjectivesPage';

describe('ObjectivesPage', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup — it would call get().
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  it('says it is loading rather than that there are no objectives', () => {
    // Never resolves: the page is still waiting on its first answer.
    get.mockReturnValue(new Promise(() => {}));

    render(<ObjectivesPage />);
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(screen.queryByText(/No objectives yet/)).not.toBeInTheDocument();
  });

  it('says how to create the first objective once the list is known to be empty', async () => {
    // The objectives, the templates and the twins are all empty.
    get.mockResolvedValue([]);

    render(<ObjectivesPage />);
    await waitFor(() => expect(screen.getByText(/No objectives yet/)).toBeInTheDocument());
    expect(screen.getByText('krk objective create')).toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    expect(screen.queryByText('Retry')).not.toBeInTheDocument();
  });

  it('shows the message of a failed request with a retry, and does not claim the list is empty', async () => {
    get.mockRejectedValue(new APIError(403, '{"message":"objective:read is not granted"}'));

    render(<ObjectivesPage />);
    await waitFor(() =>
      expect(screen.getByText('Could not load objectives: objective:read is not granted')).toBeInTheDocument(),
    );
    expect(screen.getByText('Retry')).toBeInTheDocument();
    expect(screen.queryByText(/No objectives yet/)).not.toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('ties every label of the create form to its field', async () => {
    get.mockResolvedValue([]);

    render(<ObjectivesPage />);
    await waitFor(() => expect(screen.getByText(/No objectives yet/)).toBeInTheDocument());

    // A <label> beside a field names nothing until htmlFor points at it: a
    // screen reader announced five unnamed text fields and combo boxes.
    expect(screen.getByRole('textbox', { name: 'Title' })).toBeRequired();
    expect(screen.getByRole('spinbutton', { name: 'Max iterations' })).toHaveValue(20);
    expect(screen.getByRole('combobox', { name: 'Twin' })).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Domain' })).toHaveValue('software');
    expect(screen.getByRole('combobox', { name: 'Template' })).toBeInTheDocument();
  });

  it('tells a screen reader that it is loading, and then what went wrong', async () => {
    // Text that appears on its own is silent unless it sits in a live region.
    let fail: (e: unknown) => void = () => {};
    get.mockReturnValue(new Promise((_, reject) => { fail = reject; }));

    render(<ObjectivesPage />);
    expect(screen.getByRole('status')).toHaveTextContent('Loading…');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    fail(new APIError(403, '{"message":"objective:read is not granted"}'));
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('objective:read is not granted'),
    );
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('announces the objective it just created', async () => {
    get.mockResolvedValue([]);
    post.mockResolvedValue({ id: 'o_1' });

    render(<ObjectivesPage />);
    await waitFor(() => expect(screen.getByText(/No objectives yet/)).toBeInTheDocument());
    expect(screen.queryByRole('status')).not.toBeInTheDocument();

    fireEvent.change(screen.getByRole('textbox', { name: 'Title' }), { target: { value: 'Ship the docs' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() =>
      expect(screen.getByRole('status')).toHaveTextContent('Created objective “Ship the docs”.'),
    );
    expect(post).toHaveBeenCalledWith('/objectives/', expect.objectContaining({ title: 'Ship the docs' }));
    expect(screen.getByRole('textbox', { name: 'Title' })).toHaveValue('');
  });

  it('says a failed create was the create, not the list', async () => {
    get.mockResolvedValue([]);
    post.mockRejectedValue(new APIError(400, '{"message":"max_iterations must be positive"}'));

    render(<ObjectivesPage />);
    await waitFor(() => expect(screen.getByText(/No objectives yet/)).toBeInTheDocument());

    fireEvent.change(screen.getByRole('textbox', { name: 'Title' }), { target: { value: 'Ship the docs' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'Could not create objective “Ship the docs”: max_iterations must be positive',
      ),
    );
    // The list itself loaded, so there is nothing to retry.
    expect(screen.queryByText('Retry')).not.toBeInTheDocument();
  });

  it('lists objectives and still creates when templates and twins cannot be read', async () => {
    get.mockImplementation((path: string) =>
      path === '/objectives'
        ? Promise.resolve([{
            id: 'o_1',
            title: 'Ship the docs',
            domain: 'software',
            status: 'active',
            created_at: '2026-11-21T00:00:00Z',
            updated_at: '2026-11-21T00:00:00Z',
          }])
        : Promise.reject(new APIError(403, '{"message":"not granted"}')),
    );
    post.mockResolvedValue({ id: 'o_2' });

    render(<MemoryRouter><ObjectivesPage /></MemoryRouter>);
    expect(await screen.findByRole('link', { name: 'Ship the docs' })).toBeInTheDocument();
    expect(await screen.findByText('Could not load templates: not granted')).toBeInTheDocument();
    expect(screen.getByText('Could not load twins: not granted')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByText('Retry')).not.toBeInTheDocument();

    fireEvent.change(screen.getByRole('textbox', { name: 'Title' }), { target: { value: 'Next' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));
    expect(await screen.findByText('Created objective “Next”.')).toBeInTheDocument();
  });

  it('colours a converged objective as done and a blocked one as waiting', async () => {
    const row = {
      domain: 'software',
      created_at: '2026-11-21T00:00:00Z',
      updated_at: '2026-11-21T00:00:00Z',
    };
    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/objectives'
          ? [
              { ...row, id: 'o_1', title: 'Keep the docs fresh', status: 'converged' },
              { ...row, id: 'o_2', title: 'Triage issues', status: 'blocked' },
            ]
          : [],
      ),
    );

    render(<MemoryRouter><ObjectivesPage /></MemoryRouter>);

    expect(await screen.findByText('converged')).toHaveClass('pill', 'green');
    expect(screen.getByText('blocked')).toHaveClass('pill', 'amber');
  });

  it('names a known twin with a link, and shows the ID of an unknown one', async () => {
    const stamp = { created_at: '2026-11-21T00:00:00Z', updated_at: '2026-11-21T00:00:00Z' };
    const row = { ...stamp, domain: 'software', status: 'active' };
    get.mockImplementation((path: string) => {
      if (path === '/objectives') {
        return Promise.resolve([
          { ...row, id: 'o_1', title: 'First', twin_id: 'tw_1' },
          { ...row, id: 'o_2', title: 'Second', twin_id: 'tw_9' },
        ]);
      }
      return Promise.resolve(
        path === '/twins' ? [{ ...stamp, id: 'tw_1', name: 'Ann', kind: 'person', domain: 'software' }] : [],
      );
    });

    render(<MemoryRouter><ObjectivesPage /></MemoryRouter>);

    expect(await screen.findByRole('link', { name: 'Ann' })).toHaveAttribute('href', '/twins/tw_1');
    expect(await screen.findByText('tw_9')).toBeInTheDocument();
    expect(screen.queryByText('tw_1')).not.toBeInTheDocument();
  });

  it('names the objectives table for a screen reader', async () => {
    get.mockResolvedValue([]);

    render(<ObjectivesPage />);
    await waitFor(() => expect(screen.getByText(/No objectives yet/)).toBeInTheDocument());
    expect(screen.getByRole('table', { name: 'Objectives' })).toBeInTheDocument();
  });
});
