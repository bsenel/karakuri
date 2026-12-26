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
import { TwinsPage } from './TwinsPage';

describe('TwinsPage create', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  const renderPage = async () => {
    get.mockResolvedValue([]);
    render(
      <MemoryRouter>
        <TwinsPage />
      </MemoryRouter>,
    );
    await waitFor(() => expect(screen.getByText(/No twins yet/)).toBeInTheDocument());
    fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'Platform team' } });
  };

  it('disables the button while a create is in flight, so it cannot be sent twice', async () => {
    // Never resolves: the create is still in flight.
    post.mockReturnValue(new Promise(() => {}));
    await renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    const pending = await screen.findByRole('button', { name: 'Creating…' });
    expect(pending).toBeDisabled();
    fireEvent.click(pending);
    expect(post).toHaveBeenCalledTimes(1);
  });

  it('enables the button again once the create fails', async () => {
    post.mockRejectedValue(new APIError(500, '{"message":"database unavailable"}'));
    await renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() =>
      expect(screen.getByText('Could not create twin “Platform team”: database unavailable')).toBeInTheDocument(),
    );
    expect(screen.getByRole('button', { name: 'Create' })).toBeEnabled();
  });

  it('refuses a blank name, and sends the create once a real one is typed', async () => {
    post.mockResolvedValue({});
    await renderPage();
    const field = screen.getByLabelText('Name');
    const message = 'Name is blank; give the twin a name, e.g. Platform team.';
    fireEvent.change(field, { target: { value: '   ' } });
    expect(screen.queryByText(message)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    expect(post).not.toHaveBeenCalled();
    expect(screen.getByRole('alert')).toHaveTextContent(message);
    expect(field).toHaveAttribute('aria-invalid', 'true');
    expect(field).toHaveAccessibleDescription(message);

    fireEvent.change(field, { target: { value: 'Platform team' } });
    expect(screen.queryByText(message)).not.toBeInTheDocument();
    expect(field).not.toHaveAttribute('aria-invalid');
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await screen.findByText('Created twin “Platform team”.');
    expect(post).toHaveBeenCalledWith('/twins/', { name: 'Platform team', kind: 'team', domain: 'software' });
  });
});
