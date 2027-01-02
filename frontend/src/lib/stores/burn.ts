import { get, writable, type Readable, type Writable } from 'svelte/store';
import { api, type BurnedIPListDocument, type PurgeBurnedIPsQuery } from '../api/client';
import { events, type ServerEvent } from '../sse/events';
import { errorMessage } from './errors';

export type BurnReason =
  'quota_exceeded' | 'connection_failed' | 'tls_failed' | 'timeout' | 'manual';

export interface BurnItem {
  ip: string;
  reason: BurnReason;
  burnedAt: string;
  expiresAt: string;
  remainingTtlSeconds: number;
}

export interface BurnState {
  items: BurnItem[];
  loading: boolean;
  error: string | null;
}

export interface BurnStoreDeps {
  api?: Pick<typeof api, 'listBurnedIPs' | 'purgeBurnedIP' | 'purgeBurnedIPs'>;
  events?: Readable<ServerEvent | null>;
}

export interface RefreshOptions {
  background?: boolean;
}

export type BurnStore = Writable<BurnState> & {
  refresh(options?: RefreshOptions): Promise<void>;
  load(): Promise<void>;
  purge(ip: string): Promise<void>;
  purgeAll(reason?: BurnReason): Promise<void>;
  destroy(): void;
};

const initialState: BurnState = {
  items: [],
  loading: false,
  error: null,
};

function remainingSeconds(expiresAt: string, nowMs: number): number {
  const expiresMs = Date.parse(expiresAt);
  if (Number.isNaN(expiresMs)) {
    return 0;
  }
  return Math.max(0, Math.ceil((expiresMs - nowMs) / 1000));
}

function mapBurnItem(
  resource: BurnedIPListDocument['data'][number],
  nowMs: number,
): BurnItem | null {
  const attributes = resource.attributes;
  if (!attributes) {
    return null;
  }
  return {
    ip: resource.id,
    reason: attributes.reason,
    burnedAt: attributes['burned-at'],
    expiresAt: attributes['expires-at'],
    remainingTtlSeconds: remainingSeconds(attributes['expires-at'], nowMs),
  };
}

function withRemaining(item: BurnItem, nowMs: number): BurnItem {
  return { ...item, remainingTtlSeconds: remainingSeconds(item.expiresAt, nowMs) };
}

export function createBurnStore(deps: BurnStoreDeps = {}): BurnStore {
  const client = deps.api ?? api;
  const eventStream = deps.events ?? events;
  const store = writable<BurnState>({ ...initialState });

  let ticker: ReturnType<typeof setInterval> | null = null;
  let requestSeq = 0;
  let eventRevision = 0;

  const stopTicker = () => {
    if (ticker !== null) {
      clearInterval(ticker);
      ticker = null;
    }
  };

  const syncTicker = (items: BurnItem[]) => {
    if (items.length > 0 && ticker === null) {
      ticker = setInterval(tick, 1000);
    } else if (items.length === 0) {
      stopTicker();
    }
  };

  const setItems = (updater: (items: BurnItem[]) => BurnItem[]) => {
    store.update((state) => ({ ...state, items: updater(state.items) }));
    syncTicker(get(store).items);
  };

  function tick(): void {
    const nowMs = Date.now();
    store.update((state) => ({
      ...state,
      items: state.items
        .map((item) => withRemaining(item, nowMs))
        .filter((item) => item.remainingTtlSeconds > 0),
    }));
    syncTicker(get(store).items);
  }

  function applyEvent(event: ServerEvent): void {
    if (event.name === 'ip.burned') {
      eventRevision += 1;
      const nowMs = Date.now();
      const expiresAt = event.data['expires-at'];
      const existing = get(store).items.find((item) => item.ip === event.data.ip);
      const item: BurnItem = {
        ip: event.data.ip,
        reason: event.data.reason,
        burnedAt: existing?.burnedAt ?? new Date(nowMs).toISOString(),
        expiresAt,
        remainingTtlSeconds: remainingSeconds(expiresAt, nowMs),
      };
      setItems((items) => {
        const rest = items.filter((entry) => entry.ip !== item.ip);
        return item.remainingTtlSeconds > 0 ? [item, ...rest] : rest;
      });
      return;
    }
    if (event.name === 'ip.purged') {
      eventRevision += 1;
      setItems((items) => {
        if (event.data.ip) {
          return items.filter((item) => item.ip !== event.data.ip);
        }
        if (event.data.reason) {
          return items.filter((item) => item.reason !== event.data.reason);
        }
        return [];
      });
    }
  }

  const unsubscribe = eventStream.subscribe((event) => {
    if (event) {
      applyEvent(event);
    }
  });

  async function refresh(options: RefreshOptions = {}): Promise<void> {
    const background = options.background === true;
    const seq = ++requestSeq;
    const startedAtRevision = eventRevision;
    if (!background) {
      store.update((state) => ({ ...state, loading: true, error: null }));
    }
    try {
      const document = await client.listBurnedIPs();
      if (seq !== requestSeq) {
        return;
      }
      if (eventRevision !== startedAtRevision) {
        if (!background) {
          store.update((state) => ({ ...state, loading: false }));
        }
        return;
      }
      const nowMs = Date.now();
      const items = (document.data ?? [])
        .map((resource) => mapBurnItem(resource, nowMs))
        .filter((item): item is BurnItem => item !== null && item.remainingTtlSeconds > 0);
      store.update((state) => ({ ...state, items, loading: false, error: null }));
      syncTicker(items);
    } catch (error) {
      if (seq !== requestSeq) {
        return;
      }
      store.update((state) => ({
        ...state,
        loading: false,
        error: errorMessage(error),
      }));
    }
  }

  async function purge(ip: string): Promise<void> {
    store.update((state) => ({ ...state, loading: true, error: null }));
    try {
      await client.purgeBurnedIP(ip);
      eventRevision += 1;
      store.update((state) => ({
        ...state,
        items: state.items.filter((item) => item.ip !== ip),
        loading: false,
        error: null,
      }));
      syncTicker(get(store).items);
    } catch (error) {
      store.update((state) => ({ ...state, loading: false, error: errorMessage(error) }));
    }
  }

  async function purgeAll(reason?: BurnReason): Promise<void> {
    store.update((state) => ({ ...state, loading: true, error: null }));
    try {
      const query: PurgeBurnedIPsQuery | undefined = reason
        ? { 'filter[reason]': reason }
        : undefined;
      await client.purgeBurnedIPs(query);
      eventRevision += 1;
      store.update((state) => ({
        ...state,
        items: reason ? state.items.filter((item) => item.reason !== reason) : [],
        loading: false,
        error: null,
      }));
      syncTicker(get(store).items);
    } catch (error) {
      store.update((state) => ({ ...state, loading: false, error: errorMessage(error) }));
    }
  }

  function destroy(): void {
    unsubscribe();
    stopTicker();
  }

  return Object.assign(store, {
    refresh,
    load: refresh,
    purge,
    purgeAll,
    destroy,
  });
}

export const burnedIPs = createBurnStore();
export const burnStore = burnedIPs;
export const refreshBurnedIPs = () => burnedIPs.refresh();
export const loadBurnedIPs = () => burnedIPs.load();
export const purgeBurnedIP = (ip: string) => burnedIPs.purge(ip);
export const purgeAllBurnedIPs = (reason?: BurnReason) => burnedIPs.purgeAll(reason);
export const destroyBurnStore = () => burnedIPs.destroy();
