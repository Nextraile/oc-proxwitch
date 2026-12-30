import { get } from 'svelte/store';
import { describe, expect, test } from 'vitest';
import { createEventStream, eventsUrl, parseServerEvent, type EventSourceLike } from './events';

class FakeEventSource implements EventSourceLike {
  onopen: ((event: Event) => void) | null = null;
  onerror: ((event: Event) => void) | null = null;
  readonly listeners = new Map<string, Set<(event: Event) => void>>();
  closed = false;

  constructor(readonly url: string) {}

  addEventListener(type: string, listener: (event: Event) => void): void {
    const set = this.listeners.get(type) ?? new Set();
    set.add(listener);
    this.listeners.set(type, set);
  }

  removeEventListener(type: string, listener: (event: Event) => void): void {
    this.listeners.get(type)?.delete(listener);
  }

  close(): void {
    this.closed = true;
  }

  listenerCount(type: string): number {
    return this.listeners.get(type)?.size ?? 0;
  }

  emitOpen(): void {
    this.onopen?.(new Event('open'));
  }

  emitError(): void {
    this.onerror?.(new Event('error'));
  }

  emit(type: string, data: string): void {
    const event = new MessageEvent(type, { data });
    for (const listener of this.listeners.get(type) ?? []) {
      listener(event);
    }
  }
}

const startedPayload = {
  id: 'rotation-1',
  trigger: 'manual',
  'started-at': '2025-01-01T12:00:00Z',
};

describe('SSE events', () => {
  test('builds event URL from base URL', () => {
    expect(eventsUrl(undefined)).toBe('/api/v1/events');
    expect(eventsUrl('http://api.test/')).toBe('http://api.test/api/v1/events');
  });

  test('parses named events as plain JSON payloads and rejects malformed input', () => {
    expect(parseServerEvent('rotation.started', JSON.stringify(startedPayload))).toEqual({
      name: 'rotation.started',
      data: startedPayload,
    });
    expect(() => parseServerEvent('rotation.started', '{bad')).toThrow(/Invalid JSON/);
    expect(() => parseServerEvent('unknown.event', '{}')).toThrow(/Unknown SSE event/);
    expect(() => parseServerEvent('ip.activated', '[]')).toThrow(/JSON object/);
  });

  test('updates the Svelte event store on named events', () => {
    const created: FakeEventSource[] = [];
    const stream = createEventStream({
      baseUrl: 'http://api.test',
      eventSourceFactory: (url) => {
        const source = new FakeEventSource(url);
        created.push(source);
        return source;
      },
    });

    const stop = stream.connect();
    const source = created[0]!;
    expect(source.url).toBe('http://api.test/api/v1/events');
    expect(get(stream.connection)).toBe('connecting');

    source.emitOpen();
    expect(get(stream.connection)).toBe('open');

    source.emit('ip.activated', JSON.stringify({ ip: '203.0.113.50' }));
    expect(get(stream.events)).toEqual({
      name: 'ip.activated',
      data: { ip: '203.0.113.50' },
    });

    source.emit('ip.activated', '{not-json');
    expect(get(stream.error)).toContain('Invalid JSON');
    expect(get(stream.events)).toEqual({
      name: 'ip.activated',
      data: { ip: '203.0.113.50' },
    });

    stop();
    expect(source.closed).toBe(true);
  });

  test('triggers refetch callback on reconnect and clears error state', () => {
    let source: FakeEventSource | undefined;
    let refetches = 0;
    const stream = createEventStream({
      url: '/api/v1/events',
      onReconnect: () => {
        refetches += 1;
      },
      eventSourceFactory: (url) => {
        source = new FakeEventSource(url);
        return source;
      },
    });

    stream.connect();
    source!.emitOpen();
    expect(refetches).toBe(0);

    source!.emitError();
    expect(get(stream.connection)).toBe('reconnecting');
    expect(get(stream.error)).toContain('reconnecting');

    source!.emitOpen();
    expect(refetches).toBe(1);
    expect(get(stream.connection)).toBe('open');
    expect(get(stream.error)).toBeNull();
  });

  test('disconnects cleanly and removes listeners', () => {
    let source: FakeEventSource | undefined;
    const stream = createEventStream({
      eventSourceFactory: (url) => {
        source = new FakeEventSource(url);
        return source;
      },
    });

    const stopFirst = stream.connect();
    const stopSecond = stream.connect();
    stopSecond();

    expect(get(stream.connection)).toBe('closed');
    expect(source?.closed).toBe(true);
    for (const name of [
      'rotation.started',
      'rotation.attempt',
      'rotation.succeeded',
      'rotation.failed',
      'ip.activated',
      'ip.burned',
      'ip.purged',
      'heartbeat',
    ]) {
      expect(source?.listenerCount(name)).toBe(0);
    }

    stopFirst();
  });

  test('reports factory errors through store state', () => {
    const stream = createEventStream({
      eventSourceFactory: () => {
        throw new Error('EventSource unavailable');
      },
    });

    stream.connect();

    expect(get(stream.connection)).toBe('closed');
    expect(get(stream.error)).toBe('EventSource unavailable');
  });
});
