import { writable, type Writable } from 'svelte/store';
import { resolveApiBaseUrl } from '../api/client';
import { errorMessage } from './errors';

export interface UsageTotals {
  promptTokens: number;
  completionTokens: number;
  totalTokens: number;
  requests: number;
}

export interface ModelUsage extends UsageTotals {
  model: string;
}

export interface RecentUsage {
  windowSeconds: number;
  totalTokens: number;
  requests: number;
  tokensPerSecond: number;
}

export interface UsageState {
  windowSeconds: number;
  generatedAt: string | null;
  today: UsageTotals;
  byModel: ModelUsage[];
  recent: RecentUsage;
  loading: boolean;
  error: string | null;
}

export interface UsageStoreDeps {
  fetch?: typeof fetch;
  baseUrl?: string;
  pollIntervalMs?: number;
}

export interface RefreshOptions {
  background?: boolean;
}

export type UsageStore = Writable<UsageState> & {
  refresh(options?: RefreshOptions): Promise<void>;
  load(): Promise<void>;
  start(): void;
  stop(): void;
  cancel(): void;
  destroy(): void;
};

interface UsageTotalsBody {
  prompt_tokens?: number;
  completion_tokens?: number;
  total_tokens?: number;
  requests?: number;
}

interface ModelUsageBody extends UsageTotalsBody {
  model?: string;
}

interface RecentUsageBody {
  window_seconds?: number;
  total_tokens?: number;
  requests?: number;
  tokens_per_second?: number;
}

interface UsageResponseBody {
  window_seconds?: number;
  generated_at?: string;
  today?: UsageTotalsBody;
  by_model?: ModelUsageBody[];
  recent?: RecentUsageBody;
}

const defaultPollIntervalMs = 5000;

function toCount(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? Math.floor(value) : 0;
}

function toRate(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : 0;
}

function mapTotals(body: UsageTotalsBody | undefined): UsageTotals {
  const promptTokens = toCount(body?.prompt_tokens);
  const completionTokens = toCount(body?.completion_tokens);
  const totalTokens = toCount(body?.total_tokens);
  return {
    promptTokens,
    completionTokens,
    totalTokens: totalTokens > 0 ? totalTokens : promptTokens + completionTokens,
    requests: toCount(body?.requests),
  };
}

function parseUsage(
  body: UsageResponseBody,
): Pick<UsageState, 'windowSeconds' | 'generatedAt' | 'today' | 'byModel' | 'recent'> {
  const windowSeconds = toCount(body.window_seconds);
  const byModel = (Array.isArray(body.by_model) ? body.by_model : [])
    .map((entry) => ({
      model: typeof entry.model === 'string' && entry.model !== '' ? entry.model : 'unknown',
      ...mapTotals(entry),
    }))
    .sort((a, b) => (a.model < b.model ? -1 : a.model > b.model ? 1 : 0));
  const recentWindowSeconds = toCount(body.recent?.window_seconds ?? body.window_seconds);
  return {
    windowSeconds: windowSeconds || recentWindowSeconds,
    generatedAt: typeof body.generated_at === 'string' ? body.generated_at : null,
    today: mapTotals(body.today),
    byModel,
    recent: {
      windowSeconds: recentWindowSeconds,
      totalTokens: toCount(body.recent?.total_tokens),
      requests: toCount(body.recent?.requests),
      tokensPerSecond: toRate(body.recent?.tokens_per_second),
    },
  };
}

export function createUsageStore(deps: UsageStoreDeps = {}): UsageStore {
  const fetchImpl: typeof fetch = deps.fetch ?? ((input, init) => globalThis.fetch(input, init));
  const baseUrl = resolveApiBaseUrl(deps.baseUrl);
  const pollIntervalMs = deps.pollIntervalMs ?? defaultPollIntervalMs;

  const store = writable<UsageState>({
    windowSeconds: 0,
    generatedAt: null,
    today: { promptTokens: 0, completionTokens: 0, totalTokens: 0, requests: 0 },
    byModel: [],
    recent: { windowSeconds: 0, totalTokens: 0, requests: 0, tokensPerSecond: 0 },
    loading: false,
    error: null,
  });

  let timer: ReturnType<typeof setInterval> | null = null;
  let controller: AbortController | null = null;
  let destroyed = false;
  let requestSeq = 0;

  async function refresh(options: RefreshOptions = {}): Promise<void> {
    if (destroyed) {
      return;
    }
    const background = options.background === true;
    const seq = ++requestSeq;
    if (!background) {
      store.update((state) => ({ ...state, loading: true, error: null }));
    }
    const current = new AbortController();
    controller?.abort();
    controller = current;
    try {
      const response = await fetchImpl(`${baseUrl}/usage`, {
        headers: { Accept: 'application/json' },
        signal: current.signal,
      });
      if (!response.ok) {
        throw new Error(`GET /usage failed with status ${response.status}`);
      }
      const body = (await response.json()) as UsageResponseBody;
      if (destroyed || current.signal.aborted || seq !== requestSeq) {
        return;
      }
      const parsed = parseUsage(body);
      store.update((state) => ({
        ...state,
        ...parsed,
        loading: false,
        error: null,
      }));
    } catch (error) {
      if (destroyed || current.signal.aborted || seq !== requestSeq) {
        return;
      }
      store.update((state) => ({ ...state, loading: false, error: errorMessage(error) }));
    } finally {
      if (controller === current) {
        controller = null;
      }
    }
  }

  function start(): void {
    if (destroyed || timer !== null) {
      return;
    }
    timer = setInterval(() => {
      void refresh({ background: true });
    }, pollIntervalMs);
  }

  function stop(): void {
    if (timer !== null) {
      clearInterval(timer);
      timer = null;
    }
  }

  function cancel(): void {
    requestSeq += 1;
    if (controller !== null) {
      const active = controller;
      controller = null;
      active.abort();
    }
    if (!destroyed) {
      store.update((state) => ({ ...state, loading: false }));
    }
  }

  function destroy(): void {
    if (destroyed) {
      return;
    }
    destroyed = true;
    requestSeq += 1;
    stop();
    if (controller !== null) {
      const active = controller;
      controller = null;
      active.abort();
    }
  }

  return Object.assign(store, {
    refresh,
    load: refresh,
    start,
    stop,
    cancel,
    destroy,
  });
}

export const usage = createUsageStore();
export const usageStore = usage;
export const refreshUsage = () => usage.refresh();
export const destroyUsageStore = () => usage.destroy();
