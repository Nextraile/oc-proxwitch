import { render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import Diagnostics from './Diagnostics.svelte';
import { diagnostics, type DiagnosticsState } from '../stores/diagnostics';

const initialState: DiagnosticsState = {
  hostIp: 'browser-host.local',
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
};

beforeEach(() => {
  diagnostics.set({ ...initialState });
  vi.spyOn(diagnostics, 'start').mockImplementation(() => undefined);
  vi.spyOn(diagnostics, 'stop').mockImplementation(() => undefined);
});

afterEach(() => {
  vi.restoreAllMocks();
  diagnostics.set({ ...initialState });
});

describe('Diagnostics', () => {
  test('renders host IP, egress IP, source, lease age, tunnel, and readiness', () => {
    diagnostics.set({
      ...initialState,
      hostIp: '192.168.1.10',
      egressIp: '203.0.113.42',
      egressSource: 'warp',
      leaseAgeSeconds: 65,
      egressStatus: 'ok',
      tunnel: true,
      ready: true,
      readiness: 'ok',
      searching: true,
    });
    render(Diagnostics);

    expect(screen.getByRole('heading', { name: 'Diagnostics' })).toBeInTheDocument();
    expect(screen.getByText('Host IP')).toBeInTheDocument();
    expect(screen.getByText('192.168.1.10')).toBeInTheDocument();
    expect(screen.getByText('Egress IP')).toBeInTheDocument();
    expect(screen.getByText('203.0.113.42')).toBeInTheDocument();
    expect(screen.getByText('warp')).toBeInTheDocument();
    expect(screen.getByText('1m 5s')).toBeInTheDocument();
    expect(screen.getByText('Active')).toBeInTheDocument();
    expect(screen.getByText('ok')).toBeInTheDocument();
    expect(screen.getByText('Searching')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  test('renders a red alert when direct_egress is true', async () => {
    diagnostics.set({
      ...initialState,
      hostIp: '192.168.1.10',
      egressIp: '198.51.100.7',
      egressSource: 'manual',
      egressStatus: 'degraded',
      directEgress: true,
      tunnel: true,
      readiness: 'degraded',
    });
    render(Diagnostics);

    const alert = screen.getByRole('alert');
    expect(alert).toHaveClass('direct-egress-alert');
    expect(alert).toHaveTextContent('Direct egress detected');
    expect(screen.getByText('degraded')).toBeInTheDocument();

    diagnostics.update((state) => ({ ...state, directEgress: false }));
    await tick();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  test('renders degraded 503 state quietly without console errors', async () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    diagnostics.set({
      ...initialState,
      readiness: 'degraded',
      egressStatus: 'degraded',
      tunnel: true,
      error: null,
    });
    render(Diagnostics);
    await tick();

    expect(screen.getByText('degraded')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(consoleError).not.toHaveBeenCalled();
  });

  test('starts polling on mount and stops on unmount', () => {
    const start = vi.spyOn(diagnostics, 'start');
    const stop = vi.spyOn(diagnostics, 'stop');
    const { unmount } = render(Diagnostics);

    expect(start).toHaveBeenCalledTimes(1);
    unmount();
    expect(stop).toHaveBeenCalledTimes(1);
  });
});
