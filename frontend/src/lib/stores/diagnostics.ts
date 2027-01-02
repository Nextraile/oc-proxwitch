import { writable, type Readable, type Writable } from 'svelte/store';
import { api, resolveApiBaseUrl, type StatusDocument } from '../api/client';
import { events, type ServerEvent } from '../sse/events';
import { errorMessage } from './errors';

export type DiagnosticsHealthStatus = 'ok' | 'degraded' | 'unknown';

export interface DiagnosticsState {
  hostIp: string;
  egressIp: string | null;
  egressSource: string;
  leaseAgeSeconds: number;
  egressStatus: DiagnosticsHealthStatus;
  directEgress: boolean;
  tunnel: boolean;
  ready: boolean;
  readiness: DiagnosticsHealthStatus;
  searching: boolean;
  loading: boolean;
  error: string | null;
}

export interface DiagnosticsStoreDeps {
  api?: Pick<typeof api, 'getStatus'>;
  events?: Readable<ServerEvent | null>;
  fetch?: typeof fetch;
  baseUrl?: string;
  getHostname?: () => string;
  pollIntervalMs?: number;
}

export interface RefreshOptions {
  background?: boolean;
}

export type DiagnosticsStore = Writable<DiagnosticsState> & {
  refresh(options?: RefreshOptions): Promise<void>;
  load(): Promise<void>;
  start(): void;
  stop(): void;
  destroy(): void;
};

interface EgressHealthBody {
  status?: string;
  active_ip?: string;
  egress_source?: string;
  lease_age_seconds?: number;
  direct_egress?: boolean;
}

interface ReadyHealthBody {
  status?: string;
  tunnel?: boolean;
  direct_egress?: boolean;
  egress_source?: string;
}

interface HealthResponse<T> {
  httpStatus: number;
  body: T;
}

const defaultPollIntervalMs = 5000;

function browserHostname(): string {
  return typeof window === 'undefined' ? '' : window.location.hostname;
}

function healthStatus(httpStatus: number, raw: string | undefined): DiagnosticsHealthStatus {
  if (raw === 'ok' && httpStatus === 200) {
    return 'ok';
  }
  if (raw === 'degraded' || httpStatus === 503) {
    return 'degraded';
  }
  return 'unknown';
}

export function createDiagnosticsStore(deps: DiagnosticsStoreDeps = {}): DiagnosticsStore {
  const client = deps.api ?? api;
  const eventStream = deps.events ?? events;
  const fetchImpl: typeof fetch = deps.fetch ?? ((input, init) => globalThis.fetch(input, init));
  const baseUrl = resolveApiBaseUrl(deps.baseUrl);
  const readHostname = deps.getHostname ?? browserHostname;
  const pollIntervalMs = deps.pollIntervalMs ?? defaultPollIntervalMs;

  const store = writable<DiagnosticsState>({
    hostIp: readHostname(),
    egressIp: null,
    egressSource: 'unknown',
    leaseAgeSeconds: 0,
    egressStatus: 'unknown',
    directEgress: false,
    tunnel: false,
    ready: false,
    readiness: 'unknown',
    searching: false,
    loading: false,
    error: null,
  });

  let timer: ReturnType<typeof setInterval> | null = null;
  let destroyed = false;
  let requestSeq = 0;
  let eventRevision = 0;

  async function requestHealth<T>(path: string): Promise<HealthResponse<T>> {
    const response = await fetchImpl(`${baseUrl}${path}`, {
      headers: { Accept: 'application/json' },
    });
    if (!response.ok && response.status !== 503) {
      throw new Error(`GET ${path} failed with status ${response.status}`);
    }
    const body = (await response.json()) as T;
    return { httpStatus: response.status, body };
  }

  async function refresh(options: RefreshOptions = {}): Promise<void> {
    const background = options.background === true;
    const seq = ++requestSeq;
    const startedAtRevision = eventRevision;
    if (!background) {
      store.update((state) => ({ ...state, loading: true, error: null }));
    }
    const [egressResult, readyResult, statusResult] = await Promise.allSettled([
      requestHealth<EgressHealthBody>('/health/egress'),
      requestHealth<ReadyHealthBody>('/health/ready'),
      client.getStatus(),
    ]);
    if (destroyed || seq !== requestSeq) {
      return;
    }

    let firstError: string | null = null;
    const recordError = (reason: unknown) => {
      if (firstError === null) {
        firstError = errorMessage(reason);
      }
    };

    store.update((state) => {
      const next: DiagnosticsState = {
        ...state,
        hostIp: readHostname(),
        loading: false,
        error: null,
      };
      let egressDirect: boolean | null = null;
      let readyDirect: boolean | null = null;

      if (egressResult.status === 'fulfilled') {
        const { httpStatus, body } = egressResult.value;
        egressDirect = Boolean(body.direct_egress);
        next.egressStatus = healthStatus(httpStatus, body.status);
        next.egressIp = body.active_ip ? body.active_ip : null;
        next.egressSource = body.egress_source || 'unknown';
        next.leaseAgeSeconds =
          typeof body.lease_age_seconds === 'number' && body.lease_age_seconds >= 0
            ? body.lease_age_seconds
            : 0;
      } else {
        recordError(egressResult.reason);
      }

      if (readyResult.status === 'fulfilled') {
        const { httpStatus, body } = readyResult.value;
        readyDirect = Boolean(body.direct_egress);
        next.readiness = healthStatus(httpStatus, body.status);
        next.ready = next.readiness === 'ok';
        next.tunnel = Boolean(body.tunnel);
      } else {
        recordError(readyResult.reason);
      }

      if (egressResult.status === 'fulfilled' && readyResult.status === 'fulfilled') {
        next.directEgress = Boolean(egressDirect) || Boolean(readyDirect);
      } else if (egressDirect !== null || readyDirect !== null) {
        next.directEgress = state.directEgress || Boolean(egressDirect) || Boolean(readyDirect);
      }

      if (statusResult.status === 'fulfilled') {
        const document: StatusDocument = statusResult.value;
        if (eventRevision === startedAtRevision) {
          next.searching = Boolean(document.data.attributes?.searching);
        }
      } else {
        recordError(statusResult.reason);
      }

      next.error = firstError;
      return next;
    });
  }

  const unsubscribe = eventStream.subscribe((event) => {
    if (destroyed || !event) {
      return;
    }
    switch (event.name) {
      case 'rotation.started':
      case 'rotation.attempt':
        eventRevision += 1;
        store.update((state) => ({ ...state, searching: true }));
        break;
      case 'rotation.succeeded':
      case 'rotation.failed':
      case 'ip.activated':
        eventRevision += 1;
        void refresh({ background: true });
        break;
      default:
        break;
    }
  });

  function start(): void {
    if (timer !== null) {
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

  function destroy(): void {
    if (destroyed) {
      return;
    }
    destroyed = true;
    stop();
    unsubscribe();
  }

  return Object.assign(store, {
    refresh,
    load: refresh,
    start,
    stop,
    destroy,
  });
}

export const diagnostics = createDiagnosticsStore();
export const diagnosticsStore = diagnostics;
export const refreshDiagnostics = () => diagnostics.refresh();
export const destroyDiagnosticsStore = () => diagnostics.destroy();
