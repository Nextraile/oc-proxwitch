import { expect, test } from '@playwright/test';

const jsonApiHeaders = { 'content-type': 'application/vnd.api+json' };
const sseHeaders = {
  'content-type': 'text/event-stream',
  'cache-control': 'no-cache',
};

test('dashboard rotates IP and updates status and burn list', async ({ page }) => {
  const now = Date.now();
  const startedAt = new Date(now).toISOString();
  const expiresAt = new Date(now + 300_000).toISOString();
  const rotationId = '00000000-0000-4000-8000-000000000001';

  const initialStatus = {
    data: {
      id: 'current',
      type: 'status',
      attributes: {
        'active-ip': '203.0.113.10',
        'egress-source': 'warp',
        'uptime-seconds': 42,
        searching: false,
        'current-rotation-id': null,
      },
    },
  };
  const initialBurns = {
    data: [],
    links: { self: '/api/v1/burned-ips' },
    meta: { total: 0 },
  };
  const initialRotations = {
    data: [],
    links: { self: '/api/v1/rotations' },
    meta: { total: 0 },
  };
  const acceptedRotation = {
    data: {
      id: rotationId,
      type: 'rotations',
      attributes: {
        trigger: 'manual',
        status: 'pending',
        attempts: 0,
        'active-ip-before': '203.0.113.10',
        'started-at': startedAt,
      },
    },
  };
  const sseBody = [
    'retry: 60000',
    '',
    'event: rotation.started',
    `data: ${JSON.stringify({ id: rotationId, trigger: 'manual', 'started-at': startedAt })}`,
    '',
    'event: rotation.attempt',
    `data: ${JSON.stringify({
      id: rotationId,
      attempt: 1,
      outcome: 'valid',
      candidate: '203.0.113.20',
    })}`,
    '',
    'event: ip.activated',
    `data: ${JSON.stringify({ ip: '203.0.113.20' })}`,
    '',
    'event: ip.burned',
    `data: ${JSON.stringify({
      ip: '203.0.113.10',
      reason: 'manual',
      'expires-at': expiresAt,
    })}`,
    '',
    'event: rotation.succeeded',
    `data: ${JSON.stringify({
      id: rotationId,
      'new-ip': '203.0.113.20',
      attempts: 1,
    })}`,
    '',
  ].join('\n');

  let rotationRequest: unknown;
  let eventStreamRequested = false;
  let releaseEvents!: () => void;
  const eventsReady = new Promise<void>((resolve) => {
    releaseEvents = resolve;
  });

  await page.route('**/api/v1/status', (route) =>
    route.fulfill({
      status: 200,
      headers: jsonApiHeaders,
      body: JSON.stringify(initialStatus),
    }),
  );
  await page.route('**/api/v1/burned-ips', (route) =>
    route.fulfill({
      status: 200,
      headers: jsonApiHeaders,
      body: JSON.stringify(initialBurns),
    }),
  );
  await page.route('**/api/v1/rotations', async (route) => {
    if (route.request().method() === 'POST') {
      rotationRequest = route.request().postDataJSON();
      await route.fulfill({
        status: 202,
        headers: {
          ...jsonApiHeaders,
          location: `/api/v1/rotations/${rotationId}`,
        },
        body: JSON.stringify(acceptedRotation),
      });
      releaseEvents();
      return;
    }
    await route.fulfill({
      status: 200,
      headers: jsonApiHeaders,
      body: JSON.stringify(initialRotations),
    });
  });
  await page.route('**/api/v1/events', async (route) => {
    eventStreamRequested = true;
    await eventsReady;
    await route.fulfill({ status: 200, headers: sseHeaders, body: sseBody });
  });

  await page.goto('/', { waitUntil: 'domcontentloaded' });

  const statusCard = page.locator('section[aria-labelledby="status-heading"]');
  const burnTable = page.locator('section[aria-labelledby="burn-heading"]');
  const rotationList = page.locator('section[aria-labelledby="rotations-heading"]');

  await expect(page.getByRole('heading', { name: 'IP Rotator' })).toBeVisible();
  await expect(statusCard.getByText('203.0.113.10')).toBeVisible();
  await expect(burnTable.getByText('No burned IPs')).toBeVisible();
  await expect(rotationList.getByText('No rotations yet')).toBeVisible();
  await expect.poll(() => eventStreamRequested).toBe(true);

  await page.getByRole('button', { name: 'Rotate now' }).click();

  await expect(statusCard.getByText('203.0.113.20')).toBeVisible();
  await expect(burnTable.getByText('No burned IPs')).toHaveCount(0);
  const burnRow = burnTable.getByRole('row', { name: /203\.0\.113\.10/ });
  await expect(burnRow).toBeVisible();
  await expect(burnRow).toContainText('manual');
  await expect(rotationList.getByText(rotationId)).toBeVisible();

  expect(rotationRequest).toEqual({
    data: {
      type: 'rotations',
      attributes: {
        trigger: 'manual',
        'burn-current': false,
      },
    },
  });
});
