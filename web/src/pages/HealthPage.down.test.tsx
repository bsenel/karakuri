import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const { get } = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('@/api/client', async () => {
  const actual = await vi.importActual<typeof import('@/api/client')>('@/api/client');
  return { ...actual, api: { get, post: vi.fn(), put: vi.fn(), del: vi.fn() } };
});

import { HealthPage } from './HealthPage';

describe('HealthPage with a provider down', () => {
  // Braces matter: vitest runs a function returned from beforeEach as cleanup.
  beforeEach(() => {
    get.mockReset();
  });

  it('says which providers are down and what to check', async () => {
    get.mockResolvedValue({
      status: 'ok', adapters: [], providers: { claude: true, gemini: false, cursor: false },
    });

    render(<HealthPage />);
    expect(await screen.findByText(/^Down: gemini\./)).toHaveTextContent('no API key or command-line tool');
    expect(screen.getByText(/^Always down here: cursor\./)).toHaveTextContent('CLI agents');
  });

  it('adds nothing when every provider is up', async () => {
    get.mockResolvedValue({ status: 'ok', adapters: [], providers: { claude: true } });

    render(<HealthPage />);
    expect(await screen.findByText('claude: up')).toBeInTheDocument();
    expect(screen.queryByText(/Down:|Always down/)).not.toBeInTheDocument();
  });
});
