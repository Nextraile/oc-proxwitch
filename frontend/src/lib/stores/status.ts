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

export interface RefreshOptions {
  background?: boolean;
}

export type StatusStore = Writable<StatusState> & {
  refresh(options?: RefreshOptions): Promise<void>;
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
  let requestSeq = 0;
  let eventRevision = 0;

  const unsubscribe = eventStream.subscribe((event) => {
    if (!event) {
      return;
    }
    switch (event.name) {
      case 'ip.activated':
        eventRevision += 1;
        store.update((state) => ({ ...state, activeIp: event.data.ip }));
        break;
      case 'rotation.started':
      case 'rotation.attempt':
        eventRevision += 1;
        store.update((state) => ({
          ...state,
          searching: true,
          currentRotationId: event.data.id,
        }));
        break;
      case 'rotation.succeeded':
        eventRevision += 1;
        store.update((state) => ({
          ...state,
          searching: false,
          currentRotationId: null,
          activeIp: event.data['new-ip'],
        }));
        void refresh({ background: true });
        break;
      case 'rotation.failed':
        eventRevision += 1;
        store.update((state) => ({
          ...state,
          searching: false,
          currentRotationId: null,
        }));
        void refresh({ background: true });
        break;
      default:
        break;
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
      const document = await client.getStatus();
      if (seq !== requestSeq) {
        return;
      }
      if (eventRevision !== startedAtRevision) {
        if (!background) {
          store.update((state) => ({ ...state, loading: false }));
        }
        return;
      }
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
