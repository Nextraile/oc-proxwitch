import { render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get, type Writable } from 'svelte/store';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import Page from './+page.svelte';
import { defaultEventStream, streamError } from '../lib/sse/events';
import { burnedIPs } from '../lib/stores/burn';
import { diagnostics } from '../lib/stores/diagnostics';
import { rotations } from '../lib/stores/rotations';
import { status } from '../lib/stores/status';
import { dashboardSync } from '../lib/stores/sync';
import { usage } from '../lib/stores/usage';

function resetStores() {
  status.set({
    activeIp: null,
    egressSource: 'unknown',
    uptimeSeconds: 0,
    searching: false,
    currentRotationId: null,
    loading: false,
    error: null,
  });
  burnedIPs.set({ items: [], loading: false, error: null });
  rotations.set({ items: [], loading: false, error: null });
  diagnostics.set({
    hostIp: 'localhost',
    egressIp: null,
    egressSource: 'unknown',
    leaseAgeSeconds: 0,
    egressStatus: 'unknown',
    directEgress: false,
    tunnel: false,
    ready: false,
    readiness: 'unknown',
    searching: false,
    loading: false,
    error: null,
  });
  usage.set({
    windowSeconds: 0,
    generatedAt: null,
    today: { promptTokens: 0, completionTokens: 0, totalTokens: 0, requests: 0 },
    byModel: [],
    recent: { windowSeconds: 0, totalTokens: 0, requests: 0, tokensPerSecond: 0 },
    loading: false,
    error: null,
  });
}

function mockSync() {
  const cleanup = vi.fn();
  const start = vi.spyOn(dashboardSync, 'start').mockReturnValue(cleanup);
  return { cleanup, start };
}

beforeEach(() => resetStores());
afterEach(() => {
  vi.restoreAllMocks();
  resetStores();
});

describe('dashboard page', () => {
  test('renders all blocks in order and starts dashboard sync on mount', async () => {
    const { start } = mockSync();

    render(Page);
    await Promise.resolve();

    expect(screen.getByRole('heading', { name: 'IP Rotator' })).toBeInTheDocument();
    const statusHeading = screen.getByRole('heading', { name: 'Gateway status' });
    const burnHeading = screen.getByRole('heading', { name: 'Burned IPs' });
    const rotationHeading = screen.getByRole('heading', { name: 'Recent rotations' });
    const diagnosticsHeading = screen.getByRole('heading', { name: 'Diagnostics' });
    const usageHeading = screen.getByRole('heading', { name: 'Usage' });
    expect(statusHeading.compareDocumentPosition(burnHeading)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(burnHeading.compareDocumentPosition(rotationHeading)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(rotationHeading.compareDocumentPosition(diagnosticsHeading)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(diagnosticsHeading.compareDocumentPosition(usageHeading)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(screen.getByText('No active IP yet')).toBeInTheDocument();
    expect(screen.getByText('No burned IPs')).toBeInTheDocument();
    expect(screen.getByText('No rotations yet')).toBeInTheDocument();
    expect(screen.getByText('No token usage yet')).toBeInTheDocument();
    expect(start).toHaveBeenCalledTimes(1);
  });

  test('stops dashboard sync on unmount', () => {
    const { cleanup } = mockSync();
    const { unmount } = render(Page);

    unmount();
    expect(cleanup).toHaveBeenCalledTimes(1);
  });

  test('shows a graceful backend unavailable message', async () => {
    mockSync();
    status.update((state) => ({ ...state, error: 'Failed to fetch' }));
    render(Page);
    const alerts = screen.getAllByRole('alert');
    expect(alerts.some((alert) => alert.textContent?.includes('Backend unavailable'))).toBe(true);
  });

  test('leaves existing store state intact during initial render', async () => {
    mockSync();
    status.update((state) => ({
      ...state,
      activeIp: '203.0.113.10',
      egressSource: 'manual',
      uptimeSeconds: 15,
    }));
    render(Page);
    expect(screen.getByText('203.0.113.10')).toBeInTheDocument();
    expect(screen.getByText('manual')).toBeInTheDocument();
    expect(screen.getByText('15s')).toBeInTheDocument();
    expect(get(status).activeIp).toBe('203.0.113.10');
  });

  test('renders stream errors visibly while preserving dashboard panels', async () => {
    vi.spyOn(status, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(burnedIPs, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(rotations, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(diagnostics, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(diagnostics, 'start').mockImplementation(() => undefined);
    vi.spyOn(diagnostics, 'stop').mockImplementation(() => undefined);
    vi.spyOn(usage, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(usage, 'start').mockImplementation(() => undefined);
    vi.spyOn(usage, 'stop').mockImplementation(() => undefined);
    vi.spyOn(usage, 'cancel').mockImplementation(() => undefined);
    vi.spyOn(defaultEventStream, 'connect').mockReturnValue(() => undefined);
    const errorStore = streamError as unknown as Writable<string | null>;
    errorStore.set(null);

    const { unmount } = render(Page);
    errorStore.set('stream lost');
    await tick();

    expect(screen.getByRole('heading', { name: 'IP Rotator' })).toBeInTheDocument();
    expect(screen.getByText('No active IP yet')).toBeInTheDocument();
    expect(screen.getByText('No burned IPs')).toBeInTheDocument();
    expect(screen.getByText('No rotations yet')).toBeInTheDocument();
    expect(screen.getByText('No token usage yet')).toBeInTheDocument();
    const alerts = screen.getAllByRole('alert');
    expect(
      alerts.some((alert) => alert.textContent?.includes('Live updates interrupted: stream lost')),
    ).toBe(true);

    unmount();
    errorStore.set(null);
  });
});
