import { get, writable, type Readable, type Writable } from 'svelte/store';
import { api, type CreateRotationOptions, type RotationDocument } from '../api/client';
import { events, type ServerEvent } from '../sse/events';
import { errorMessage } from './errors';

export type RotationTrigger = 'reactive' | 'manual';
export type RotationStatus = 'pending' | 'searching' | 'succeeded' | 'failed';

export interface RotationError {
  code: string | null;
  message: string;
}

export interface RotationItem {
  id: string;
  trigger: RotationTrigger;
  status: RotationStatus;
  attempts: number;
  activeIpBefore: string | null;
  activeIpAfter: string | null;
  startedAt: string;
  completedAt: string | null;
  note: string | null;
  error: RotationError | null;
}

export interface RotationsState {
  items: RotationItem[];
  loading: boolean;
  error: string | null;
}

export interface RotationsStoreDeps {
  api?: Pick<typeof api, 'listRotations' | 'createRotation'>;
  events?: Readable<ServerEvent | null>;
}

export interface RefreshOptions {
  background?: boolean;
}

export type RotationsStore = Writable<RotationsState> & {
  refresh(options?: RefreshOptions): Promise<void>;
  load(): Promise<void>;
  createRotation(options?: CreateRotationOptions): Promise<void>;
  rotateNow(options?: CreateRotationOptions): Promise<void>;
  destroy(): void;
};

const initialState: RotationsState = {
  items: [],
  loading: false,
  error: null,
};

function mapRotation(document: RotationDocument['data']): RotationItem | null {
  const attributes = document.attributes;
  if (!attributes) {
    return null;
  }
  return {
    id: document.id,
    trigger: attributes.trigger,
    status: attributes.status,
    attempts: attributes.attempts,
    activeIpBefore: attributes['active-ip-before'] ?? null,
    activeIpAfter: attributes['active-ip-after'] ?? null,
    startedAt: attributes['started-at'],
    completedAt: attributes['completed-at'] ?? null,
    note: attributes.note ?? null,
    error: attributes.error
      ? { code: attributes.error.code, message: attributes.error.message }
      : null,
  };
}

function upsertRotation(items: RotationItem[], item: RotationItem): RotationItem[] {
  const index = items.findIndex((existing) => existing.id === item.id);
  if (index === -1) {
    return [item, ...items];
  }
  return items.map((existing, offset) => (offset === index ? item : existing));
}

function updateRotation(
  items: RotationItem[],
  id: string,
  update: (item: RotationItem) => RotationItem,
): RotationItem[] {
  const index = items.findIndex((existing) => existing.id === id);
  if (index === -1) {
    return items;
  }
  return items.map((existing, offset) => (offset === index ? update(existing) : existing));
}

export function createRotationsStore(deps: RotationsStoreDeps = {}): RotationsStore {
  const client = deps.api ?? api;
  const eventStream = deps.events ?? events;
  const store = writable<RotationsState>({ ...initialState });
  let requestSeq = 0;
  let eventRevision = 0;
  let resyncInFlight = false;

  function requestResync(): void {
    if (resyncInFlight) {
      return;
    }
    resyncInFlight = true;
    void refresh({ background: true }).finally(() => {
      resyncInFlight = false;
    });
  }

  function applyEvent(event: ServerEvent): void {
    switch (event.name) {
      case 'rotation.started': {
        eventRevision += 1;
        store.update((state) => {
          const existing = state.items.find((item) => item.id === event.data.id);
          const item: RotationItem = existing
            ? {
                ...existing,
                trigger: event.data.trigger,
                startedAt: event.data['started-at'],
              }
            : {
                id: event.data.id,
                trigger: event.data.trigger,
                status: 'pending',
                attempts: 0,
                activeIpBefore: null,
                activeIpAfter: null,
                startedAt: event.data['started-at'],
                completedAt: null,
                note: null,
                error: null,
              };
          return { ...state, items: upsertRotation(state.items, item) };
        });
        return;
      }
      case 'rotation.attempt': {
        if (!get(store).items.some((item) => item.id === event.data.id)) {
          requestResync();
          return;
        }
        eventRevision += 1;
        store.update((state) => ({
          ...state,
          items: updateRotation(state.items, event.data.id, (item) => ({
            ...item,
            status: 'searching',
            attempts: Math.max(item.attempts, event.data.attempt),
          })),
        }));
        return;
      }
      case 'rotation.succeeded': {
        if (!get(store).items.some((item) => item.id === event.data.id)) {
          requestResync();
          return;
        }
        eventRevision += 1;
        store.update((state) => ({
          ...state,
          items: updateRotation(state.items, event.data.id, (item) => ({
            ...item,
            status: 'succeeded',
            attempts: event.data.attempts,
            activeIpAfter: event.data['new-ip'],
            error: null,
          })),
        }));
        return;
      }
      case 'rotation.failed': {
        if (!get(store).items.some((item) => item.id === event.data.id)) {
          requestResync();
          return;
        }
        eventRevision += 1;
        store.update((state) => ({
          ...state,
          items: updateRotation(state.items, event.data.id, (item) => ({
            ...item,
            status: 'failed',
            attempts: event.data.attempts,
            error: { code: null, message: event.data.reason },
          })),
        }));
        return;
      }
      default:
        return;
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
      const document = await client.listRotations();
      if (seq !== requestSeq) {
        return;
      }
      if (eventRevision !== startedAtRevision) {
        if (!background) {
          store.update((state) => ({ ...state, loading: false }));
        }
        return;
      }
      const items = (document.data ?? [])
        .map(mapRotation)
        .filter((item): item is RotationItem => item !== null);
      store.update((state) => ({ ...state, items, loading: false, error: null }));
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

  async function createRotation(options: CreateRotationOptions = {}): Promise<void> {
    store.update((state) => ({ ...state, loading: true, error: null }));
    try {
      const document = await client.createRotation(options);
      eventRevision += 1;
      const item = mapRotation(document.data);
      store.update((state) => ({
        ...state,
        items: item ? upsertRotation(state.items, item) : state.items,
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
    createRotation,
    rotateNow: createRotation,
    destroy: unsubscribe,
  });
}

export const rotations = createRotationsStore();
export const rotationsStore = rotations;
export const refreshRotations = () => rotations.refresh();
export const loadRotations = () => rotations.load();
export const createRotation = (options: CreateRotationOptions = {}) =>
  rotations.createRotation(options);
export const rotateNow = (options: CreateRotationOptions = {}) => rotations.rotateNow(options);
export const destroyRotationsStore = () => rotations.destroy();
