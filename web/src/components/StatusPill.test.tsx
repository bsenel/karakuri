import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { StatusPill } from './StatusPill';

describe('StatusPill', () => {
  it('colours a stopped objective as neither a success nor a failure', () => {
    render(<StatusPill status="stopped" />);
    expect(screen.getByText('stopped')).toHaveClass('pill', 'accent');
  });

  it('keeps the colour of a converged objective', () => {
    render(<StatusPill status="converged" />);
    expect(screen.getByText('converged')).toHaveClass('pill', 'green');
  });
});
