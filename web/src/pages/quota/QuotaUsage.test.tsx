import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { APIError } from '@/api/client';
import { QuotaUsage } from './QuotaUsage';

const twins = [{ id: 'twin-1', name: 'Ann' }];

describe('QuotaUsage', () => {
  // A block body: an arrow that returns the mock would hand vitest a
  // function, which it runs as teardown, calling get() after each test.
  beforeEach(() => {
    get.mockReset();
  });

  it('asks for a twin before it shows anything', async () => {
    get.mockResolvedValue(twins);

    render(<QuotaUsage />);
    await waitFor(() => expect(screen.getByRole('option', { name: 'Ann' })).toBeInTheDocument());
    expect(screen.getByText(/Pick a twin/)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('says it is loading twins, then where to create the first one', async () => {
    get.mockResolvedValue([]);

    render(<QuotaUsage />);
    expect(screen.getByRole('status')).toHaveTextContent('Loading twins…');
    expect(await screen.findByText(/No twins yet/)).toHaveTextContent(
      'No twins yet. Create one on the Twins page, or run krk twin create --name "Platform team".',
    );
    expect(screen.queryByText(/Pick a twin/)).not.toBeInTheDocument();
  });

  it('gives the usage bar a name and a value', async () => {
    const tier = { limit: 100, remaining: 25, used: 0.75, reset_at: '', allowed: true };
    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/twins' ? twins : { twin_id: 'twin-1', tiers: { adapter: tier } },
      ),
    );

    render(<QuotaUsage />);
    await screen.findByRole('option', { name: 'Ann' });
    fireEvent.change(screen.getByRole('combobox', { name: 'Twin' }), {
      target: { value: 'twin-1' },
    });

    const bar = await screen.findByRole('progressbar', { name: 'adapter used' });
    expect(bar).toHaveAttribute('aria-valuenow', '75');
    expect(bar).toHaveAttribute('aria-valuemin', '0');
    expect(bar).toHaveAttribute('aria-valuemax', '100');
  });

  it('says when the twins cannot be read, and retries', async () => {
    get.mockRejectedValue(new APIError(403, '{"message":"twin:read is not granted"}'));

    render(<QuotaUsage />);
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not load twins: twin:read is not granted',
    );
    expect(screen.queryByText(/Pick a twin/)).not.toBeInTheDocument();

    get.mockResolvedValue(twins);
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByRole('option', { name: 'Ann' })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it("labels the table of a twin's tiers", async () => {
    get.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/twins'
          ? twins
          : {
              twin_id: 'twin-1',
              tiers: {
                'llm-tokens': {
                  limit: 1_000_000,
                  remaining: 250_000,
                  used: 0.75,
                  reset_at: '2026-11-09T00:00:00Z',
                  allowed: true,
                },
              },
            },
      ),
    );

    render(<QuotaUsage />);
    await waitFor(() => expect(screen.getByRole('option', { name: 'Ann' })).toBeInTheDocument());
    fireEvent.change(screen.getByRole('combobox', { name: 'Twin' }), {
      target: { value: 'twin-1' },
    });

    await waitFor(() =>
      expect(screen.getByRole('table', { name: 'Usage by tier' })).toBeInTheDocument(),
    );
    expect(screen.getByText('250,000')).toBeInTheDocument();
  });

  it('offers a retry when usage cannot be read', async () => {
    get.mockImplementation((path: string) =>
      path === '/twins'
        ? Promise.resolve(twins)
        : Promise.reject(new APIError(500, '{"message":"quota store unavailable"}')),
    );

    render(<QuotaUsage />);
    await waitFor(() => expect(screen.getByRole('option', { name: 'Ann' })).toBeInTheDocument());
    fireEvent.change(screen.getByRole('combobox', { name: 'Twin' }), {
      target: { value: 'twin-1' },
    });
    await screen.findByText('quota store unavailable');

    get.mockImplementation((path: string) =>
      Promise.resolve(path === '/twins' ? twins : { twin_id: 'twin-1', tiers: {} }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));

    expect(await screen.findByText(/No tiers are counted for this twin yet\. Limits lists the tiers/)).toBeInTheDocument();
  });

  it('announces a failure to read usage', async () => {
    get.mockImplementation((path: string) =>
      path === '/twins'
        ? Promise.resolve(twins)
        : Promise.reject(new APIError(500, '{"message":"quota store unavailable"}')),
    );

    render(<QuotaUsage />);
    await waitFor(() => expect(screen.getByRole('option', { name: 'Ann' })).toBeInTheDocument());
    fireEvent.change(screen.getByRole('combobox', { name: 'Twin' }), {
      target: { value: 'twin-1' },
    });

    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent('quota store unavailable'),
    );
  });
});
