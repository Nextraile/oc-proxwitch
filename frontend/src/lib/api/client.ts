import createClient from 'openapi-fetch';
import type { components, operations, paths } from './schema';

export const JSON_API_MEDIA_TYPE = 'application/vnd.api+json';

export type StatusDocument = components['schemas']['StatusDocument'];
export type BurnedIPDocument = components['schemas']['BurnedIPDocument'];
export type BurnedIPListDocument = components['schemas']['BurnedIPListDocument'];
export type RotationDocument = components['schemas']['RotationDocument'];
export type RotationListDocument = components['schemas']['RotationListDocument'];
export type RotationCreateDocument = components['schemas']['RotationCreateDocument'];
export type ListBurnedIPsQuery = NonNullable<operations['listBurnedIPs']['parameters']['query']>;
export type PurgeBurnedIPsQuery = NonNullable<operations['purgeBurnedIPs']['parameters']['query']>;
export type ListRotationsQuery = NonNullable<operations['listRotations']['parameters']['query']>;

export interface ApiClientOptions {
  baseUrl?: string;
  fetch?: (request: Request) => Promise<Response>;
}

export interface CreateRotationOptions {
  burnCurrent?: boolean;
  note?: string;
}

export interface ApiSuccess<T> {
  data?: T;
  error?: unknown;
  response: Response;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function firstApiError(payload: unknown): {
  code?: string;
  detail?: string;
  title?: string;
  meta?: Record<string, unknown>;
} {
  if (!isRecord(payload) || !Array.isArray(payload.errors) || payload.errors.length === 0) {
    return {};
  }
  const first = payload.errors[0];
  if (!isRecord(first)) {
    return {};
  }
  return {
    code: typeof first.code === 'string' ? first.code : undefined,
    detail: typeof first.detail === 'string' ? first.detail : undefined,
    title: typeof first.title === 'string' ? first.title : undefined,
    meta: isRecord(first.meta) ? first.meta : undefined,
  };
}

export class ApiError extends Error {
  readonly status: number;
  readonly payload: unknown;
  readonly code?: string;
  readonly detail?: string;
  readonly meta?: Record<string, unknown>;

  constructor(response: Response, payload: unknown) {
    const parsed = firstApiError(payload);
    const fallback =
      typeof payload === 'string' && payload.trim() !== ''
        ? payload.trim()
        : response.statusText || 'API request failed';
    super(parsed.detail ?? parsed.title ?? fallback);
    this.name = 'ApiError';
    this.status = response.status;
    this.payload = payload;
    this.code = parsed.code;
    this.detail = parsed.detail;
    this.meta = parsed.meta;
  }
}

export function resolveApiBaseUrl(
  raw: string | undefined = import.meta.env.VITE_API_BASE_URL,
): string {
  return (raw ?? '').trim().replace(/\/+$/, '');
}

export function createApiClient(options: ApiClientOptions = {}) {
  return createClient<paths>({
    baseUrl: options.baseUrl ?? resolveApiBaseUrl(),
    fetch: options.fetch,
  });
}

export type ApiClient = ReturnType<typeof createApiClient>;

function unwrap<T>(result: ApiSuccess<T>): T {
  if (result.response.ok && result.error === undefined) {
    return result.data as T;
  }
  throw new ApiError(result.response, result.error);
}

const resourceHeaders = { Accept: JSON_API_MEDIA_TYPE };
const textHeaders = { Accept: 'text/plain' };

export function createApi(client: ApiClient = apiClient) {
  return {
    async getStatus(): Promise<StatusDocument> {
      return unwrap<StatusDocument>(
        await client.GET('/api/v1/status', {
          headers: resourceHeaders,
        }),
      );
    },

    async listBurnedIPs(query?: ListBurnedIPsQuery): Promise<BurnedIPListDocument> {
      return unwrap<BurnedIPListDocument>(
        await client.GET('/api/v1/burned-ips', {
          params: { query },
          headers: resourceHeaders,
        }),
      );
    },

    async purgeBurnedIPs(query?: PurgeBurnedIPsQuery): Promise<void> {
      return unwrap<void>(
        await client.DELETE('/api/v1/burned-ips', {
          params: { query },
          headers: resourceHeaders,
        }),
      );
    },

    async getBurnedIP(id: string): Promise<BurnedIPDocument> {
      return unwrap<BurnedIPDocument>(
        await client.GET('/api/v1/burned-ips/{id}', {
          params: { path: { id } },
          headers: resourceHeaders,
        }),
      );
    },

    async purgeBurnedIP(id: string): Promise<void> {
      return unwrap<void>(
        await client.DELETE('/api/v1/burned-ips/{id}', {
          params: { path: { id } },
          headers: resourceHeaders,
        }),
      );
    },

    async listRotations(query?: ListRotationsQuery): Promise<RotationListDocument> {
      return unwrap<RotationListDocument>(
        await client.GET('/api/v1/rotations', {
          params: { query },
          headers: resourceHeaders,
        }),
      );
    },

    async createRotation(options: CreateRotationOptions = {}): Promise<RotationDocument> {
      const body: RotationCreateDocument = {
        data: {
          type: 'rotations',
          attributes: {
            trigger: 'manual',
            'burn-current': options.burnCurrent ?? false,
            ...(options.note === undefined ? {} : { note: options.note }),
          },
        },
      };
      return unwrap<RotationDocument>(
        await client.POST('/api/v1/rotations', {
          body,
          headers: {
            ...resourceHeaders,
            'Content-Type': JSON_API_MEDIA_TYPE,
          },
        }),
      );
    },

    async getRotation(id: string): Promise<RotationDocument> {
      return unwrap<RotationDocument>(
        await client.GET('/api/v1/rotations/{id}', {
          params: { path: { id } },
          headers: resourceHeaders,
        }),
      );
    },

    async getMetrics(): Promise<string> {
      return unwrap<string>(
        await client.GET('/metrics', {
          parseAs: 'text',
          headers: textHeaders,
        }),
      );
    },

    async getHealth(): Promise<string> {
      return unwrap<string>(
        await client.GET('/health', {
          parseAs: 'text',
          headers: textHeaders,
        }),
      );
    },
  };
}

export const apiClient = createApiClient();
export const api = createApi();
