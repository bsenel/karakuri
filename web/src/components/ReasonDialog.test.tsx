import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import { ReasonDialog } from './ReasonDialog';

describe('ReasonDialog', () => {
  it('moves keyboard focus to the Reason field when it opens', () => {
    render(<ReasonDialog title="Stop this loop" confirmLabel="Stop" onClose={vi.fn()} onConfirm={vi.fn()} />);

    // Focus left on the button behind the backdrop means a keyboard user has
    // to tab through the inert page to reach the one thing being asked.
    expect(screen.getByRole('textbox', { name: 'Reason' })).toHaveFocus();
  });
});
