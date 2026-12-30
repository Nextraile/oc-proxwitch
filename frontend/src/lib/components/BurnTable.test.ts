import { fireEvent, render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { burnedIPs, type BurnItem } from '../stores/burn';
import BurnTable from './BurnTable.svelte';

const timeoutItem: BurnItem = {
  ip: '203.0.113.10',
  reason: 'timeout',
  burnedAt: '2025-01-01T12:00:00Z',
  expiresAt: '2025-01-01T12:00:02Z',
  remainingTtlSeconds: 2,
};

function resetStore() {
  burnedIPs.set({ items: [], loading: false, error: null });
}

beforeEach(() => resetStore());
afterEach(() => {
  vi.restoreAllMocks();
  resetStore();
});

describe('BurnTable', () => {
  test('renders the empty state and disables purge all', () => {
    render(BurnTable);

    expect(screen.getByRole('heading', { name: 'Burned IPs' })).toBeInTheDocument();
    expect(screen.getByText('No burned IPs')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Purge all' })).toBeDisabled();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  test('renders rows and updates the visible TTL countdown', async () => {
    burnedIPs.set({ items: [timeoutItem], loading: false, error: null });
    render(BurnTable);

    expect(
      screen.getByRole('table', { name: 'Burned IP entries and remaining TTL' }),
    ).toBeInTheDocument();
    expect(screen.getByText('203.0.113.10')).toBeInTheDocument();
    expect(screen.getByText('timeout')).toBeInTheDocument();
    expect(screen.getByText('2s')).toBeInTheDocument();

    burnedIPs.set({
      items: [{ ...timeoutItem, remainingTtlSeconds: 1 }],
      loading: false,
      error: null,
    });
    await tick();
    expect(screen.getByText('1s')).toBeInTheDocument();
  });

  test('purge row and purge all call store actions', async () => {
    const purge = vi.spyOn(burnedIPs, 'purge').mockResolvedValue(undefined);
    const purgeAll = vi.spyOn(burnedIPs, 'purgeAll').mockResolvedValue(undefined);
    burnedIPs.set({ items: [timeoutItem], loading: false, error: null });
    render(BurnTable);

    await fireEvent.click(screen.getByRole('button', { name: 'Purge 203.0.113.10' }));
    await fireEvent.click(screen.getByRole('button', { name: 'Purge all' }));

    expect(purge).toHaveBeenCalledWith('203.0.113.10');
    expect(purgeAll).toHaveBeenCalledTimes(1);
  });

  test('disables actions while loading and shows errors', () => {
    burnedIPs.set({ items: [timeoutItem], loading: true, error: 'burn list failed' });
    render(BurnTable);

    expect(screen.getByRole('button', { name: 'Purge 203.0.113.10' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Purge all' })).toBeDisabled();
    expect(screen.getByRole('alert')).toHaveTextContent('burn list failed');
  });

  test('shows loading state before first load finishes', () => {
    burnedIPs.set({ items: [], loading: true, error: null });
    render(BurnTable);

    expect(screen.getByRole('status')).toHaveTextContent('Loading burned IPs');
  });
});
