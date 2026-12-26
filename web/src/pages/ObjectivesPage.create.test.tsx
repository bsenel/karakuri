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

describe('ObjectivesPage create', () => {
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
        <ObjectivesPage />
      </MemoryRouter>,
    );
    await waitFor(() => expect(screen.getByText(/No objectives yet/)).toBeInTheDocument());
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Ship it' } });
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
      expect(screen.getByText('Could not create objective “Ship it”: database unavailable')).toBeInTheDocument(),
    );
    expect(screen.getByRole('button', { name: 'Create' })).toBeEnabled();
  });

  it('refuses a blank title, and sends the create once a real one is typed', async () => {
    post.mockResolvedValue({});
    await renderPage();
    const field = screen.getByLabelText('Title');
    const message = 'Title is blank; give the objective a name, e.g. Ship the export endpoint.';
    fireEvent.change(field, { target: { value: '   ' } });
    expect(screen.queryByText(message)).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    expect(post).not.toHaveBeenCalled();
    expect(screen.getByRole('alert')).toHaveTextContent(message);
    expect(field).toHaveAttribute('aria-invalid', 'true');
    expect(field).toHaveAccessibleDescription(message);

    fireEvent.change(field, { target: { value: 'Ship the export endpoint' } });
    expect(screen.queryByText(message)).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await screen.findByText('Created objective “Ship the export endpoint”.');
    expect(post).toHaveBeenCalledWith('/objectives/', {
      title: 'Ship the export endpoint',
      domain: 'software',
      max_iterations: 20,
    });
  });

  it('keeps a cleared Max iterations empty and refuses it', async () => {
    await renderPage();
    const field = screen.getByLabelText('Max iterations');
    fireEvent.change(field, { target: { value: '' } });

    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    expect(post).not.toHaveBeenCalled();
    expect(field).toHaveValue(null);
    expect(field).toHaveAccessibleDescription('Enter a whole number of 1 or more for Max iterations.');
  });
});
