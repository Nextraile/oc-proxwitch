import { render, screen } from '@testing-library/svelte';
import { afterEach, describe, expect, test, vi } from 'vitest';
import App from './App.svelte';
import { defaultEventStream } from './lib/sse/events';
import { burnedIPs } from './lib/stores/burn';
import { diagnostics } from './lib/stores/diagnostics';
import { rotations } from './lib/stores/rotations';
import { status } from './lib/stores/status';
import { usage } from './lib/stores/usage';

afterEach(() => {
  vi.restoreAllMocks();
});

describe('App', () => {
  test('mounts the dashboard page', () => {
    vi.spyOn(status, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(burnedIPs, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(rotations, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(diagnostics, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(diagnostics, 'start').mockImplementation(() => undefined);
    vi.spyOn(diagnostics, 'stop').mockImplementation(() => undefined);
    vi.spyOn(usage, 'refresh').mockResolvedValue(undefined);
    vi.spyOn(usage, 'start').mockImplementation(() => undefined);
    vi.spyOn(usage, 'stop').mockImplementation(() => undefined);
    vi.spyOn(usage, 'cancel').mockImplementation(() => undefined);
    vi.spyOn(defaultEventStream, 'connect').mockReturnValue(() => undefined);

    render(App);

    expect(screen.getByRole('heading', { name: 'IP Rotator' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Gateway status' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Burned IPs' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Recent rotations' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Diagnostics' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Usage' })).toBeInTheDocument();
  });
});
