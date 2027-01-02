import { get, writable } from 'svelte/store';
import { afterEach, describe, expect, test, vi } from 'vitest';
import type { StatusDocument } from '../api/client';
import type { ServerEvent } from '../sse/events';
import { createDiagnosticsStore } from './diagnostics';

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

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

interface FetchOptions {
  egress?: { body: unknown; status?: number };
  ready?: { body: unknown; status?: number };
  failEgress?: boolean;
  failReady?: boolean;
}

function makeFetch(options: FetchOptions = {}) {
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input);
    if (url.endsWith('/health/egress')) {
      if (options.failEgress) {
        throw new Error('egress network failed');
      }
      const response = options.egress ?? {
        body: {
          status: 'ok',
          active_ip: '203.0.113.42',
          egress_source: 'warp',
          lease_age_seconds: 120,
          direct_egress: false,
        },
      };
      return jsonResponse(response.body, response.status ?? 200);
    }
    if (url.endsWith('/health/ready')) {
      if (options.failReady) {
        throw new Error('ready network failed');
      }
      const response = options.ready ?? {
        body: { status: 'ok', tunnel: true, direct_egress: false, egress_source: 'warp' },
      };
      return jsonResponse(response.body, response.status ?? 200);
    }
    throw new Error(`unexpected request ${url}`);
  });
}

async function flush(): Promise<void> {
  for (let i = 0; i < 10; i += 1) {
    await Promise.resolve();
  }
}

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('diagnostics store', () => {
  test('uses window.location.hostname for host IP and active_ip for egress IP', async () => {
    const fetchMock = makeFetch();
    const getStatus = vi.fn(async () => statusDoc);
    const store = createDiagnosticsStore({
      api: { getStatus },
      events: writable<ServerEvent | null>(null),
      fetch: fetchMock as unknown as typeof fetch,
    });

    await store.refresh();

    expect(fetchMock).toHaveBeenCalledWith('/health/egress', {
      headers: { Accept: 'application/json' },
    });
    expect(fetchMock).toHaveBeenCalledWith('/health/ready', {
      headers: { Accept: 'application/json' },
    });
    expect(getStatus).toHaveBeenCalledTimes(1);
    const state = get(store);
    expect(state.hostIp).toBe(window.location.hostname);
    expect(state.egressIp).toBe('203.0.113.42');
    expect(state.hostIp).not.toBe(state.egressIp);
    expect(state.egressSource).toBe('warp');
    expect(state.leaseAgeSeconds).toBe(120);
    expect(state.egressStatus).toBe('ok');
    expect(state.directEgress).toBe(false);
    expect(state.tunnel).toBe(true);
    expect(state.ready).toBe(true);
    expect(state.readiness).toBe('ok');
    expect(state.searching).toBe(false);
    expect(state.error).toBeNull();
    store.destroy();
  });

  test('maps injected hostname accessor, readiness, and searching', async () => {
    const searchingDoc: StatusDocument = {
      ...statusDoc,
      data: {
        ...statusDoc.data,
        attributes: { ...statusDoc.data.attributes, searching: true },
      },
    };
    const store = createDiagnosticsStore({
      api: { getStatus: vi.fn(async () => searchingDoc) },
      events: writable<ServerEvent | null>(null),
      fetch: makeFetch() as unknown as typeof fetch,
      getHostname: () => 'browser-host.test',
    });

    await store.refresh();

    const state = get(store);
    expect(state.hostIp).toBe('browser-host.test');
    expect(state.egressIp).toBe('203.0.113.42');
    expect(state.searching).toBe(true);
    store.destroy();
  });

  test('maps direct_egress and 503 degraded responses without errors', async () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const store = createDiagnosticsStore({
      api: { getStatus: vi.fn(async () => statusDoc) },
      events: writable<ServerEvent | null>(null),
      getHostname: () => 'host-a',
      fetch: makeFetch({
        egress: {
          status: 503,
          body: {
            status: 'degraded',
            active_ip: '198.51.100.7',
            egress_source: 'manual',
            lease_age_seconds: 5,
            direct_egress: true,
          },
        },
        ready: {
          status: 503,
          body: {
            status: 'degraded',
            tunnel: true,
            direct_egress: true,
            egress_source: 'manual',
          },
        },
      }) as unknown as typeof fetch,
    });

    await store.refresh();

    const state = get(store);
    expect(state.directEgress).toBe(true);
    expect(state.egressStatus).toBe('degraded');
    expect(state.readiness).toBe('degraded');
    expect(state.ready).toBe(false);
    expect(state.tunnel).toBe(true);
    expect(state.error).toBeNull();
    expect(consoleError).not.toHaveBeenCalled();
    store.destroy();
  });

  test('reports errors quietly when health or status requests fail', async () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const store = createDiagnosticsStore({
      api: { getStatus: vi.fn(async () => Promise.reject(new Error('status failed'))) },
      events: writable<ServerEvent | null>(null),
      fetch: makeFetch({ failEgress: true, failReady: true }) as unknown as typeof fetch,
    });

    await store.refresh();

    const state = get(store);
    expect(state.error).toBe('egress network failed');
    expect(state.loading).toBe(false);
    expect(state.egressStatus).toBe('unknown');
    expect(state.readiness).toBe('unknown');
    expect(state.ready).toBe(false);
    expect(consoleError).not.toHaveBeenCalled();
    store.destroy();
  });

  test('polls every 5s, refreshes on ip.activated, and cleans up', async () => {
    vi.useFakeTimers();
    const fetchMock = makeFetch();
    const getStatus = vi.fn(async () => statusDoc);
    const eventStore = writable<ServerEvent | null>(null);
    const store = createDiagnosticsStore({
      api: { getStatus },
      events: eventStore,
      fetch: fetchMock as unknown as typeof fetch,
    });

    store.start();
    vi.advanceTimersByTime(5000);
    await flush();
    expect(getStatus).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);

    vi.advanceTimersByTime(5000);
    await flush();
    expect(getStatus).toHaveBeenCalledTimes(2);

    store.stop();
    vi.advanceTimersByTime(5000);
    await flush();
    expect(getStatus).toHaveBeenCalledTimes(2);

    eventStore.set({ name: 'ip.activated', data: { ip: '203.0.113.50' } });
    await flush();
    expect(getStatus).toHaveBeenCalledTimes(3);

    store.destroy();
    eventStore.set({ name: 'ip.activated', data: { ip: '203.0.113.99' } });
    vi.advanceTimersByTime(5000);
    await flush();
    expect(getStatus).toHaveBeenCalledTimes(3);
  });

  test('background refresh preserves previous values on transient failure', async () => {
    const options: FetchOptions = {};
    const fetchMock = makeFetch(options);
    const getStatus = vi.fn(async () => statusDoc);
    const store = createDiagnosticsStore({
      api: { getStatus },
      events: writable<ServerEvent | null>(null),
      fetch: fetchMock as unknown as typeof fetch,
    });
    await store.refresh();
    expect(get(store).egressStatus).toBe('ok');

    options.failEgress = true;
    options.failReady = true;
    getStatus.mockRejectedValueOnce(new Error('status down'));
    await store.refresh({ background: true });

    expect(get(store)).toMatchObject({
      egressIp: '203.0.113.42',
      egressStatus: 'ok',
      readiness: 'ok',
      ready: true,
      tunnel: true,
      searching: false,
      loading: false,
      error: 'egress network failed',
    });
    store.destroy();
  });

  test('rotation events update searching and terminal events refresh in background', async () => {
    const fetchMock = makeFetch();
    const getStatus = vi.fn(async () => statusDoc);
    const eventStore = writable<ServerEvent | null>(null);
    const store = createDiagnosticsStore({
      api: { getStatus },
      events: eventStore,
      fetch: fetchMock as unknown as typeof fetch,
    });
    store.start();
    expect(getStatus).not.toHaveBeenCalled();
    store.stop();

    eventStore.set({
      name: 'rotation.started',
      data: { id: 'rotation-1', trigger: 'manual', 'started-at': '2025-01-01T12:00:00Z' },
    });
    expect(get(store).searching).toBe(true);
    expect(getStatus).not.toHaveBeenCalled();

    eventStore.set({
      name: 'rotation.succeeded',
      data: { id: 'rotation-1', 'new-ip': '203.0.113.50', attempts: 1 },
    });
    await flush();
    expect(getStatus).toHaveBeenCalledTimes(1);
    store.destroy();
  });

  test('status HTTP searching does not override a rotation event received mid-flight', async () => {
    let resolveStatus!: (document: StatusDocument) => void;
    const getStatus = vi.fn(
      () =>
        new Promise<StatusDocument>((resolve) => {
          resolveStatus = resolve;
        }),
    );
    const eventStore = writable<ServerEvent | null>(null);
    const store = createDiagnosticsStore({
      api: { getStatus },
      events: eventStore,
      fetch: makeFetch() as unknown as typeof fetch,
    });

    const pending = store.refresh({ background: true });
    eventStore.set({
      name: 'rotation.started',
      data: { id: 'rotation-2', trigger: 'manual', 'started-at': '2025-01-01T12:01:00Z' },
    });
    resolveStatus(statusDoc);
    await pending;

    expect(get(store).searching).toBe(true);
    expect(get(store).egressIp).toBe('203.0.113.42');
    expect(get(store).loading).toBe(false);
    store.destroy();
  });
});
