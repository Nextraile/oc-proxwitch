import { get, writable } from 'svelte/store';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { ConnectionState, ServerEvent } from '../sse/events';
import { createDashboardSync, type DashboardSyncVisibility, type SyncStores } from './sync';

function makeStores(): SyncStores {
  return {
    status: { refresh: vi.fn(async () => {}) },
    burnedIPs: { refresh: vi.fn(async () => {}) },
    rotations: { refresh: vi.fn(async () => {}) },
    diagnostics: {
      refresh: vi.fn(async () => {}),
      start: vi.fn(),
      stop: vi.fn(),
    },
    usage: {
      refresh: vi.fn(async () => {}),
      start: vi.fn(),
      stop: vi.fn(),
      cancel: vi.fn(),
    },
  };
}

function makeVisibility(initialHidden = false) {
  let hidden = initialHidden;
  const listeners = new Set<() => void>();
  const adapter: DashboardSyncVisibility = {
    hidden: () => hidden,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
  return {
    adapter,
    setHidden(next: boolean) {
      hidden = next;
      for (const listener of listeners) {
        listener();
      }
    },
    listenerCount: () => listeners.size,
  };
}

function makeStream() {
  const events = writable<ServerEvent | null>(null);
  const connection = writable<ConnectionState>('idle');
  const error = writable<string | null>(null);
  const disconnects: Array<ReturnType<typeof vi.fn>> = [];
  let onReconnect: (() => void) | undefined;

  const connect = vi.fn((options?: { onReconnect?: () => void }) => {
    onReconnect = options?.onReconnect;
    connection.set('connecting');
    const disconnect = vi.fn(() => {
      connection.set('closed');
    });
    disconnects.push(disconnect);
    return disconnect;
  });
  const disconnect = vi.fn(() => {
    connection.set('closed');
  });

  return {
    events,
    connection,
    error,
    connect,
    disconnect,
    disconnects,
    getOnReconnect: () => onReconnect,
    setConnection: (state: ConnectionState) => connection.set(state),
    setError: (message: string | null) => error.set(message),
    emit: (event: ServerEvent) => events.set(event),
  };
}

function clearStoreMocks(stores: SyncStores): void {
  stores.status.refresh.mockClear();
  stores.burnedIPs.refresh.mockClear();
  stores.rotations.refresh.mockClear();
  stores.diagnostics.refresh.mockClear();
  stores.diagnostics.start.mockClear();
  stores.diagnostics.stop.mockClear();
  stores.usage.refresh.mockClear();
  stores.usage.start.mockClear();
  stores.usage.stop.mockClear();
  stores.usage.cancel.mockClear();
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2025-01-01T00:00:00Z'));
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('dashboard sync controller', () => {
  test('initial start refreshes all stores non-background and starts pollers', () => {
    const stores = makeStores();
    const stream = makeStream();
    const sync = createDashboardSync({
      stores,
      stream,
      visibility: makeVisibility().adapter,
    });

    const cleanup = sync.start();
    for (const refresh of [
      stores.status.refresh,
      stores.burnedIPs.refresh,
      stores.rotations.refresh,
      stores.diagnostics.refresh,
      stores.usage.refresh,
    ]) {
      expect(refresh).toHaveBeenCalledTimes(1);
      expect(refresh.mock.calls[0]).toEqual([]);
    }
    expect(stores.diagnostics.start).toHaveBeenCalledTimes(1);
    expect(stores.usage.start).toHaveBeenCalledTimes(1);
    expect(stream.connect).toHaveBeenCalledTimes(1);
    cleanup();
  });

  test('core cadence uses 15s while SSE open and 5s fallback otherwise', () => {
    const stores = makeStores();
    const stream = makeStream();
    const sync = createDashboardSync({
      stores,
      stream,
      visibility: makeVisibility().adapter,
    });
    const cleanup = sync.start();
    stream.setConnection('open');
    clearStoreMocks(stores);

    vi.advanceTimersByTime(5000);
    expect(stores.status.refresh).not.toHaveBeenCalled();

    vi.advanceTimersByTime(10000);
    expect(stores.status.refresh).toHaveBeenCalledTimes(1);
    expect(stores.status.refresh).toHaveBeenCalledWith({ background: true });
    expect(stores.burnedIPs.refresh).toHaveBeenCalledWith({ background: true });
    expect(stores.rotations.refresh).toHaveBeenCalledWith({ background: true });
    expect(stores.diagnostics.refresh).not.toHaveBeenCalled();
    expect(stores.usage.refresh).not.toHaveBeenCalled();

    stream.setConnection('reconnecting');
    clearStoreMocks(stores);
    vi.advanceTimersByTime(5000);
    expect(stores.status.refresh).toHaveBeenCalledWith({ background: true });
    cleanup();
  });

  test('SSE reconnect triggers full background resync', () => {
    const stores = makeStores();
    const stream = makeStream();
    const sync = createDashboardSync({
      stores,
      stream,
      visibility: makeVisibility().adapter,
    });
    const cleanup = sync.start();
    clearStoreMocks(stores);

    stream.getOnReconnect()?.();
    for (const refresh of [
      stores.status.refresh,
      stores.burnedIPs.refresh,
      stores.rotations.refresh,
      stores.diagnostics.refresh,
      stores.usage.refresh,
    ]) {
      expect(refresh).toHaveBeenCalledTimes(1);
      expect(refresh).toHaveBeenCalledWith({ background: true });
    }
    cleanup();
  });

  test('hidden pauses polling and cancels usage while keeping SSE open; visible resyncs and restarts', () => {
    const stores = makeStores();
    const stream = makeStream();
    const visibility = makeVisibility();
    const sync = createDashboardSync({
      stores,
      stream,
      visibility: visibility.adapter,
    });
    const cleanup = sync.start();
    stream.setConnection('open');
    clearStoreMocks(stores);

    visibility.setHidden(true);
    expect(stores.diagnostics.stop).toHaveBeenCalledTimes(1);
    expect(stores.usage.stop).toHaveBeenCalledTimes(1);
    expect(stores.usage.cancel).toHaveBeenCalledTimes(1);
    expect(stream.disconnects[0]).not.toHaveBeenCalled();
    expect(get(sync.syncState).paused).toBe(true);
    vi.advanceTimersByTime(15000);
    expect(stores.status.refresh).not.toHaveBeenCalled();

    visibility.setHidden(false);
    for (const refresh of [
      stores.status.refresh,
      stores.burnedIPs.refresh,
      stores.rotations.refresh,
      stores.diagnostics.refresh,
      stores.usage.refresh,
    ]) {
      expect(refresh).toHaveBeenCalledTimes(1);
      expect(refresh).toHaveBeenCalledWith({ background: true });
    }
    expect(stores.diagnostics.start).toHaveBeenCalledTimes(1);
    expect(stores.usage.start).toHaveBeenCalledTimes(1);
    expect(get(sync.syncState).paused).toBe(false);
    expect(stream.disconnects[0]).not.toHaveBeenCalled();

    clearStoreMocks(stores);
    vi.advanceTimersByTime(15000);
    expect(stores.status.refresh).toHaveBeenCalledWith({ background: true });
    cleanup();
  });

  test('heartbeat watchdog reconnects once and resyncs after 75s without activity', () => {
    const stores = makeStores();
    const stream = makeStream();
    const sync = createDashboardSync({
      stores,
      stream,
      visibility: makeVisibility().adapter,
    });
    const cleanup = sync.start();
    stream.setConnection('open');
    clearStoreMocks(stores);

    vi.advanceTimersByTime(80000);
    expect(stream.connect).toHaveBeenCalledTimes(1);
    expect(stores.status.refresh).toHaveBeenCalled();

    vi.advanceTimersByTime(15000);
    expect(stream.connect).toHaveBeenCalledTimes(2);
    expect(stream.disconnects[0]).toHaveBeenCalledTimes(1);
    expect(stores.status.refresh).toHaveBeenCalledWith({ background: true });
    expect(stores.diagnostics.refresh).toHaveBeenCalledWith({ background: true });
    expect(stores.usage.refresh).toHaveBeenCalledWith({ background: true });
    expect(get(sync.syncState).lastActivityAt).toBe(Date.parse('2025-01-01T00:01:30Z'));

    stream.setConnection('open');
    vi.advanceTimersByTime(15000);
    expect(stream.connect).toHaveBeenCalledTimes(2);
    cleanup();
  });

  test('visible with stale open heartbeat restarts stream and resyncs', () => {
    const stores = makeStores();
    const stream = makeStream();
    const visibility = makeVisibility();
    const sync = createDashboardSync({
      stores,
      stream,
      visibility: visibility.adapter,
    });
    const cleanup = sync.start();
    stream.setConnection('open');
    clearStoreMocks(stores);

    visibility.setHidden(true);
    vi.advanceTimersByTime(80000);
    visibility.setHidden(false);

    expect(stream.connect).toHaveBeenCalledTimes(2);
    expect(stream.disconnects[0]).toHaveBeenCalledTimes(1);
    expect(stores.status.refresh).toHaveBeenCalledWith({ background: true });
    expect(stores.usage.refresh).toHaveBeenCalledWith({ background: true });
    cleanup();
  });

  test('tracks connection and stream error state', () => {
    const stores = makeStores();
    const stream = makeStream();
    const sync = createDashboardSync({
      stores,
      stream,
      visibility: makeVisibility().adapter,
    });
    const cleanup = sync.start();

    stream.setConnection('reconnecting');
    expect(get(sync.syncState).connection).toBe('reconnecting');
    stream.setError('stream lost');
    expect(get(sync.syncState).streamError).toBe('stream lost');
    stream.setConnection('open');
    expect(get(sync.syncState)).toMatchObject({
      connection: 'open',
      streamError: 'stream lost',
      lastActivityAt: Date.parse('2025-01-01T00:00:00Z'),
      stale: false,
    });
    cleanup();
  });

  test('events update activity and stop clears timers, listeners, pollers, and stream', () => {
    const stores = makeStores();
    const stream = makeStream();
    const visibility = makeVisibility();
    const sync = createDashboardSync({
      stores,
      stream,
      visibility: visibility.adapter,
    });
    const cleanup = sync.start();
    stream.setConnection('open');
    vi.advanceTimersByTime(10000);
    stream.emit({ name: 'heartbeat', data: { timestamp: '2025-01-01T00:00:10Z' } });
    expect(get(sync.syncState).lastActivityAt).toBe(Date.parse('2025-01-01T00:00:10Z'));

    clearStoreMocks(stores);
    cleanup();
    expect(stores.diagnostics.stop).toHaveBeenCalledTimes(1);
    expect(stores.usage.stop).toHaveBeenCalledTimes(1);
    expect(stores.usage.cancel).toHaveBeenCalledTimes(1);
    expect(stream.disconnects[0]).toHaveBeenCalledTimes(1);
    expect(get(sync.syncState)).toMatchObject({
      paused: false,
      stale: false,
      lastActivityAt: null,
    });

    stream.emit({ name: 'heartbeat', data: { timestamp: '2025-01-01T00:00:12Z' } });
    visibility.setHidden(true);
    vi.advanceTimersByTime(20000);
    expect(stores.status.refresh).not.toHaveBeenCalled();
    expect(stores.diagnostics.stop).toHaveBeenCalledTimes(1);
    expect(visibility.listenerCount()).toBe(0);

    cleanup();
    expect(stores.diagnostics.stop).toHaveBeenCalledTimes(1);
    expect(stores.usage.cancel).toHaveBeenCalledTimes(1);
    expect(stream.disconnects[0]).toHaveBeenCalledTimes(1);
  });

  test('hidden at start skips foreground refresh and pollers until visible', () => {
    const stores = makeStores();
    const stream = makeStream();
    const visibility = makeVisibility(true);
    const sync = createDashboardSync({
      stores,
      stream,
      visibility: visibility.adapter,
    });
    const cleanup = sync.start();

    for (const refresh of [
      stores.status.refresh,
      stores.burnedIPs.refresh,
      stores.rotations.refresh,
      stores.diagnostics.refresh,
      stores.usage.refresh,
    ]) {
      expect(refresh).not.toHaveBeenCalled();
    }
    expect(stores.diagnostics.start).not.toHaveBeenCalled();
    expect(stores.usage.start).not.toHaveBeenCalled();
    expect(get(sync.syncState).paused).toBe(true);
    expect(stream.connect).toHaveBeenCalledTimes(1);
    expect(stream.disconnects[0]).not.toHaveBeenCalled();

    vi.advanceTimersByTime(15000);
    expect(stores.status.refresh).not.toHaveBeenCalled();

    visibility.setHidden(false);
    for (const refresh of [
      stores.status.refresh,
      stores.burnedIPs.refresh,
      stores.rotations.refresh,
      stores.diagnostics.refresh,
      stores.usage.refresh,
    ]) {
      expect(refresh).toHaveBeenCalledTimes(1);
      expect(refresh).toHaveBeenCalledWith({ background: true });
    }
    expect(stores.diagnostics.start).toHaveBeenCalledTimes(1);
    expect(stores.usage.start).toHaveBeenCalledTimes(1);
    expect(get(sync.syncState).paused).toBe(false);
    cleanup();
  });
});
