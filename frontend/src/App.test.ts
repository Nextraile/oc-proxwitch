import { render, screen } from '@testing-library/svelte';
import { afterEach, describe, expect, test, vi } from 'vitest';
import App from './App.svelte';
import { dashboardSync } from './lib/stores/sync';

afterEach(() => {
  vi.restoreAllMocks();
});

describe('App', () => {
  test('mounts the dashboard page and owns sync cleanup', () => {
    const cleanup = vi.fn();
    const start = vi.spyOn(dashboardSync, 'start').mockReturnValue(cleanup);

    const { unmount } = render(App);

    expect(screen.getByRole('heading', { name: 'IP Rotator' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Gateway status' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Burned IPs' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Recent rotations' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Diagnostics' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Usage' })).toBeInTheDocument();
    expect(start).toHaveBeenCalledTimes(1);
    unmount();
    expect(cleanup).toHaveBeenCalledTimes(1);
  });
});
