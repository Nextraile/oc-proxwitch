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

  test('handles rotation events for searching, currentRotationId, and activeIp', () => {
    const eventStore = writable<ServerEvent | null>(null);
    const store = createStatusStore({
      api: { getStatus: vi.fn(async () => statusDoc) },
      events: eventStore,
    });

    eventStore.set({
      name: 'rotation.started',
      data: { id: 'rotation-1', trigger: 'manual', 'started-at': '2025-01-01T12:00:00Z' },
    });
    expect(get(store)).toMatchObject({
      searching: true,
      currentRotationId: 'rotation-1',
      activeIp: null,
    });

    eventStore.set({
      name: 'rotation.attempt',
      data: { id: 'rotation-1', attempt: 2, outcome: 'burned', candidate: '203.0.113.5' },
    });
    expect(get(store)).toMatchObject({ searching: true, currentRotationId: 'rotation-1' });

    eventStore.set({
      name: 'rotation.succeeded',
      data: { id: 'rotation-1', 'new-ip': '203.0.113.77', attempts: 2 },
    });
    expect(get(store)).toMatchObject({
      searching: false,
      currentRotationId: null,
      activeIp: '203.0.113.77',
    });

    eventStore.set({
      name: 'rotation.started',
      data: { id: 'rotation-2', trigger: 'reactive', 'started-at': '2025-01-01T12:01:00Z' },
    });
    eventStore.set({
      name: 'rotation.failed',
      data: { id: 'rotation-2', attempts: 1, reason: 'no valid candidate' },
    });
    expect(get(store)).toMatchObject({
      searching: false,
      currentRotationId: null,
      activeIp: '203.0.113.77',
    });
    store.destroy();
  });

  test('terminal rotation events trigger background refresh with revision guards', async () => {
    const eventStore = writable<ServerEvent | null>(null);
    const resolvers: Array<(document: StatusDocument) => void> = [];
    const getStatus = vi.fn(
      () =>
        new Promise<StatusDocument>((resolve) => {
          resolvers.push(resolve);
        }),
    );
    const store = createStatusStore({ api: { getStatus }, events: eventStore });

    eventStore.set({
      name: 'rotation.succeeded',
      data: { id: 'rotation-1', 'new-ip': '203.0.113.77', attempts: 2 },
    });
    expect(get(store)).toMatchObject({
      searching: false,
      currentRotationId: null,
      activeIp: '203.0.113.77',
    });
    expect(getStatus).toHaveBeenCalledTimes(1);

    eventStore.set({
      name: 'rotation.started',
      data: { id: 'rotation-2', trigger: 'reactive', 'started-at': '2025-01-01T12:01:00Z' },
    });
    resolvers[0](statusDoc);
    for (let i = 0; i < 5; i += 1) {
      await Promise.resolve();
    }
    expect(get(store)).toMatchObject({
      searching: true,
      currentRotationId: 'rotation-2',
      activeIp: '203.0.113.77',
    });

    eventStore.set({
      name: 'rotation.failed',
      data: { id: 'rotation-2', attempts: 1, reason: 'no valid candidate' },
    });
    expect(getStatus).toHaveBeenCalledTimes(2);
    expect(get(store)).toMatchObject({ searching: false, currentRotationId: null });

    resolvers[1]({
      ...statusDoc,
      data: {
        ...statusDoc.data,
        attributes: {
          ...statusDoc.data.attributes,
          'active-ip': '203.0.113.90',
          'egress-source': 'manual',
          'uptime-seconds': 120,
        },
      },
    });
    for (let i = 0; i < 5; i += 1) {
      await Promise.resolve();
    }
    expect(get(store)).toMatchObject({
      activeIp: '203.0.113.90',
      egressSource: 'manual',
      uptimeSeconds: 120,
      searching: false,
      loading: false,
    });
    store.destroy();
  });

  test('background refresh keeps data, discards event-stale snapshots, and reports errors', async () => {
    const eventStore = writable<ServerEvent | null>(null);
    let resolveSecond!: (document: StatusDocument) => void;
    const getStatus = vi
      .fn<() => Promise<StatusDocument>>()
      .mockResolvedValueOnce(statusDoc)
      .mockImplementationOnce(
        () =>
          new Promise<StatusDocument>((resolve) => {
            resolveSecond = resolve;
          }),
      );
    const store = createStatusStore({ api: { getStatus }, events: eventStore });
    await store.refresh();

    const pending = store.refresh({ background: true });
    expect(get(store).loading).toBe(false);
    expect(get(store).activeIp).toBe('203.0.113.10');

    eventStore.set({
      name: 'rotation.started',
      data: { id: 'rotation-9', trigger: 'manual', 'started-at': '2025-01-01T12:00:00Z' },
    });
    resolveSecond(statusDoc);
    await pending;

    expect(get(store)).toMatchObject({
      searching: true,
      currentRotationId: 'rotation-9',
      activeIp: '203.0.113.10',
      loading: false,
    });

    getStatus.mockRejectedValueOnce(new Error('status down'));
    await store.refresh({ background: true });
    expect(get(store)).toMatchObject({
      searching: true,
      activeIp: '203.0.113.10',
      loading: false,
      error: 'status down',
    });
    store.destroy();
  });

  test('ignores superseded refresh responses', async () => {
    const resolvers: Array<(document: StatusDocument) => void> = [];
    const getStatus = vi.fn(
      () =>
        new Promise<StatusDocument>((resolve) => {
          resolvers.push(resolve);
        }),
    );
    const store = createStatusStore({
      api: { getStatus },
      events: writable<ServerEvent | null>(null),
    });

    const first = store.refresh();
    const second = store.refresh();
    resolvers[1]({
      ...statusDoc,
      data: {
        ...statusDoc.data,
        attributes: { ...statusDoc.data.attributes, 'active-ip': '203.0.113.88' },
      },
    });
    await second;
    resolvers[0](statusDoc);
    await first;

    expect(get(store).activeIp).toBe('203.0.113.88');
    expect(get(store).loading).toBe(false);
    store.destroy();
  });
});
