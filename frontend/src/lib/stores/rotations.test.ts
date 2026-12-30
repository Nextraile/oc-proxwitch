import { get, writable } from 'svelte/store';
import { describe, expect, test, vi } from 'vitest';
import type { RotationDocument, RotationListDocument } from '../api/client';
import type { ServerEvent } from '../sse/events';
import { createRotationsStore } from './rotations';

const rotationListDocument: RotationListDocument = {
  data: [
    {
      id: 'rotation-1',
      type: 'rotations',
      attributes: {
        trigger: 'manual',
        status: 'succeeded',
        attempts: 2,
        'active-ip-before': '203.0.113.1',
        'active-ip-after': '203.0.113.2',
        'started-at': '2025-01-01T12:00:00Z',
        'completed-at': '2025-01-01T12:00:02Z',
        note: 'swap',
        error: null,
      },
    },
  ],
  links: { self: '/api/v1/rotations' },
  meta: { total: 1 },
};

const pendingRotation: RotationDocument = {
  data: {
    id: 'rotation-2',
    type: 'rotations',
    attributes: {
      trigger: 'manual',
      status: 'pending',
      attempts: 0,
      'started-at': '2025-01-01T12:05:00Z',
    },
  },
};

describe('rotations store', () => {
  test('refresh maps rotations and reports loading/error state', async () => {
    let resolveList!: (document: RotationListDocument) => void;
    const listRotations = vi.fn(
      () =>
        new Promise<RotationListDocument>((resolve) => {
          resolveList = resolve;
        }),
    );
    const store = createRotationsStore({
      api: { listRotations, createRotation: vi.fn() },
      events: writable<ServerEvent | null>(null),
    });

    const pending = store.refresh();
    expect(get(store).loading).toBe(true);
    resolveList(rotationListDocument);
    await pending;

    expect(get(store).loading).toBe(false);
    expect(get(store).error).toBeNull();
    expect(get(store).items).toEqual([
      {
        id: 'rotation-1',
        trigger: 'manual',
        status: 'succeeded',
        attempts: 2,
        activeIpBefore: '203.0.113.1',
        activeIpAfter: '203.0.113.2',
        startedAt: '2025-01-01T12:00:00Z',
        completedAt: '2025-01-01T12:00:02Z',
        note: 'swap',
        error: null,
      },
    ]);

    listRotations.mockRejectedValueOnce(new Error('rotation list failed'));
    await store.refresh();
    expect(get(store).loading).toBe(false);
    expect(get(store).error).toBe('rotation list failed');
    store.destroy();
  });

  test('SSE rotation events update the list', () => {
    const eventStore = writable<ServerEvent | null>(null);
    const store = createRotationsStore({
      api: { listRotations: vi.fn(), createRotation: vi.fn() },
      events: eventStore,
    });

    eventStore.set({
      name: 'rotation.started',
      data: { id: 'rotation-3', trigger: 'reactive', 'started-at': '2025-01-01T12:10:00Z' },
    });
    expect(get(store).items[0]).toMatchObject({
      id: 'rotation-3',
      trigger: 'reactive',
      status: 'pending',
      attempts: 0,
    });

    eventStore.set({
      name: 'rotation.attempt',
      data: { id: 'rotation-3', attempt: 2, outcome: 'burned', candidate: '203.0.113.9' },
    });
    expect(get(store).items[0]).toMatchObject({ status: 'searching', attempts: 2 });

    eventStore.set({
      name: 'rotation.succeeded',
      data: { id: 'rotation-3', 'new-ip': '203.0.113.10', attempts: 3 },
    });
    expect(get(store).items[0]).toMatchObject({
      status: 'succeeded',
      attempts: 3,
      activeIpAfter: '203.0.113.10',
    });

    eventStore.set({
      name: 'rotation.started',
      data: { id: 'rotation-4', trigger: 'manual', 'started-at': '2025-01-01T12:11:00Z' },
    });
    eventStore.set({
      name: 'rotation.failed',
      data: { id: 'rotation-4', attempts: 2, reason: 'no valid candidate' },
    });
    const failed = get(store).items.find((item) => item.id === 'rotation-4');
    expect(failed).toMatchObject({
      status: 'failed',
      attempts: 2,
      error: { code: null, message: 'no valid candidate' },
    });

    eventStore.set({ name: 'ip.activated', data: { ip: '203.0.113.99' } });
    expect(get(store).items).toHaveLength(2);

    store.destroy();
    eventStore.set({
      name: 'rotation.started',
      data: { id: 'rotation-5', trigger: 'manual', 'started-at': '2025-01-01T12:12:00Z' },
    });
    expect(get(store).items).toHaveLength(2);
  });

  test('createRotation calls API and adds pending rotation', async () => {
    const createRotation = vi.fn(async () => pendingRotation);
    const store = createRotationsStore({
      api: { listRotations: vi.fn(), createRotation },
      events: writable<ServerEvent | null>(null),
    });

    await store.createRotation({ burnCurrent: true, note: 'swap now' });

    expect(createRotation).toHaveBeenCalledWith({ burnCurrent: true, note: 'swap now' });
    expect(get(store).loading).toBe(false);
    expect(get(store).items[0]).toMatchObject({
      id: 'rotation-2',
      status: 'pending',
      trigger: 'manual',
    });
    store.destroy();
  });

  test('createRotation records error state on failure', async () => {
    const createRotation = vi.fn(async () => {
      throw new Error('rotation conflict');
    });
    const store = createRotationsStore({
      api: { listRotations: vi.fn(), createRotation },
      events: writable<ServerEvent | null>(null),
    });

    await store.rotateNow();

    expect(get(store).loading).toBe(false);
    expect(get(store).error).toBe('rotation conflict');
    expect(get(store).items).toEqual([]);
    store.destroy();
  });
});
