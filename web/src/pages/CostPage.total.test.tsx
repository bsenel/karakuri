import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

// vi.mock is hoisted above the imports, so the stub has to be created inside
// the factory and reached through vi.hoisted rather than closed over.
const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});
vi.mock('@/auth/AuthProvider', () => ({ useAuth: () => ({ can: () => true }) }));
// jsdom has no EventSource.
vi.mock('@/api/sse', () => ({ streamAll: () => ({ close: () => {} }) }));
// jsdom has no ResizeObserver, and the charts are not what these tests are about.
vi.mock('recharts', async () => {
  const actual = await vi.importActual<typeof import('recharts')>('recharts');
  return { ...actual, ResponsiveContainer: () => null };
});

import { CostPage } from './CostPage';

describe('CostPage total', () => {
  // Braces matter: mockReset returns the mock, and vitest runs a function
  // returned from beforeEach as that test's cleanup.
  beforeEach(() => {
    get.mockReset();
  });

  it('claims no total while the report is loading', () => {
    get.mockReturnValue(new Promise(() => {}));

    render(<CostPage />);
    expect(screen.getByText('Total: loading…')).toBeInTheDocument();
    expect(screen.queryByText(/units$/)).not.toBeInTheDocument();
  });

  it('says the total is unavailable after the report failed', async () => {
    get.mockRejectedValue(new Error('API 500: ledger down'));

    render(<CostPage />);
    expect(await screen.findByText('Total unavailable')).toBeInTheDocument();
    expect(screen.queryByText(/units$/)).not.toBeInTheDocument();
  });

  it('shows the numbers once the report has answered, over a named table', async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/containers' ? [] : [{ key: ['m'], units: 12, cost: 3, events: 1 }]),
    );

    render(<CostPage />);
    expect(await screen.findByText('3.00 · 12 units')).toBeInTheDocument();
    expect(screen.getByRole('table', { name: 'Spend per model' })).toBeInTheDocument();
  });

  it('says the containers could not be loaded, and retries them', async () => {
    let fail = true;
    get.mockImplementation((path: string) => {
      if (path !== '/containers') return Promise.resolve([]);
      return fail
        ? Promise.reject(new Error('tenancy down'))
        : Promise.resolve([{ id: 'p1', kind: 'project', name: 'Alpha' }]);
    });

    render(<CostPage />);
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not load containers:');

    fail = false;
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByRole('option', { name: 'project: Alpha' })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });
});
