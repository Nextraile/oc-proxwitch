import { get } from 'svelte/store';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { createUsageStore } from './usage';

const usagePayload = {
  window_seconds: 300,
  generated_at: '2025-03-10T15:04:05Z',
  today: { prompt_tokens: 100, completion_tokens: 200, total_tokens: 300, requests: 3 },
  by_model: [
    { model: 'zeta', prompt_tokens: 60, completion_tokens: 40, total_tokens: 100, requests: 1 },
    { model: 'alpha', prompt_tokens: 40, completion_tokens: 160, total_tokens: 200, requests: 2 },
  ],
  recent: { window_seconds: 300, total_tokens: 1000, requests: 4, tokens_per_second: 500 },
};

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function makeFetch() {
  return vi.fn(async () => jsonResponse(usagePayload));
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

describe('usage store', () => {
  test('parses usage and sorts per-model breakdown stably', async () => {
    const fetchMock = makeFetch();
    const store = createUsageStore({ fetch: fetchMock as unknown as typeof fetch });

    await store.refresh();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0][0]).toBe('/usage');
    expect(fetchMock.mock.calls[0][1]).toMatchObject({
      headers: { Accept: 'application/json' },
    });
    expect(get(store)).toEqual({
      windowSeconds: 300,
      generatedAt: '2025-03-10T15:04:05Z',
      today: { promptTokens: 100, completionTokens: 200, totalTokens: 300, requests: 3 },
      byModel: [
        { model: 'alpha', promptTokens: 40, completionTokens: 160, totalTokens: 200, requests: 2 },
        { model: 'zeta', promptTokens: 60, completionTokens: 40, totalTokens: 100, requests: 1 },
      ],
      recent: { windowSeconds: 300, totalTokens: 1000, requests: 4, tokensPerSecond: 500 },
      loading: false,
      error: null,
    });
    store.destroy();
  });

  test('reports errors quietly and recovers on the next refresh', async () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    let fail = true;
    const fetchMock = vi.fn(async () => {
      if (fail) {
        throw new Error('usage down');
      }
      return jsonResponse(usagePayload);
    });
    const store = createUsageStore({ fetch: fetchMock as unknown as typeof fetch });

    await store.refresh();
    expect(get(store).error).toBe('usage down');
    expect(get(store).loading).toBe(false);
    expect(get(store).today.totalTokens).toBe(0);
    expect(consoleError).not.toHaveBeenCalled();

    fail = false;
    await store.refresh();
    expect(get(store).error).toBeNull();
    expect(get(store).today.totalTokens).toBe(300);
    expect(consoleError).not.toHaveBeenCalled();
    store.destroy();
  });

  test('polls every 5s and cleans up interval on stop and destroy', async () => {
    vi.useFakeTimers();
    const fetchMock = makeFetch();
    const store = createUsageStore({ fetch: fetchMock as unknown as typeof fetch });

    store.start();
    vi.advanceTimersByTime(5000);
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(5000);
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(2);

    store.stop();
    vi.advanceTimersByTime(5000);
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(2);

    store.start();
    vi.advanceTimersByTime(5000);
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(3);

    store.destroy();
    vi.advanceTimersByTime(5000);
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });

  test('cancel and destroy abort in-flight requests without console errors', async () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const signals: AbortSignal[] = [];
    const fetchMock = vi.fn(
      (_input: RequestInfo | URL, init?: RequestInit) =>
        new Promise<Response>((_resolve, reject) => {
          const signal = init?.signal as AbortSignal;
          signals.push(signal);
          signal.addEventListener('abort', () => {
            reject(new DOMException('Aborted', 'AbortError'));
          });
        }),
    );
    const store = createUsageStore({ fetch: fetchMock as unknown as typeof fetch });

    const first = store.refresh();
    await Promise.resolve();
    expect(signals[0].aborted).toBe(false);
    store.cancel();
    await first;
    expect(signals[0].aborted).toBe(true);
    expect(get(store).loading).toBe(false);
    expect(get(store).error).toBeNull();

    const second = store.refresh();
    await Promise.resolve();
    store.destroy();
    await second;
    expect(signals[1].aborted).toBe(true);
    expect(consoleError).not.toHaveBeenCalled();
  });

  test('background refresh does not flicker loading and preserves data on failure', async () => {
    let resolveBackground!: (response: Response) => void;
    const fetchMock = vi
      .fn<() => Promise<Response>>()
      .mockResolvedValueOnce(jsonResponse(usagePayload))
      .mockImplementationOnce(
        () =>
          new Promise<Response>((resolve) => {
            resolveBackground = resolve;
          }),
      )
      .mockRejectedValueOnce(new Error('usage down'));
    const store = createUsageStore({ fetch: fetchMock as unknown as typeof fetch });
    await store.refresh();

    const pending = store.refresh({ background: true });
    expect(get(store).loading).toBe(false);
    expect(get(store).today.totalTokens).toBe(300);
    resolveBackground(
      jsonResponse({
        ...usagePayload,
        today: { ...usagePayload.today, total_tokens: 450 },
      }),
    );
    await pending;
    expect(get(store).today.totalTokens).toBe(450);
    expect(get(store).loading).toBe(false);

    await store.refresh({ background: true });
    expect(get(store).today.totalTokens).toBe(450);
    expect(get(store).loading).toBe(false);
    expect(get(store).error).toBe('usage down');
    store.destroy();
  });

  test('ignores superseded sequential responses', async () => {
    const resolvers: Array<(response: Response) => void> = [];
    const fetchMock = vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          resolvers.push(resolve);
        }),
    );
    const store = createUsageStore({ fetch: fetchMock as unknown as typeof fetch });

    const first = store.refresh();
    const second = store.refresh({ background: true });
    expect(resolvers).toHaveLength(2);
    resolvers[1](
      jsonResponse({
        ...usagePayload,
        today: { ...usagePayload.today, total_tokens: 500 },
      }),
    );
    await second;
    resolvers[0](jsonResponse(usagePayload));
    await first;

    expect(get(store).today.totalTokens).toBe(500);
    expect(get(store).loading).toBe(false);
    store.destroy();
  });
});
