import { render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { afterEach, beforeEach, describe, expect, test } from 'vitest';
import { rotations, type RotationItem } from '../stores/rotations';
import RotationList from './RotationList.svelte';

const succeeded: RotationItem = {
  id: 'rotation-1',
  trigger: 'manual',
  status: 'succeeded',
  attempts: 2,
  activeIpBefore: '203.0.113.1',
  activeIpAfter: '203.0.113.2',
  startedAt: '2025-01-01T12:00:00Z',
  completedAt: '2025-01-01T12:00:02Z',
  note: 'initial swap',
  error: null,
};

function resetStore() {
  rotations.set({ items: [], loading: false, error: null });
}

beforeEach(() => resetStore());
afterEach(() => resetStore());

describe('RotationList', () => {
  test('renders empty state and loading state', () => {
    const { unmount } = render(RotationList);
    expect(screen.getByRole('heading', { name: 'Recent rotations' })).toBeInTheDocument();
    expect(screen.getByText('No rotations yet')).toBeInTheDocument();
    unmount();

    rotations.set({ items: [], loading: true, error: null });
    render(RotationList);
    expect(screen.getByRole('status')).toHaveTextContent('Loading rotations');
  });

  test('renders rotation details and updates live', async () => {
    rotations.set({ items: [succeeded], loading: false, error: null });
    render(RotationList);

    expect(screen.getByText('rotation-1')).toBeInTheDocument();
    expect(screen.getByText('succeeded')).toBeInTheDocument();
    expect(screen.getByText('manual')).toBeInTheDocument();
    expect(screen.getByText('attempts: 2')).toBeInTheDocument();
    expect(screen.getByText('203.0.113.1')).toBeInTheDocument();
    expect(screen.getByText('203.0.113.2')).toBeInTheDocument();
    expect(screen.getByText('initial swap')).toBeInTheDocument();

    rotations.update((state) => ({
      ...state,
      items: [
        {
          id: 'rotation-2',
          trigger: 'reactive',
          status: 'searching',
          attempts: 1,
          activeIpBefore: null,
          activeIpAfter: null,
          startedAt: '2025-01-01T12:05:00Z',
          completedAt: null,
          note: null,
          error: null,
        },
        ...state.items,
      ],
    }));
    await tick();
    expect(screen.getByText('rotation-2')).toBeInTheDocument();
    expect(screen.getByText('searching')).toBeInTheDocument();
  });

  test('renders rotation failure and store error', () => {
    rotations.set({
      items: [
        {
          ...succeeded,
          id: 'rotation-3',
          status: 'failed',
          error: { code: null, message: 'no valid candidate' },
        },
      ],
      loading: false,
      error: 'rotation list failed',
    });
    render(RotationList);

    expect(screen.getByText('failed')).toBeInTheDocument();
    expect(screen.getByText('no valid candidate')).toBeInTheDocument();
    expect(screen.getByText('rotation list failed')).toBeInTheDocument();
  });
});
