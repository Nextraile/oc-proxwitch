import { get, writable } from 'svelte/store';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { BurnedIPListDocument } from '../api/client';
import type { ServerEvent } from '../sse/events';
import { createBurnStore } from './burn';

function burnDocument(): BurnedIPListDocument {
  return {
    data: [
      {
        id: '203.0.113.10',
        type: 'burned-ip',
        attributes: {
          reason: 'timeout',
          'burned-at': '2025-01-01T12:00:00Z',
          'expires-at': '2025-01-01T12:00:02Z',
          'remaining-ttl-seconds': 2,
        },
      },
      {
        id: '203.0.113.20',
        type: 'burned-ip',
        attributes: {
          reason: 'manual',
          'burned-at': '2025-01-01T12:00:00Z',
          'expires-at': '2025-01-01T12:00:10Z',
          'remaining-ttl-seconds': 10,
        },
      },
    ],
    links: { self: '/api/v1/burned-ips' },
    meta: { total: 2 },
  };
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2025-01-01T12:00:00Z'));
});

afterEach(() => {
  vi.useRealTimers();
});

describe('burn store', () => {
  test('refresh derives remaining TTL and ticker decrements until expiry', async () => {
    const listBurnedIPs = vi.fn(async () => burnDocument());
    const store = createBurnStore({
      api: { listBurnedIPs, purgeBurnedIP: vi.fn(), purgeBurnedIPs: vi.fn() },
      events: writable<ServerEvent | null>(null),
    });

    await store.refresh();
    expect(listBurnedIPs).toHaveBeenCalledTimes(1);
    expect(get(store).items.map((item) => [item.ip, item.remainingTtlSeconds])).toEqual([
      ['203.0.113.10', 2],
      ['203.0.113.20', 10],
    ]);
    expect(get(store).loading).toBe(false);

    vi.advanceTimersByTime(1000);
    expect(get(store).items.map((item) => [item.ip, item.remainingTtlSeconds])).toEqual([
      ['203.0.113.10', 1],
      ['203.0.113.20', 9],
    ]);

    vi.advanceTimersByTime(1000);
    expect(get(store).items.map((item) => [item.ip, item.remainingTtlSeconds])).toEqual([
      ['203.0.113.20', 8],
    ]);

    vi.advanceTimersByTime(8000);
    expect(get(store).items).toEqual([]);
    expect(vi.getTimerCount()).toBe(0);
    store.destroy();
  });

  test('refresh reports loading and error state', async () => {
    let rejectList!: (error: Error) => void;
    const listBurnedIPs = vi.fn(
      () =>
        new Promise<BurnedIPListDocument>((_, reject) => {
          rejectList = reject;
        }),
    );
    const store = createBurnStore({
      api: { listBurnedIPs, purgeBurnedIP: vi.fn(), purgeBurnedIPs: vi.fn() },
      events: writable<ServerEvent | null>(null),
    });

    const pending = store.refresh();
    expect(get(store).loading).toBe(true);
    rejectList(new Error('burn list failed'));
    await pending;

    expect(get(store).loading).toBe(false);
    expect(get(store).error).toBe('burn list failed');
    store.destroy();
  });

  test('SSE ip.burned adds entry and ip.purged removes by IP, reason, or all', () => {
    const eventStore = writable<ServerEvent | null>(null);
    const store = createBurnStore({
      api: {
        listBurnedIPs: vi.fn(),
        purgeBurnedIP: vi.fn(),
        purgeBurnedIPs: vi.fn(),
      },
      events: eventStore,
    });

    eventStore.set({
      name: 'ip.burned',
      data: {
        ip: '203.0.113.30',
        reason: 'timeout',
        'expires-at': '2025-01-01T12:00:03Z',
      },
    });
    eventStore.set({
      name: 'ip.burned',
      data: {
        ip: '203.0.113.40',
        reason: 'manual',
        'expires-at': '2025-01-01T12:00:05Z',
      },
    });
    expect(get(store).items.map((item) => [item.ip, item.remainingTtlSeconds])).toEqual([
      ['203.0.113.40', 5],
      ['203.0.113.30', 3],
    ]);

    eventStore.set({ name: 'ip.purged', data: { ip: '203.0.113.40', source: 'manual' } });
    expect(get(store).items.map((item) => item.ip)).toEqual(['203.0.113.30']);

    eventStore.set({
      name: 'ip.burned',
      data: {
        ip: '203.0.113.50',
        reason: 'timeout',
        'expires-at': '2025-01-01T12:00:04Z',
      },
    });
    eventStore.set({ name: 'ip.purged', data: { reason: 'timeout', source: 'ttl' } });
    expect(get(store).items).toEqual([]);

    eventStore.set({
      name: 'ip.burned',
      data: {
        ip: '203.0.113.60',
        reason: 'manual',
        'expires-at': '2025-01-01T12:00:04Z',
      },
    });
    eventStore.set({ name: 'ip.purged', data: { source: 'manual' } });
    expect(get(store).items).toEqual([]);
    store.destroy();
  });

  test('purge and purgeAll call API and update items', async () => {
    const listBurnedIPs = vi.fn(async () => burnDocument());
    const purgeBurnedIP = vi.fn(async () => undefined);
    const purgeBurnedIPs = vi.fn(async () => undefined);
    const store = createBurnStore({
      api: { listBurnedIPs, purgeBurnedIP, purgeBurnedIPs },
      events: writable<ServerEvent | null>(null),
    });
    await store.refresh();

    await store.purge('203.0.113.10');
    expect(purgeBurnedIP).toHaveBeenCalledWith('203.0.113.10');
    expect(get(store).items.map((item) => item.ip)).toEqual(['203.0.113.20']);

    await store.purgeAll('manual');
    expect(purgeBurnedIPs).toHaveBeenCalledWith({ 'filter[reason]': 'manual' });
    expect(get(store).items).toEqual([]);
    store.destroy();
  });

  test('purge failure keeps item and records error', async () => {
    const listBurnedIPs = vi.fn(async () => burnDocument());
    const purgeBurnedIP = vi.fn(async () => {
      throw new Error('purge failed');
    });
    const store = createBurnStore({
      api: { listBurnedIPs, purgeBurnedIP, purgeBurnedIPs: vi.fn() },
      events: writable<ServerEvent | null>(null),
    });
    await store.refresh();

    await store.purge('203.0.113.10');

    expect(get(store).items).toHaveLength(2);
    expect(get(store).loading).toBe(false);
    expect(get(store).error).toBe('purge failed');
    store.destroy();
  });

  test('background refresh preserves data on failure and discards event-stale snapshots', async () => {
    const eventStore = writable<ServerEvent | null>(null);
    let resolveSecond!: (document: BurnedIPListDocument) => void;
    const listBurnedIPs = vi
      .fn<() => Promise<BurnedIPListDocument>>()
      .mockResolvedValueOnce(burnDocument())
      .mockImplementationOnce(
        () =>
          new Promise<BurnedIPListDocument>((resolve) => {
            resolveSecond = resolve;
          }),
      );
    const store = createBurnStore({
      api: { listBurnedIPs, purgeBurnedIP: vi.fn(), purgeBurnedIPs: vi.fn() },
      events: eventStore,
    });
    await store.refresh();

    const pending = store.refresh({ background: true });
    expect(get(store).loading).toBe(false);
    expect(get(store).items).toHaveLength(2);

    eventStore.set({ name: 'ip.purged', data: { ip: '203.0.113.10', source: 'manual' } });
    resolveSecond(burnDocument());
    await pending;

    expect(get(store).items.map((item) => item.ip)).toEqual(['203.0.113.20']);
    expect(get(store).loading).toBe(false);

    listBurnedIPs.mockRejectedValueOnce(new Error('burn down'));
    await store.refresh({ background: true });
    expect(get(store).items.map((item) => item.ip)).toEqual(['203.0.113.20']);
    expect(get(store).loading).toBe(false);
    expect(get(store).error).toBe('burn down');
    store.destroy();
  });

  test('ignores superseded refresh responses and keeps the TTL ticker running', async () => {
    const resolvers: Array<(document: BurnedIPListDocument) => void> = [];
    const listBurnedIPs = vi.fn(
      () =>
        new Promise<BurnedIPListDocument>((resolve) => {
          resolvers.push(resolve);
        }),
    );
    const store = createBurnStore({
      api: { listBurnedIPs, purgeBurnedIP: vi.fn(), purgeBurnedIPs: vi.fn() },
      events: writable<ServerEvent | null>(null),
    });

    const first = store.refresh();
    const second = store.refresh();
    const newer = burnDocument();
    newer.data = newer.data.filter((entry) => entry.id === '203.0.113.20');
    resolvers[1](newer);
    await second;
    resolvers[0](burnDocument());
    await first;

    expect(get(store).items.map((item) => [item.ip, item.remainingTtlSeconds])).toEqual([
      ['203.0.113.20', 10],
    ]);
    vi.advanceTimersByTime(1000);
    expect(get(store).items.map((item) => [item.ip, item.remainingTtlSeconds])).toEqual([
      ['203.0.113.20', 9],
    ]);
    expect(vi.getTimerCount()).toBe(1);
    store.destroy();
  });
});
