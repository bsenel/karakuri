import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { ArtifactsPage } from './ArtifactsPage';

describe('ArtifactsPage accessibility', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
  });

  it('names its table and applies the filter when the form is submitted', async () => {
    get.mockResolvedValue([]);

    render(<ArtifactsPage />);
    expect(screen.getByRole('table', { name: 'Artifacts' })).toBeInTheDocument();
    await screen.findByText(/No artifacts yet/);

    const field = screen.getByRole('textbox', { name: 'Objective ID' });
    fireEvent.change(field, { target: { value: 'obj-2' } });
    // What pressing Enter in the field does in a browser.
    fireEvent.submit(field.closest('form') as HTMLFormElement);

    await screen.findByText(/No artifacts for objective obj-2/);
    expect(get).toHaveBeenLastCalledWith('/artifacts?objective_id=obj-2');
  });
});
