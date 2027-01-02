import { render, screen } from '@testing-library/svelte';
import { get } from 'svelte/store';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import Page from './+page.svelte';
import { defaultEventStream, type EventStreamOptions } from '../lib/sse/events';
import { burnedIPs } from '../lib/stores/burn';
import { diagnostics } from '../lib/stores/diagnostics';
import { rotations } from '../lib/stores/rotations';
import { status } from '../lib/stores/status';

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
}

function mockDiagnostics() {
  vi.spyOn(diagnostics, 'start').mockImplementation(() => undefined);
  vi.spyOn(diagnostics, 'stop').mockImplementation(() => undefined);
  return vi.spyOn(diagnostics, 'refresh').mockResolvedValue(undefined);
}

beforeEach(() => resetStores());
afterEach(() => {
  vi.restoreAllMocks();
  resetStores();
});

describe('dashboard page', () => {
  test('renders all blocks in order and refreshes on mount', async () => {
    const refreshStatus = vi.spyOn(status, 'refresh').mockResolvedValue(undefined);
    const refreshBurns = vi.spyOn(burnedIPs, 'refresh').mockResolvedValue(undefined);
    const refreshRotations = vi.spyOn(rotations, 'refresh').mockResolvedValue(undefined);
    const refreshDiagnostics = mockDiagnostics();
    const disconnect = vi.fn();
    const connect = vi.spyOn(defaultEventStream, 'connect').mockReturnValue(disconnect);

    render(Page);
    await Promise.resolve();

    expect(screen.getByRole('heading', { name: 'IP Rotator' })).toBeInTheDocument();
    const statusHeading = screen.getByRole('heading', { name: 'Gateway status' });
    const burnHeading = screen.getByRole('heading', { name: 'Burned IPs' });
    const rotationHeading = screen.getByRole('heading', { name: 'Recent rotations' });
    const diagnosticsHeading = screen.getByRole('heading', { name: 'Diagnostics' });
    expect(statusHeading.compareDocumentPosition(burnHeading)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(burnHeading.compareDocumentPosition(rotationHeading)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(rotationHeading.compareDocumentPosition(diagnosticsHeading)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(screen.getByText('No active IP yet')).toBeInTheDocument();
    expect(screen.getByText('No burned IPs')).toBeInTheDocument();
    expect(screen.getByText('No rotations yet')).toBeInTheDocument();
    expect(refreshStatus).toHaveBeenCalledTimes(1);
    expect(refreshBurns).toHaveBeenCalledTimes(1);
    expect(refreshRotations).toHaveBeenCalledTimes(1);
    expect(refreshDiagnostics).toHaveBeenCalledTimes(1);
    expect(connect).toHaveBeenCalledTimes(1);
  });

  test('refetches stores on SSE reconnect and disconnects on unmount', async () => {
    const refreshStatus = vi.spyOn(status, 'refresh').mockResolvedValue(undefined);
    const refreshBurns = vi.spyOn(burnedIPs, 'refresh').mockResolvedValue(undefined);
    const refreshRotations = vi.spyOn(rotations, 'refresh').mockResolvedValue(undefined);
    const refreshDiagnostics = mockDiagnostics();
    let options: EventStreamOptions | undefined;
    const disconnect = vi.fn();
    vi.spyOn(defaultEventStream, 'connect').mockImplementation((connectOptions) => {
      options = connectOptions;
      return disconnect;
    });
    const { unmount } = render(Page);
    await Promise.resolve();
    expect(refreshStatus).toHaveBeenCalledTimes(1);
    expect(options?.onReconnect).toBeTypeOf('function');
    options?.onReconnect?.();
    await Promise.resolve();
    expect(refreshStatus).toHaveBeenCalledTimes(2);
    expect(refreshBurns).toHaveBeenCalledTimes(2);
    expect(refreshRotations).toHaveBeenCalledTimes(2);
    expect(refreshDiagnostics).toHaveBeenCalledTimes(2);
    unmount();
    expect(disconnect).toHaveBeenCalledTimes(1);
  });

  test('shows a graceful backend unavailable message', async () => {
    vi.spyOn(status, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(burnedIPs, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(rotations, 'refresh').mockResolvedValue(undefined);
    mockDiagnostics();
    vi.spyOn(defaultEventStream, 'connect').mockReturnValue(() => undefined);
    status.update((state) => ({ ...state, error: 'Failed to fetch' }));
    render(Page);
    const alerts = screen.getAllByRole('alert');
    expect(alerts.some((alert) => alert.textContent?.includes('Backend unavailable'))).toBe(true);
  });

  test('leaves existing store state intact during initial render', async () => {
    vi.spyOn(status, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(burnedIPs, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(rotations, 'refresh').mockResolvedValue(undefined);
    mockDiagnostics();
    vi.spyOn(defaultEventStream, 'connect').mockReturnValue(() => undefined);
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
});
