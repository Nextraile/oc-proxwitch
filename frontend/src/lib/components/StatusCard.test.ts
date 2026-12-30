import { fireEvent, render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { rotations } from '../stores/rotations';
import { status } from '../stores/status';
import StatusCard from './StatusCard.svelte';

function resetStores() {
  status.set({
    activeIp: null,
    egressSource: 'unknown',
    uptimeSeconds: 0,
    searching: false,
    currentRotationId: null,
    loading: false,
    error: null,
  });
  rotations.set({ items: [], loading: false, error: null });
}

beforeEach(() => resetStores());
afterEach(() => {
  vi.restoreAllMocks();
  resetStores();
});

describe('StatusCard', () => {
  test('renders the empty state with no active IP', () => {
    render(StatusCard);

    expect(screen.getByRole('heading', { name: 'Gateway status' })).toBeInTheDocument();
    expect(screen.getByText('No active IP yet')).toBeInTheDocument();
    expect(screen.getByText('unknown')).toBeInTheDocument();
    expect(screen.getByText('0s')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Rotate now' })).toBeEnabled();
  });

  test('renders status values and updates from the store', async () => {
    status.set({
      activeIp: '203.0.113.10',
      egressSource: 'warp',
      uptimeSeconds: 65,
      searching: false,
      currentRotationId: null,
      loading: false,
      error: null,
    });
    render(StatusCard);

    expect(screen.getByText('203.0.113.10')).toBeInTheDocument();
    expect(screen.getByText('warp')).toBeInTheDocument();
    expect(screen.getByText('1m 5s')).toBeInTheDocument();

    status.update((state) => ({ ...state, activeIp: '203.0.113.20' }));
    await tick();
    expect(screen.getByText('203.0.113.20')).toBeInTheDocument();
  });

  test('Rotate now calls rotateNow and shows optimistic in-flight state', async () => {
    const rotateNow = vi.spyOn(rotations, 'rotateNow').mockImplementation(async () => {
      rotations.update((state) => ({ ...state, loading: true }));
    });
    render(StatusCard);

    await fireEvent.click(screen.getByRole('button', { name: 'Rotate now' }));

    expect(rotateNow).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('button', { name: 'Rotate now' })).toBeDisabled();
    expect(screen.getByRole('status')).toHaveTextContent('Rotation requested');
  });

  test('disables rotate while searching and shows errors', () => {
    status.set({
      activeIp: null,
      egressSource: 'unknown',
      uptimeSeconds: 0,
      searching: true,
      currentRotationId: 'rotation-1',
      loading: false,
      error: 'status failed',
    });
    render(StatusCard);

    expect(screen.getByRole('button', { name: 'Rotate now' })).toBeDisabled();
    expect(screen.getByRole('status')).toHaveTextContent('Rotation in progress');
    expect(screen.getByRole('alert')).toHaveTextContent('status failed');
  });
});
