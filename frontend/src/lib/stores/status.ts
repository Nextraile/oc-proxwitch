import { writable, type Readable, type Writable } from 'svelte/store';
import { api } from '../api/client';
import { events, type ServerEvent } from '../sse/events';
import { errorMessage } from './errors';

export type EgressSource = 'warp' | 'manual' | 'unknown';

export interface StatusState {
  activeIp: string | null;
  egressSource: EgressSource;
  uptimeSeconds: number;
  searching: boolean;
  currentRotationId: string | null;
  loading: boolean;
  error: string | null;
}

export interface StatusStoreDeps {
  api?: Pick<typeof api, 'getStatus'>;
  events?: Readable<ServerEvent | null>;
}

export type StatusStore = Writable<StatusState> & {
  refresh(): Promise<void>;
  load(): Promise<void>;
  destroy(): void;
};

const initialState: StatusState = {
  activeIp: null,
  egressSource: 'unknown',
  uptimeSeconds: 0,
  searching: false,
  currentRotationId: null,
  loading: false,
  error: null,
};

export function createStatusStore(deps: StatusStoreDeps = {}): StatusStore {
  const client = deps.api ?? api;
  const eventStream = deps.events ?? events;
  const store = writable<StatusState>({ ...initialState });

  const unsubscribe = eventStream.subscribe((event) => {
    if (event?.name !== 'ip.activated') {
      return;
    }
    store.update((state) => ({ ...state, activeIp: event.data.ip }));
  });

  async function refresh(): Promise<void> {
    store.update((state) => ({ ...state, loading: true, error: null }));
    try {
      const document = await client.getStatus();
      const attributes = document.data.attributes;
      store.update((state) => ({
        ...state,
        activeIp: attributes?.['active-ip'] ?? null,
        egressSource: attributes?.['egress-source'] ?? 'unknown',
        uptimeSeconds: attributes?.['uptime-seconds'] ?? 0,
        searching: attributes?.searching ?? false,
        currentRotationId: attributes?.['current-rotation-id'] ?? null,
        loading: false,
        error: null,
      }));
    } catch (error) {
      store.update((state) => ({ ...state, loading: false, error: errorMessage(error) }));
    }
  }

  return Object.assign(store, {
    refresh,
    load: refresh,
    destroy: unsubscribe,
  });
}

export const status = createStatusStore();
export const statusStore = status;
export const refreshStatus = () => status.refresh();
export const loadStatus = () => status.load();
export const destroyStatusStore = () => status.destroy();
