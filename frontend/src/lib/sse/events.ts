import { writable, type Readable } from 'svelte/store';
import type { components } from '../api/schema';

export type EventData = {
  'rotation.started': components['schemas']['EventRotationStarted'];
  'rotation.attempt': components['schemas']['EventRotationAttempt'];
  'rotation.succeeded': components['schemas']['EventRotationSucceeded'];
  'rotation.failed': components['schemas']['EventRotationFailed'];
  'ip.activated': components['schemas']['EventIPActivated'];
  'ip.burned': components['schemas']['EventIPBurned'];
  'ip.purged': components['schemas']['EventIPPurged'];
  heartbeat: components['schemas']['EventHeartbeat'];
};

export type ServerEventName = keyof EventData;
export type ServerEvent = {
  [Name in ServerEventName]: { name: Name; data: EventData[Name] };
}[ServerEventName];

export type ConnectionState = 'idle' | 'connecting' | 'open' | 'reconnecting' | 'closed';

export const EVENT_NAMES: readonly ServerEventName[] = [
  'rotation.started',
  'rotation.attempt',
  'rotation.succeeded',
  'rotation.failed',
  'ip.activated',
  'ip.burned',
  'ip.purged',
  'heartbeat',
];

export interface EventSourceLike {
  onopen: ((event: Event) => void) | null;
  onerror: ((event: Event) => void) | null;
  addEventListener(type: string, listener: (event: Event) => void): void;
  removeEventListener(type: string, listener: (event: Event) => void): void;
  close(): void;
}

export type EventSourceFactory = (url: string) => EventSourceLike;

export interface EventStreamOptions {
  baseUrl?: string;
  url?: string;
  onReconnect?: () => void;
  eventSourceFactory?: EventSourceFactory;
}

export interface EventStream {
  events: Readable<ServerEvent | null>;
  connection: Readable<ConnectionState>;
  error: Readable<string | null>;
  connect(overrides?: EventStreamOptions): () => void;
  disconnect(): void;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function formatError(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function eventsUrl(
  rawBaseUrl: string | undefined = import.meta.env.VITE_API_BASE_URL,
): string {
  const baseUrl = (rawBaseUrl ?? '').trim().replace(/\/+$/, '');
  return `${baseUrl}/api/v1/events`;
}

export function parseServerEvent(name: string, rawData: string): ServerEvent {
  if (!(EVENT_NAMES as readonly string[]).includes(name)) {
    throw new Error(`Unknown SSE event "${name}"`);
  }
  let payload: unknown;
  try {
    payload = JSON.parse(rawData);
  } catch (error) {
    throw new Error(`Invalid JSON for SSE event "${name}": ${formatError(error)}`, {
      cause: error,
    });
  }
  if (!isRecord(payload)) {
    throw new Error(`SSE event "${name}" payload must be a JSON object`);
  }
  return { name, data: payload } as ServerEvent;
}

function defaultEventSourceFactory(url: string): EventSourceLike {
  return new EventSource(url) as unknown as EventSourceLike;
}

export function createEventStream(options: EventStreamOptions = {}): EventStream {
  const events = writable<ServerEvent | null>(null);
  const connection = writable<ConnectionState>('idle');
  const error = writable<string | null>(null);

  let source: EventSourceLike | null = null;
  let listeners: Array<{ name: ServerEventName; listener: (event: Event) => void }> = [];
  let stopped = true;
  let hasOpened = false;
  let hadError = false;

  const disconnect = () => {
    if (!source) {
      if (!stopped) {
        stopped = true;
        connection.set('closed');
      }
      return;
    }
    stopped = true;
    const current = source;
    source = null;
    current.onopen = null;
    current.onerror = null;
    for (const { name, listener } of listeners) {
      current.removeEventListener(name, listener);
    }
    listeners = [];
    current.close();
    hasOpened = false;
    hadError = false;
    connection.set('closed');
  };

  const connect = (overrides: EventStreamOptions = {}) => {
    if (source) {
      return disconnect;
    }
    const config = { ...options, ...overrides };
    const factory = config.eventSourceFactory ?? defaultEventSourceFactory;
    stopped = false;
    error.set(null);
    connection.set('connecting');

    let nextSource: EventSourceLike;
    try {
      nextSource = factory(config.url ?? eventsUrl(config.baseUrl));
    } catch (caught) {
      stopped = true;
      connection.set('closed');
      error.set(formatError(caught));
      return disconnect;
    }
    source = nextSource;

    nextSource.onopen = () => {
      if (stopped) {
        return;
      }
      const shouldRefetch = hasOpened || hadError;
      hasOpened = true;
      hadError = false;
      error.set(null);
      connection.set('open');
      if (shouldRefetch) {
        try {
          config.onReconnect?.();
        } catch (caught) {
          error.set(formatError(caught));
        }
      }
    };

    nextSource.onerror = () => {
      if (stopped) {
        return;
      }
      hadError = true;
      connection.set('reconnecting');
      error.set('SSE connection lost; reconnecting');
    };

    for (const name of EVENT_NAMES) {
      const listener = (event: Event) => {
        if (stopped) {
          return;
        }
        const rawData = (event as MessageEvent).data;
        try {
          const data = typeof rawData === 'string' ? rawData : String(rawData);
          events.set(parseServerEvent(name, data));
          error.set(null);
        } catch (caught) {
          error.set(formatError(caught));
        }
      };
      listeners.push({ name, listener });
      nextSource.addEventListener(name, listener);
    }

    return disconnect;
  };

  return {
    events,
    connection,
    error,
    connect,
    disconnect,
  };
}

export const defaultEventStream = createEventStream();
export const events = defaultEventStream.events;
export const connection = defaultEventStream.connection;
export const streamError = defaultEventStream.error;
export const connectEvents = defaultEventStream.connect;
export const disconnectEvents = defaultEventStream.disconnect;
