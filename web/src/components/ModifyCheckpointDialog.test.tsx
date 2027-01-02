import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { ModifyCheckpointDialog } from './ModifyCheckpointDialog';
import { APIError } from '@/api/client';
import type { Checkpoint } from '@/api/types';

function checkpoint(over: Partial<Checkpoint> = {}): Checkpoint {
  return {
    id: 'cp-1',
    objective_id: 'obj-1',
    reason: 'low confidence',
    status: 'pending',
    created_at: '2026-03-04T12:00:00Z',
    actions: [{ capability: 'git.push', reason: 'publish the branch' }],
    ...over,
  };
}

describe('ModifyCheckpointDialog', () => {
  it('is a modal dialog named by its heading', () => {
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={vi.fn()} onSubmit={vi.fn()} />);

    // Without the role and the name a screen reader lands in an unnamed group
    // of fields with no hint that the page behind it is inert.
    const dialog = screen.getByRole('dialog', { name: 'Modify checkpoint' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');
  });

  it('says what a second escalation does, as krk checkpoint resolve --help does', () => {
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={vi.fn()} onSubmit={vi.fn()} />);

    const dialog = screen.getByRole('dialog', { name: 'Modify checkpoint' });
    expect(dialog).toHaveTextContent('If it escalates again, anything but approve ends the loop.');
    expect(dialog).not.toHaveTextContent('auto-rejects');
  });

  it('names every field, not only the ones a placeholder describes', () => {
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={vi.fn()} onSubmit={vi.fn()} />);

    // The headings above the fields are not labels, and a placeholder
    // disappears on the first keystroke.
    expect(screen.getByRole('textbox', { name: 'Constraints' })).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Note' })).toBeInTheDocument();
    expect(screen.getByRole('spinbutton', { name: 'Confidence floor (optional)' })).toBeInTheDocument();
  });

  it('names the actions to remove as krk checkpoint resolve --remove-action does', async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={vi.fn()} onSubmit={onSubmit} />);

    const group = screen.getByRole('group', { name: 'Remove actions' });
    fireEvent.click(within(group).getByRole('checkbox', { name: /git\.push/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Submit modification' }));

    await waitFor(() =>
      expect(onSubmit).toHaveBeenCalledWith('', expect.objectContaining({ removed_actions: ['git.push'] })),
    );
  });

  it('moves keyboard focus to its first control when it opens', () => {
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={vi.fn()} onSubmit={vi.fn()} />);

    expect(screen.getByRole('checkbox', { name: /git\.push/ })).toHaveFocus();
  });

  it('moves focus to Constraints when there is no action to remove', () => {
    render(<ModifyCheckpointDialog checkpoint={checkpoint({ actions: [] })} onClose={vi.fn()} onSubmit={vi.fn()} />);

    expect(screen.getByRole('textbox', { name: 'Constraints' })).toHaveFocus();
  });

  it('closes on Escape and on nothing else', () => {
    const onClose = vi.fn();
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={onClose} onSubmit={vi.fn()} />);

    fireEvent.keyDown(window, { key: 'Enter' });
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('stays open on Escape and a backdrop click while the submit is in flight', () => {
    const onClose = vi.fn();
    const onSubmit = vi.fn(() => new Promise<void>(() => {}));
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={onClose} onSubmit={onSubmit} />);

    fireEvent.click(screen.getByRole('button', { name: 'Submit modification' }));
    fireEvent.keyDown(window, { key: 'Escape' });
    // The backdrop is the dialog's parent and has no role to query it by.
    fireEvent.click(screen.getByRole('dialog').parentElement as HTMLElement);

    expect(onClose).not.toHaveBeenCalled();
  });

  it('announces a failed submit and stays open', async () => {
    const onClose = vi.fn();
    const onSubmit = vi.fn().mockRejectedValue(new Error('checkpoint already resolved'));
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={onClose} onSubmit={onSubmit} />);

    fireEvent.click(screen.getByRole('button', { name: 'Submit modification' }));

    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('checkpoint already resolved'));
    expect(onClose).not.toHaveBeenCalled();
  });

  it("shows the server's message rather than the raw response", async () => {
    const onSubmit = vi.fn().mockRejectedValue(new APIError(409, '{"error":"checkpoint already resolved"}'));
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={vi.fn()} onSubmit={onSubmit} />);

    fireEvent.click(screen.getByRole('button', { name: 'Submit modification' }));

    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('checkpoint already resolved'));
    expect(screen.getByRole('alert')).not.toHaveTextContent('API 409');
  });

  it.each(['80', '-1'])('refuses a confidence floor of %s before it is sent', (value) => {
    const onSubmit = vi.fn();
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={vi.fn()} onSubmit={onSubmit} />);

    fireEvent.change(screen.getByRole('spinbutton', { name: 'Confidence floor (optional)' }), { target: { value } });

    expect(screen.getByRole('alert')).toHaveTextContent('Enter a confidence between 0 and 1');
    const submit = screen.getByRole('button', { name: 'Submit modification' });
    expect(submit).toBeDisabled();
    fireEvent.click(submit);
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it.each([
    ['0.8', { revised_confidence: 0.8 }],
    ['', {}],
  ])('accepts a confidence floor of "%s"', async (value, sent) => {
    const onSubmit = vi.fn().mockResolvedValue(undefined);
    render(<ModifyCheckpointDialog checkpoint={checkpoint()} onClose={vi.fn()} onSubmit={onSubmit} />);

    // Start out of range so that clearing the field is a real change.
    const floor = screen.getByRole('spinbutton', { name: 'Confidence floor (optional)' });
    fireEvent.change(floor, { target: { value: '80' } });
    fireEvent.change(floor, { target: { value } });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Submit modification' }));

    await waitFor(() => expect(onSubmit).toHaveBeenCalledWith('', sent));
  });
});
