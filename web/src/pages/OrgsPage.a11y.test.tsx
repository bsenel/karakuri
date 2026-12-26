import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stubs have to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post, put: vi.fn(), del: vi.fn() } };
});
vi.mock('@/auth/AuthProvider', () => ({ useAuth: () => ({ can: () => true }) }));

import { OrgsPage } from './OrgsPage';

describe('OrgsPage keyboard use', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
    post.mockReset();
  });

  it('adds when the name field is submitted, and not when it is blank', async () => {
    get.mockResolvedValue([]);
    post.mockResolvedValue({});

    render(<OrgsPage />);
    const field = await screen.findByRole('textbox', { name: 'New organisation' });
    const form = field.closest('form') as HTMLFormElement;

    // What pressing Enter in the field does in a browser.
    fireEvent.submit(form);
    expect(post).not.toHaveBeenCalled();

    fireEvent.change(field, { target: { value: ' Acme ' } });
    fireEvent.submit(form);

    await waitFor(() =>
      expect(post).toHaveBeenCalledWith('/containers', { kind: 'org', name: 'Acme', parent_id: '' }),
    );
    await waitFor(() => expect(field).toHaveValue(''));
  });
});
