import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { AuditPage } from './AuditPage';

// The page reads its filters from the query string, so it needs a router.
const renderPage = () => render(<MemoryRouter><AuditPage /></MemoryRouter>);

describe('AuditPage', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup — it would call get().
  beforeEach(() => {
    get.mockReset();
  });

  it('does not report a failed search as no matching events', async () => {
    get.mockRejectedValue(new Error('API 500: boom'));

    renderPage();
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('Could not load audit events: API 500: boom'),
    );
    expect(screen.queryByText(/No audit events yet/)).not.toBeInTheDocument();
  });

  it('tells a screen reader that it is loading, and then what to do about a failure', async () => {
    let fail: (e: unknown) => void = () => {};
    get.mockReturnValue(new Promise((_, reject) => { fail = reject; }));

    renderPage();
    expect(screen.getByRole('status')).toHaveTextContent('Loading…');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    fail(new Error('API 500: boom'));
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('Check that the server is running, then retry.'),
    );
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('asks again when Retry is pressed', async () => {
    get.mockRejectedValueOnce(new Error('API 500: boom'));
    // The server answers a nil slice as null.
    get.mockResolvedValue(null);

    renderPage();
    await waitFor(() => expect(screen.getByRole('alert')).toBeInTheDocument());
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));

    await waitFor(() => expect(screen.getByText(/No audit events yet/)).toBeInTheDocument());
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(get).toHaveBeenCalledTimes(2);
  });

  it('says how to see more when a filter hides every event', async () => {
    get.mockResolvedValue([]);

    render(<MemoryRouter initialEntries={['/audit?kind=rejection']}><AuditPage /></MemoryRouter>);
    expect(
      await screen.findByText('No matching audit events. Clear the filters above to see every event.'),
    ).toBeInTheDocument();
    expect(screen.queryByText(/No audit events yet/)).not.toBeInTheDocument();
  });

  it('names where events come from when there are none at all', async () => {
    get.mockResolvedValue([]);

    renderPage();
    expect(await screen.findByText(/No audit events yet/)).toHaveTextContent(
      'No audit events yet. They appear when an agent runs a tool or a checkpoint is resolved; krk audit reads the same log.',
    );
  });

  it('opens and closes an event from the keyboard', async () => {
    get.mockResolvedValue([
      { id: 'ev-1', kind: 'approval', created_at: '2026-10-01T10:00:00Z', payload_json: '' },
    ]);

    renderPage();
    // The row is the control: it has to be reachable and say whether it is open.
    const row = await screen.findByRole('button', { name: /ev-1/ });
    expect(row).toHaveAttribute('tabindex', '0');
    expect(row).toHaveAttribute('aria-expanded', 'false');

    fireEvent.keyDown(row, { key: 'Enter' });
    expect(row).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('no payload')).toBeInTheDocument();

    fireEvent.keyDown(row, { key: ' ' });
    expect(row).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText('no payload')).not.toBeInTheDocument();
  });

  it('ties an expanded row to the payload it opened', async () => {
    get.mockResolvedValue([
      { id: 'ev-1', kind: 'approval', created_at: '2026-10-01T10:00:00Z', payload_json: '' },
    ]);

    renderPage();
    const row = await screen.findByRole('button', { name: /ev-1/ });
    expect(row).not.toHaveAttribute('aria-controls');

    fireEvent.click(row);
    expect(row).toHaveAttribute('aria-controls', 'audit-payload-ev-1');
    expect(document.getElementById('audit-payload-ev-1')).toHaveTextContent('no payload');

    fireEvent.click(row);
    expect(row).not.toHaveAttribute('aria-controls');
  });

  it('shows the capability of an event that has no objective', async () => {
    get.mockResolvedValue([
      { id: 'ev-1', kind: 'authz_denied', created_at: '2026-10-01T10:00:00Z', capability: 'objective:write' },
    ]);

    renderPage();
    const region = await screen.findByRole('region', { name: 'Audit events' });
    await screen.findByRole('button', { name: /ev-1/ });
    expect(region).toHaveTextContent('capability: objective:write');
    expect(region).not.toHaveTextContent('objective: ');
    expect(region).not.toHaveTextContent('·');
  });

  it('links an expanded row to the page of that event', async () => {
    get.mockResolvedValue([
      { id: 'ev/1', kind: 'approval', created_at: '2026-10-01T10:00:00Z', payload_json: '' },
    ]);

    renderPage();
    const row = await screen.findByRole('button', { name: /ev\/1/ });
    expect(screen.queryByRole('link', { name: 'Open this event' })).not.toBeInTheDocument();

    fireEvent.click(row);
    const link = screen.getByRole('link', { name: 'Open this event' });
    expect(link).toHaveAttribute('href', '/audit/ev%2F1');
    expect(row).not.toContainElement(link);
  });

  it('names the region that holds the events', async () => {
    get.mockResolvedValue([
      { id: 'ev-1', kind: 'approval', created_at: '2026-10-01T10:00:00Z', payload_json: '' },
    ]);

    renderPage();
    const region = await screen.findByRole('region', { name: 'Audit events' });
    expect(region).toContainElement(await screen.findByRole('button', { name: /ev-1/ }));
  });

  it('offers every kind that krk audit documents, after all', async () => {
    get.mockResolvedValue([]);

    renderPage();
    await screen.findByText(/No audit events yet/);
    const options = Array.from(screen.getByRole('combobox').querySelectorAll('option'));
    expect(options.map((o) => o.textContent)).toEqual([
      'all', 'execute', 'escalation', 'approval', 'modification', 'rejection', 'authz_denied',
      'promotion', 'demotion', 'clean_run_withheld', 'stop', 'baseline', 'target',
      'measurement', 'run_end', 'plan', 'refusal', 'supersession', 'quota_deferral',
      'already_delivered', 'delegation_credential_issued', 'set_aside', 'taken_up',
    ]);
  });

  it('says when since is incomplete, and leaves it out of the request', async () => {
    get.mockResolvedValue([]);

    render(<MemoryRouter initialEntries={['/audit?since=2026-06-01']}><AuditPage /></MemoryRouter>);
    // Nothing was filtered, so this is the unfiltered empty state.
    expect(await screen.findByText(/No audit events yet/)).toBeInTheDocument();
    const input = screen.getByPlaceholderText('2026-06-01T00:00:00Z');
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(input).toHaveAttribute('aria-describedby', 'audit-since-hint');
    expect(document.getElementById('audit-since-hint')).toHaveTextContent(
      'Since is not a complete timestamp, so it is not applied. Example: 2026-06-01T00:00:00Z',
    );
    expect(get).toHaveBeenCalledTimes(1);
    expect(get).toHaveBeenCalledWith('/audit?limit=100');
  });

  it('sends a complete since, offset included, without a warning', async () => {
    get.mockResolvedValue([]);

    renderPage();
    await screen.findByText(/No audit events yet/);
    const input = screen.getByPlaceholderText('2026-06-01T00:00:00Z');
    fireEvent.change(input, { target: { value: '2026-06-01T00:00:00+02:00' } });

    await waitFor(() =>
      expect(get).toHaveBeenCalledWith('/audit?since=2026-06-01T00%3A00%3A00%2B02%3A00&limit=100'),
    );
    expect(input).toHaveAttribute('aria-invalid', 'false');
    expect(document.getElementById('audit-since-hint')).not.toBeInTheDocument();
  });

  it('clears every filter at once and keeps the limit', async () => {
    get.mockResolvedValue([]);

    const url = '/audit?objective=o&agent=a&kind=rejection&bounds_violation=true&since=2026-06-01T00%3A00%3A00Z&limit=20';
    render(<MemoryRouter initialEntries={[url]}><AuditPage /></MemoryRouter>);
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));

    await waitFor(() => expect(get).toHaveBeenLastCalledWith('/audit?limit=20'));
    expect(screen.getByPlaceholderText('objective ID')).toHaveValue('');
    expect(screen.getByPlaceholderText('agent ID')).toHaveValue('');
    expect(screen.getByRole('combobox')).toHaveValue('');
    expect(screen.getByRole('checkbox')).not.toBeChecked();
    expect(screen.getByPlaceholderText('2026-06-01T00:00:00Z')).toHaveValue('');
    expect(screen.queryByRole('button', { name: 'Clear filters' })).not.toBeInTheDocument();
  });

  it('offers to clear a since that is not applied, but not a limit alone', async () => {
    get.mockResolvedValue([]);

    render(<MemoryRouter initialEntries={['/audit?since=2026-06-01&limit=20']}><AuditPage /></MemoryRouter>);
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));

    expect(screen.getByPlaceholderText('2026-06-01T00:00:00Z')).toHaveValue('');
    expect(screen.queryByRole('button', { name: 'Clear filters' })).not.toBeInTheDocument();
    expect(await screen.findByText(/No audit events yet/)).toBeInTheDocument();
  });

  it('says that a full page may not be the whole log', async () => {
    const event = (id: string) => ({ id, kind: 'approval', created_at: '2026-10-01T10:00:00Z', payload_json: '' });
    get.mockResolvedValue([event('ev-1'), event('ev-2')]);

    render(<MemoryRouter initialEntries={['/audit?limit=2']}><AuditPage /></MemoryRouter>);
    expect(
      await screen.findByText('Only 2 events are shown; there may be more. A filter narrows them.'),
    ).toHaveAttribute('role', 'status');
  });

  it('says nothing about a limit when the page is not full', async () => {
    get.mockResolvedValue([
      { id: 'ev-1', kind: 'approval', created_at: '2026-10-01T10:00:00Z', payload_json: '' },
    ]);

    renderPage();
    await screen.findByRole('button', { name: /ev-1/ });
    expect(screen.queryByText(/there may be more/)).not.toBeInTheDocument();
  });

  it('ignores an answer for an older filter that arrives late', async () => {
    const event = (id: string) => ({ id, kind: 'approval', created_at: '2026-10-01T10:00:00Z', payload_json: '' });
    let answerOld: (v: unknown) => void = () => {};
    let answerNew: (v: unknown) => void = () => {};
    get.mockReturnValueOnce(new Promise((resolve) => { answerOld = resolve; }));
    get.mockReturnValueOnce(new Promise((resolve) => { answerNew = resolve; }));

    renderPage();
    fireEvent.change(screen.getByPlaceholderText('objective ID'), { target: { value: 'o' } });
    await waitFor(() => expect(get).toHaveBeenCalledTimes(2));

    await act(async () => { answerNew([event('ev-new')]); });
    await act(async () => { answerOld([event('ev-old')]); });

    expect(screen.getByRole('button', { name: /ev-new/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /ev-old/ })).not.toBeInTheDocument();
  });

  it('ignores a failure for an older filter, and keeps loading the newer one', async () => {
    let failOld: (e: unknown) => void = () => {};
    get.mockReturnValueOnce(new Promise((_, reject) => { failOld = reject; }));
    get.mockReturnValueOnce(new Promise(() => {}));

    renderPage();
    fireEvent.change(screen.getByPlaceholderText('objective ID'), { target: { value: 'o' } });
    await waitFor(() => expect(get).toHaveBeenCalledTimes(2));
    await act(async () => { failOld(new Error('API 500: boom')); });

    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Loading…');
  });

  it.each([
    ['approval', '', '', 'Approved by alice'],
    ['rejection', '', '', 'Rejected by alice'],
    ['rejection', 'closed_by_stop', '', 'Closed by alice'],
    ['rejection', 'modify_loop_exceeded', '{"choice":"reject"}', 'Rejected by alice'],
    ['rejection', 'modify_loop_exceeded', 'not json', 'Decided by alice'],
  ])('words the approver of a %s row with reason "%s" and payload %s', async (kind, reason, payload, words) => {
    get.mockResolvedValue([{
      id: 'ev-1', kind, escalation_reason: reason, approver: 'alice',
      created_at: '2026-10-01T10:00:00Z', payload_json: payload,
    }]);

    renderPage();
    const row = await screen.findByRole('button', { name: /ev-1/ });
    expect(row).toHaveTextContent(words);
    expect(row).not.toHaveTextContent('approver:');
  });
});
