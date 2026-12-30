import { describe, expect, test } from 'vitest';
import {
  ApiError,
  JSON_API_MEDIA_TYPE,
  createApi,
  createApiClient,
  resolveApiBaseUrl,
} from './client';

function recordingFetch(handler: (request: Request) => Response | Promise<Response>) {
  const requests: Request[] = [];
  return {
    requests,
    fetch: async (request: Request) => {
      requests.push(request);
      return handler(request);
    },
  };
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': JSON_API_MEDIA_TYPE },
  });
}

const statusDoc = {
  data: {
    id: 'current',
    type: 'status',
    attributes: {
      'active-ip': '203.0.113.42',
      'egress-source': 'manual',
      'uptime-seconds': 12,
      searching: false,
      'current-rotation-id': null,
    },
  },
};

const burnedListDoc = {
  data: [],
  links: { self: '/api/v1/burned-ips' },
  meta: { total: 0 },
};

const rotationDoc = {
  data: {
    id: 'rotation-1',
    type: 'rotations',
    attributes: {
      trigger: 'manual',
      status: 'pending',
      attempts: 0,
      'started-at': '2025-01-01T12:00:00Z',
    },
  },
};

describe('API client', () => {
  test('resolves VITE_API_BASE_URL without trailing slash', () => {
    expect(resolveApiBaseUrl(undefined)).toBe('');
    expect(resolveApiBaseUrl(' http://api.test/ ')).toBe('http://api.test');
  });

  test('getStatus calls typed endpoint with base URL and JSON:API accept header', async () => {
    const { requests, fetch } = recordingFetch(() => jsonResponse(statusDoc));
    const api = createApi(createApiClient({ baseUrl: 'http://api.test', fetch }));

    const result = await api.getStatus();

    expect(result.data.attributes?.['active-ip']).toBe('203.0.113.42');
    expect(requests).toHaveLength(1);
    expect(requests[0]?.method).toBe('GET');
    expect(requests[0]?.url).toBe('http://api.test/api/v1/status');
    expect(requests[0]?.headers.get('Accept')).toBe(JSON_API_MEDIA_TYPE);
  });

  test('listBurnedIPs serializes query params and encodes IPv6 path IDs', async () => {
    const { requests, fetch } = recordingFetch((request) => {
      if (request.url.includes('/burned-ips?')) {
        return jsonResponse(burnedListDoc);
      }
      return jsonResponse({ data: { id: '2001:db8::1', type: 'burned-ip', attributes: {} } });
    });
    const api = createApi(createApiClient({ baseUrl: 'http://api.test', fetch }));

    await api.listBurnedIPs({ 'filter[reason]': 'timeout', sort: 'burned-at', 'page[size]': 10 });
    await api.getBurnedIP('2001:db8::1');

    const listUrl = new URL(requests[0]!.url);
    expect(listUrl.pathname).toBe('/api/v1/burned-ips');
    expect(listUrl.searchParams.get('filter[reason]')).toBe('timeout');
    expect(listUrl.searchParams.get('sort')).toBe('burned-at');
    expect(listUrl.searchParams.get('page[size]')).toBe('10');

    const itemUrl = new URL(requests[1]!.url);
    expect(itemUrl.pathname).toBe('/api/v1/burned-ips/2001%3Adb8%3A%3A1');
  });

  test('createRotation sends JSON:API body with manual trigger', async () => {
    const { requests, fetch } = recordingFetch(() => jsonResponse(rotationDoc, 202));
    const api = createApi(createApiClient({ baseUrl: 'http://api.test', fetch }));

    const result = await api.createRotation({ burnCurrent: true, note: 'bad ip' });

    expect(result.data.id).toBe('rotation-1');
    const request = requests[0]!;
    expect(request.method).toBe('POST');
    expect(request.url).toBe('http://api.test/api/v1/rotations');
    expect(request.headers.get('Content-Type')).toBe(JSON_API_MEDIA_TYPE);
    expect(request.headers.get('Accept')).toBe(JSON_API_MEDIA_TYPE);
    expect(await request.json()).toEqual({
      data: {
        type: 'rotations',
        attributes: {
          trigger: 'manual',
          'burn-current': true,
          note: 'bad ip',
        },
      },
    });
  });

  test('purge helpers issue DELETE requests and accept no-content responses', async () => {
    const { requests, fetch } = recordingFetch(() => new Response(null, { status: 204 }));
    const api = createApi(createApiClient({ baseUrl: 'http://api.test', fetch }));

    await expect(api.purgeBurnedIPs({ 'filter[reason]': 'manual' })).resolves.toBeUndefined();
    await expect(api.purgeBurnedIP('203.0.113.1')).resolves.toBeUndefined();

    expect(requests[0]?.method).toBe('DELETE');
    expect(new URL(requests[0]!.url).searchParams.get('filter[reason]')).toBe('manual');
    expect(requests[1]?.method).toBe('DELETE');
    expect(new URL(requests[1]!.url).pathname).toBe('/api/v1/burned-ips/203.0.113.1');
  });

  test('metrics and health parse text/plain responses', async () => {
    const { requests, fetch } = recordingFetch((request) =>
      request.url.endsWith('/health')
        ? new Response('ok', { status: 200, headers: { 'Content-Type': 'text/plain' } })
        : new Response('rotator_rotations_total{trigger="manual"} 1\n', {
            status: 200,
            headers: { 'Content-Type': 'text/plain' },
          }),
    );
    const api = createApi(createApiClient({ baseUrl: 'http://api.test', fetch }));

    await expect(api.getMetrics()).resolves.toContain('rotator_rotations_total');
    await expect(api.getHealth()).resolves.toBe('ok');
    expect(requests[0]?.headers.get('Accept')).toBe('text/plain');
  });

  test('throws ApiError with JSON:API error details and meta', async () => {
    const { fetch } = recordingFetch(() =>
      jsonResponse(
        {
          errors: [
            {
              status: '409',
              code: 'rotation_conflict',
              title: 'Rotation in progress',
              detail: 'Another rotation job is currently active.',
              meta: { 'current-rotation-id': 'rotation-1' },
            },
          ],
        },
        409,
      ),
    );
    const api = createApi(createApiClient({ baseUrl: 'http://api.test', fetch }));

    const error = await api.createRotation().catch((caught: unknown) => caught);

    expect(error).toBeInstanceOf(ApiError);
    const apiError = error as ApiError;
    expect(apiError.status).toBe(409);
    expect(apiError.code).toBe('rotation_conflict');
    expect(apiError.message).toBe('Another rotation job is currently active.');
    expect(apiError.meta?.['current-rotation-id']).toBe('rotation-1');
  });

  test('falls back to non-JSON error body text', async () => {
    const { fetch } = recordingFetch(
      () => new Response('upstream down', { status: 502, statusText: 'Bad Gateway' }),
    );
    const api = createApi(createApiClient({ baseUrl: 'http://api.test', fetch }));

    const error = await api.getStatus().catch((caught: unknown) => caught);

    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).status).toBe(502);
    expect((error as ApiError).message).toBe('upstream down');
  });
});
