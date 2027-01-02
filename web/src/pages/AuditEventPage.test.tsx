import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});
vi.mock('@/auth/AuthProvider', () => ({ useAuth: () => ({ can: () => true }) }));

import { APIError } from '@/api/client';
import { AuditEventPage } from './AuditEventPage';

// The page links back to the list, so it needs a router.
const renderPage = () => render(<MemoryRouter><AuditEventPage /></MemoryRouter>);

const auditEvent = {
  id: 'a1',
  objective_id: 'obj-1',
  success: true,
  kind: 'tool_call',
  created_at: '2026-10-10T08:00:00Z',
};

describe('AuditEventPage', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup — it would call get().
  beforeEach(() => {
    get.mockReset();
  });

  it('announces that it is loading', () => {
    // Never resolves: the page is still waiting on its first answer.
    get.mockReturnValue(new Promise(() => {}));

    renderPage();
    expect(screen.getByRole('status')).toHaveTextContent('Loading…');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('shows the event once it has loaded', async () => {
    get.mockResolvedValue(auditEvent);

    renderPage();
    await waitFor(() => expect(screen.getByRole('heading', { name: 'tool_call' })).toBeInTheDocument());
    expect(screen.getByText('succeeded')).toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('says the event was not found, with a way back and a retry', async () => {
    get.mockRejectedValue(new APIError(404, '{"message":"audit event not found"}'));

    renderPage();
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('Not found'));
    expect(screen.getByRole('link', { name: 'Back to the audit log' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument();
  });

  it('does not report a server failure as a missing event, and can retry', async () => {
    get.mockRejectedValue(new APIError(500, '{"message":"database is locked"}'));

    renderPage();
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(
        'Could not load this audit event: database is locked',
      ),
    );
    expect(screen.getByRole('alert')).not.toHaveTextContent('Not found');
    expect(screen.getByRole('link', { name: 'Back to the audit log' })).toBeInTheDocument();

    get.mockResolvedValue(auditEvent);
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    await waitFor(() => expect(screen.getByRole('heading', { name: 'tool_call' })).toBeInTheDocument());
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('does not call an expired quota question escalated or approved', async () => {
    get.mockResolvedValue({
      ...auditEvent,
      kind: 'rejection',
      success: false,
      escalation_reason: 'quota_question_expired',
      approver: 'system:timeout',
    });

    renderPage();
    const details = await screen.findByRole('region', { name: 'Audit event details' });
    expect(details).toHaveTextContent('Closed becausequota_question_expired');
    expect(details).toHaveTextContent('Closed bysystem:timeout');
    expect(details).not.toHaveTextContent('Escalated because');
    expect(details).not.toHaveTextContent('Approved by');
  });

  it('does not call a plan closed by a stop rejected', async () => {
    get.mockResolvedValue({
      ...auditEvent,
      kind: 'rejection',
      success: false,
      escalation_reason: 'closed_by_stop',
      approver: 'alice',
    });

    renderPage();
    const details = await screen.findByRole('region', { name: 'Audit event details' });
    expect(details).toHaveTextContent('Closed becauseclosed_by_stop');
    expect(details).toHaveTextContent('Closed byalice');
    expect(details).not.toHaveTextContent('Rejected by');
  });

  it('does not call an unknown outcome failed', async () => {
    get.mockResolvedValue({ ...auditEvent, success: false, outcome_unknown: true });

    renderPage();
    expect(await screen.findByText('unknown')).toHaveClass('pill', 'amber');
    expect(screen.queryByText('failed')).not.toBeInTheDocument();
  });

  it.each([
    ['approval', 'Approved by'],
    ['rejection', 'Rejected by'],
    ['modification', 'Modified by'],
    ['stop', 'Decided by'],
  ])('says what the approver of a %s row did', async (kind, label) => {
    get.mockResolvedValue({ ...auditEvent, kind, approver: 'alice' });

    renderPage();
    const details = await screen.findByRole('region', { name: 'Audit event details' });
    expect(details).toHaveTextContent(`${label}alice`);
  });

  const revisionNotApproved = {
    ...auditEvent,
    kind: 'rejection',
    escalation_reason: 'modify_loop_exceeded',
    approver: 'alice',
  };

  it('does not say that one modification too many was a rejection by that person', async () => {
    get.mockResolvedValue({ ...revisionNotApproved, payload_json: '{"choice":"modify"}' });

    renderPage();
    const details = await screen.findByRole('region', { name: 'Audit event details' });
    expect(details).toHaveTextContent('Modified byalice');
    expect(details).not.toHaveTextContent('Rejected by');
  });

  it('says who rejected a revised plan', async () => {
    get.mockResolvedValue({ ...revisionNotApproved, payload_json: '{"choice":"reject"}' });

    renderPage();
    const details = await screen.findByRole('region', { name: 'Audit event details' });
    expect(details).toHaveTextContent('Rejected byalice');
    expect(details).not.toHaveTextContent('Modified by');
  });

  it('does not guess what was decided from an unreadable payload', async () => {
    get.mockResolvedValue({ ...revisionNotApproved, payload_json: '{' });

    renderPage();
    const details = await screen.findByRole('region', { name: 'Audit event details' });
    expect(details).toHaveTextContent('Decided byalice');
  });

  it('says that a row escalated when it records an escalation', async () => {
    get.mockResolvedValue({ ...auditEvent, kind: 'escalation', escalation_reason: 'low_confidence' });

    renderPage();
    const details = await screen.findByRole('region', { name: 'Audit event details' });
    expect(details).toHaveTextContent('Escalated becauselow_confidence');
  });

  it('does not say that any other row with a reason escalated', async () => {
    get.mockResolvedValue({ ...auditEvent, kind: 'stop', escalation_reason: 'owner asked' });

    renderPage();
    const details = await screen.findByRole('region', { name: 'Audit event details' });
    expect(details).toHaveTextContent('Reasonowner asked');
    expect(details).not.toHaveTextContent('Escalated because');
  });

  it('links to the objective of a row, and to its other events', async () => {
    get.mockResolvedValue(auditEvent);

    renderPage();
    expect(await screen.findByRole('link', { name: 'obj-1' })).toHaveAttribute('href', '/objectives/obj-1');
    expect(screen.getByRole('link', { name: 'Everything else on this objective' })).toHaveAttribute(
      'href',
      '/audit?objective=obj-1',
    );
  });

  it('offers the audit log for a row that has no objective', async () => {
    get.mockResolvedValue({ ...auditEvent, objective_id: '', kind: 'authz_denied', success: false });

    renderPage();
    expect(await screen.findByRole('link', { name: 'Back to the audit log' })).toHaveAttribute('href', '/audit');
    expect(screen.getAllByRole('link')).toHaveLength(1);
    expect(screen.queryByText('Objective')).not.toBeInTheDocument();
  });

  it('has a heading while it loads', () => {
    get.mockReturnValue(new Promise(() => {}));

    renderPage();
    expect(screen.getByRole('heading', { level: 1, name: 'Audit event' })).toBeInTheDocument();
  });

  it.each([404, 500])('keeps a heading when the request fails with %i', async (status) => {
    get.mockRejectedValue(new APIError(status, '{"message":"no"}'));

    renderPage();
    await screen.findByRole('alert');
    expect(screen.getByRole('heading', { level: 1, name: 'Audit event' })).toBeInTheDocument();
  });

  it('names the region that holds the event details',async () => {
    get.mockResolvedValue(auditEvent);

    renderPage();
    await waitFor(() =>
      expect(screen.getByRole('region', { name: 'Audit event details' })).toHaveTextContent('succeeded'),
    );
  });
});
