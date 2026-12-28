import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stubs have to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post, put: vi.fn(), del: vi.fn() } };
});

import { APIError } from '@/api/client';
import { TwinsPage } from './TwinsPage';

describe('TwinsPage reload failure', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  const submit = async () => {
    get.mockResolvedValue([]);
    render(<MemoryRouter><TwinsPage /></MemoryRouter>);
    await screen.findByText(/No twins yet/);
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), { target: { value: 'Platform' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));
  };

  it('offers Retry when the reload after a create fails', async () => {
    // The create itself works; everything read after it is refused.
    post.mockImplementation(() => {
      get.mockRejectedValue(new APIError(503, '{"message":"database unavailable"}'));
      return Promise.resolve({});
    });
    await submit();

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('Could not load twins: database unavailable'),
    );
    get.mockResolvedValue([]);
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));

    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
    expect(post).toHaveBeenCalledTimes(1);
  });

  it('offers no Retry when the create itself fails', async () => {
    post.mockRejectedValue(new APIError(400, '{"message":"refused"}'));
    await submit();

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('Could not create twin “Platform”: refused'),
    );
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument();
  });
});
