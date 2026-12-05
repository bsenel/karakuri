import { fireEvent, render, screen, waitFor }from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { ReasonDialog } from './ReasonDialog';

describe('ReasonDialog', () => {
  it('moves keyboard focus to the Reason field when it opens', () => {
    render(<ReasonDialog title="Stop this loop" confirmLabel="Stop" onClose={vi.fn()} onConfirm={vi.fn()} />);

    // Focus left on the button behind the backdrop means a keyboard user has
    // to tab through the inert page to reach the one thing being asked.
    expect(screen.getByRole('textbox', { name: 'Reason' })).toHaveFocus();
  });

  it('stays open on Escape and a backdrop click while the request is in flight', async () => {
    const onClose = vi.fn();
    let fail: (e: Error) => void = () => {};
    const onConfirm = vi.fn(() => new Promise<void>((_, reject) => { fail = reject; }));
    render(<ReasonDialog title="Stop this loop" confirmLabel="Stop" onClose={onClose} onConfirm={onConfirm} />);

    fireEvent.change(screen.getByRole('textbox', { name: 'Reason' }), { target: { value: 'runaway' } });
    fireEvent.click(screen.getByRole('button', { name: 'Stop' }));
    fireEvent.keyDown(window, { key: 'Escape' });
    // The backdrop is the dialog's parent and has no role to query it by.
    fireEvent.click(screen.getByRole('dialog').parentElement as HTMLElement);
    expect(onClose).not.toHaveBeenCalled();

    // Once the failure is shown, the dialog can be dismissed again.
    fail(new Error('stop refused'));
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('stop refused'));
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
