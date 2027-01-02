import { writable, type Readable } from 'svelte/store';
import {
  defaultEventStream,
  type ConnectionState,
  type EventStreamOptions,
  type ServerEvent,
} from '../sse/events';
import { burnedIPs } from './burn';
import { diagnostics } from './diagnostics';
import { rotations } from './rotations';
import { status } from './status';
import { usage } from './usage';

export interface RefreshOptions {
  background?: boolean;
}

export interface SyncStores {
  status: { refresh(options?: RefreshOptions): Promise<void> };
  burnedIPs: { refresh(options?: RefreshOptions): Promise<void> };
  rotations: { refresh(options?: RefreshOptions): Promise<void> };
  diagnostics: {
    refresh(options?: RefreshOptions): Promise<void>;
    start(): void;
    stop(): void;
  };
  usage: {
    refresh(options?: RefreshOptions): Promise<void>;
    start(): void;
    stop(): void;
    cancel(): void;
  };
}

export interface DashboardSyncVisibility {
  hidden(): boolean;
  subscribe(listener: () => void): () => void;
}

export interface SyncStream {
  events: Readable<ServerEvent | null>;
  connection: Readable<ConnectionState>;
  error: Readable<string | null>;
  connect(overrides?: EventStreamOptions): () => void;
  disconnect(): void;
}

export interface SyncState {
  connection: ConnectionState;
  paused: boolean;
  stale: boolean;
  lastActivityAt: number | null;
  streamError: string | null;
}

export interface DashboardSyncDeps {
  stores?: Partial<SyncStores>;
  stream?: SyncStream;
  visibility?: DashboardSyncVisibility;
  now?: () => number;
  coreResyncMs?: number;
  fallbackPollMs?: number;
  staleAfterMs?: number;
  setInterval?: (callback: () => void, ms: number) => ReturnType<typeof setInterval>;
  clearInterval?: (handle: ReturnType<typeof setInterval>) => void;
}

export interface DashboardSync {
  start(): () => void;
  stop(): void;
  syncState: Readable<SyncState>;
}

const defaultCoreResyncMs = 15000;
const defaultFallbackPollMs = 5000;
const defaultStaleAfterMs = 75000;

function browserVisibility(): DashboardSyncVisibility {
  return {
    hidden: () => typeof document !== 'undefined' && document.visibilityState === 'hidden',
    subscribe: (listener) => {
      if (typeof document === 'undefined') {
        return () => {};
      }
      const handler = () => listener();
      document.addEventListener('visibilitychange', handler);
      return () => document.removeEventListener('visibilitychange', handler);
    },
  };
}

function defaultSetInterval(callback: () => void, ms: number): ReturnType<typeof setInterval> {
  return setInterval(callback, ms);
}

function defaultClearInterval(handle: ReturnType<typeof setInterval>): void {
  clearInterval(handle);
}

export function createDashboardSync(deps: DashboardSyncDeps = {}): DashboardSync {
  const stores: SyncStores = {
    status: deps.stores?.status ?? status,
    burnedIPs: deps.stores?.burnedIPs ?? burnedIPs,
    rotations: deps.stores?.rotations ?? rotations,
    diagnostics: deps.stores?.diagnostics ?? diagnostics,
    usage: deps.stores?.usage ?? usage,
  };
  const stream = deps.stream ?? defaultEventStream;
  const visibility = deps.visibility ?? browserVisibility();
  const now = deps.now ?? (() => Date.now());
  const coreResyncMs = deps.coreResyncMs ?? defaultCoreResyncMs;
  const fallbackPollMs = deps.fallbackPollMs ?? defaultFallbackPollMs;
  const staleAfterMs = deps.staleAfterMs ?? defaultStaleAfterMs;
  const scheduleInterval = deps.setInterval ?? defaultSetInterval;
  const cancelInterval = deps.clearInterval ?? defaultClearInterval;

  const syncStore = writable<SyncState>({
    connection: 'idle',
    paused: false,
    stale: false,
    lastActivityAt: null,
    streamError: null,
  });
  const syncState: Readable<SyncState> = { subscribe: syncStore.subscribe };

  let coreTimer: ReturnType<typeof setInterval> | null = null;
  let running = false;
  let paused = false;
  let connectionState: ConnectionState = 'idle';
  let lastActivityAt: number | null = null;
  let currentCleanup: (() => void) | null = null;

  function setPaused(value: boolean): void {
    paused = value;
    syncStore.update((state) => ({ ...state, paused: value }));
  }

  function stopCoreTimer(): void {
    if (coreTimer !== null) {
      cancelInterval(coreTimer);
      coreTimer = null;
    }
  }

  function startCoreTimer(): void {
    stopCoreTimer();
    if (!running || paused) {
      return;
    }
    const cadence = connectionState === 'open' ? coreResyncMs : fallbackPollMs;
    coreTimer = scheduleInterval(tick, cadence);
  }

  function refreshCoreBackground(): void {
    void Promise.all([
      stores.status.refresh({ background: true }),
      stores.burnedIPs.refresh({ background: true }),
      stores.rotations.refresh({ background: true }),
    ]);
  }

  function refreshAll(background: boolean): void {
    if (background) {
      void Promise.all([
        stores.status.refresh({ background: true }),
        stores.burnedIPs.refresh({ background: true }),
        stores.rotations.refresh({ background: true }),
        stores.diagnostics.refresh({ background: true }),
        stores.usage.refresh({ background: true }),
      ]);
      return;
    }
    void Promise.all([
      stores.status.refresh(),
      stores.burnedIPs.refresh(),
      stores.rotations.refresh(),
      stores.diagnostics.refresh(),
      stores.usage.refresh(),
    ]);
  }

  let disconnectStream: (() => void) | null = null;

  function resyncAfterReconnect(): void {
    if (!running) {
      return;
    }
    refreshAll(true);
  }

  function reconnectStream(): void {
    disconnectStream?.();
    disconnectStream = stream.connect({ onReconnect: resyncAfterReconnect });
  }

  function markActivity(): void {
    lastActivityAt = now();
    syncStore.update((state) => ({ ...state, lastActivityAt, stale: false }));
  }

  function markStaleAndReconnect(): void {
    lastActivityAt = now();
    syncStore.update((state) => ({
      ...state,
      lastActivityAt,
      stale: true,
    }));
    reconnectStream();
    refreshAll(true);
  }

  function tick(): void {
    if (!running || paused) {
      return;
    }
    if (
      connectionState === 'open' &&
      lastActivityAt !== null &&
      now() - lastActivityAt > staleAfterMs
    ) {
      markStaleAndReconnect();
      return;
    }
    refreshCoreBackground();
  }

  function applyHidden(): void {
    stopCoreTimer();
    stores.diagnostics.stop();
    stores.usage.stop();
    stores.usage.cancel();
    setPaused(true);
  }

  function applyVisible(): void {
    stores.diagnostics.start();
    stores.usage.start();
    setPaused(false);
    startCoreTimer();
    if (
      connectionState === 'open' &&
      lastActivityAt !== null &&
      now() - lastActivityAt > staleAfterMs
    ) {
      markStaleAndReconnect();
      return;
    }
    refreshAll(true);
  }

  function start(): () => void {
    if (currentCleanup !== null) {
      return currentCleanup;
    }
    running = true;
    paused = false;
    connectionState = 'idle';
    lastActivityAt = null;
    syncStore.set({
      connection: 'idle',
      paused: false,
      stale: false,
      lastActivityAt: null,
      streamError: null,
    });

    const unsubs: Array<() => void> = [];
    unsubs.push(
      stream.connection.subscribe((state) => {
        if (!running) {
          return;
        }
        connectionState = state;
        syncStore.update((current) => ({ ...current, connection: state }));
        if (state === 'open') {
          markActivity();
        }
        if (!paused) {
          startCoreTimer();
        }
      }),
    );
    unsubs.push(
      stream.error.subscribe((message) => {
        if (!running) {
          return;
        }
        syncStore.update((current) => ({ ...current, streamError: message }));
      }),
    );
    unsubs.push(
      stream.events.subscribe((event) => {
        if (!running || !event) {
          return;
        }
        markActivity();
      }),
    );

    const initiallyHidden = visibility.hidden();
    if (initiallyHidden) {
      applyHidden();
    } else {
      refreshAll(false);
      stores.diagnostics.start();
      stores.usage.start();
      startCoreTimer();
    }
    disconnectStream = stream.connect({ onReconnect: resyncAfterReconnect });

    const unsubscribeVisibility = visibility.subscribe(() => {
      if (!running) {
        return;
      }
      if (visibility.hidden()) {
        applyHidden();
      } else {
        applyVisible();
      }
    });

    const cleanup = () => {
      if (!running) {
        return;
      }
      running = false;
      currentCleanup = null;
      stopCoreTimer();
      unsubscribeVisibility();
      for (const unsubscribe of unsubs) {
        unsubscribe();
      }
      unsubs.length = 0;
      stores.diagnostics.stop();
      stores.usage.stop();
      stores.usage.cancel();
      disconnectStream?.();
      disconnectStream = null;
      paused = false;
      connectionState = 'closed';
      lastActivityAt = null;
      syncStore.set({
        connection: 'closed',
        paused: false,
        stale: false,
        lastActivityAt: null,
        streamError: null,
      });
    };
    currentCleanup = cleanup;
    return cleanup;
  }

  function stop(): void {
    currentCleanup?.();
  }

  return { start, stop, syncState };
}

export const dashboardSync = createDashboardSync();
export const syncState = dashboardSync.syncState;
export const start = () => dashboardSync.start();
