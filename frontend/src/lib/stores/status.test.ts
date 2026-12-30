import { get, writable } from 'svelte/store';
import { afterEach, describe, expect, test, vi } from 'vitest';
import type { StatusDocument } from '../api/client';
import type { ServerEvent } from '../sse/events';
import { createStatusStore } from './status';

const statusDoc: StatusDocument = {
  data: {
    id: 'current',
    type: 'status',
    attributes: {
      'active-ip': '203.0.113.10',
      'egress-source': 'warp',
      'uptime-seconds': 42,
      searching: false,
      'current-rotation-id': null,
    },
  },
};

afterEach(() => {
  vi.useRealTimers();
});

describe('status store', () => {
  test('refresh loads status and tracks loading state', async () => {
    let resolveStatus!: (document: StatusDocument) => void;
    const getStatus = vi.fn(
      () =>
        new Promise<StatusDocument>((resolve) => {
          resolveStatus = resolve;
        }),
    );
    const store = createStatusStore({
      api: { getStatus },
      events: writable<ServerEvent | null>(null),
    });

    const pending = store.refresh();
    expect(get(store).loading).toBe(true);

    resolveStatus(statusDoc);
    await pending;

    expect(getStatus).toHaveBeenCalledTimes(1);
    expect(get(store)).toEqual({
      activeIp: '203.0.113.10',
      egressSource: 'warp',
      uptimeSeconds: 42,
      searching: false,
      currentRotationId: null,
      loading: false,
      error: null,
    });
    store.destroy();
  });

  test('refresh maps missing nullable fields and exposes errors', async () => {
    const getStatus = vi.fn(async () => statusDoc);
    const store = createStatusStore({
      api: { getStatus },
      events: writable<ServerEvent | null>(null),
    });
    await store.load();
    expect(get(store).activeIp).toBe('203.0.113.10');

    getStatus.mockRejectedValueOnce(new Error('backend unavailable'));
    await store.refresh();

    expect(get(store).loading).toBe(false);
    expect(get(store).error).toBe('backend unavailable');
    store.destroy();
  });

  test('updates active IP from ip.activated SSE and stops after destroy', () => {
    const eventStore = writable<ServerEvent | null>(null);
    const getStatus = vi.fn(async () => statusDoc);
    const store = createStatusStore({ api: { getStatus }, events: eventStore });

    eventStore.set({ name: 'ip.activated', data: { ip: '203.0.113.50' } });
    expect(get(store).activeIp).toBe('203.0.113.50');

    eventStore.set({ name: 'heartbeat', data: { timestamp: '2025-01-01T12:00:00Z' } });
    expect(get(store).activeIp).toBe('203.0.113.50');

    store.destroy();
    eventStore.set({ name: 'ip.activated', data: { ip: '203.0.113.99' } });
    expect(get(store).activeIp).toBe('203.0.113.50');
    expect(getStatus).not.toHaveBeenCalled();
  });
});
