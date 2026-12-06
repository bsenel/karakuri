import { render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { HealthPage } from './HealthPage';

describe('HealthPage accessibility', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
  });

  it('says in words which instance is the default', async () => {
    get.mockResolvedValue({
      providers: {},
      adapters: [
        { slot: 'git', instance: 'main', type: 'github', active: true, is_default: true },
        { slot: 'git', instance: 'spare', type: 'noop', active: false, is_default: false },
      ],
    });

    render(<HealthPage />);
    const table = await screen.findByRole('table', { name: 'git adapters' });
    const rows = within(table).getAllByRole('row');
    expect(within(rows[1]).getByRole('img', { name: 'default' })).toHaveTextContent('★');
    expect(within(rows[2]).getByRole('img', { name: 'not default' })).toBeEmptyDOMElement();
  });
});
