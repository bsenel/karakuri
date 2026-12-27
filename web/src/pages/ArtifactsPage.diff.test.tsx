import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { ArtifactsPage } from './ArtifactsPage';

const fill = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

describe('ArtifactsPage diff', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
  });

  it('trims and encodes the SHAs, and treats a blank one as missing', async () => {
    get.mockImplementation((path: string) => Promise.resolve(path === '/artifacts' ? [] : { diff: '' }));

    render(<ArtifactsPage />);
    await screen.findByText(/No artifacts yet/);

    fill('SHA A', '   ');
    fill('SHA B', 'bbb');
    expect(screen.getByRole('button', { name: 'Diff' })).toBeDisabled();

    fill('SHA A', ' a/a ');
    fill('SHA B', 'bbb ');
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));

    await screen.findByText('No differences between these two artifacts.');
    expect(get).toHaveBeenLastCalledWith('/artifacts/a%2Fa/diff/bbb');
  });
});
