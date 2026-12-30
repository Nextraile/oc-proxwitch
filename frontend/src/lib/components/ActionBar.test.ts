import { fireEvent, render, screen } from '@testing-library/svelte';
import { describe, expect, test, vi } from 'vitest';
import ActionBar from './ActionBar.svelte';

describe('ActionBar', () => {
  test('invokes rotate and purge callbacks', async () => {
    const onRotate = vi.fn();
    const onPurgeAll = vi.fn();
    render(ActionBar, { props: { onRotate, onPurgeAll } });

    await fireEvent.click(screen.getByRole('button', { name: 'Rotate now' }));
    await fireEvent.click(screen.getByRole('button', { name: 'Purge all' }));

    expect(onRotate).toHaveBeenCalledTimes(1);
    expect(onPurgeAll).toHaveBeenCalledTimes(1);
  });

  test('disables busy actions and marks aria-busy', () => {
    const onRotate = vi.fn();
    const onPurgeAll = vi.fn();
    render(ActionBar, {
      props: { onRotate, onPurgeAll, rotating: true, purging: true },
    });

    const rotate = screen.getByRole('button', { name: 'Rotate now' });
    const purge = screen.getByRole('button', { name: 'Purge all' });
    expect(rotate).toBeDisabled();
    expect(rotate).toHaveAttribute('aria-busy', 'true');
    expect(purge).toBeDisabled();
    expect(purge).toHaveAttribute('aria-busy', 'true');
  });

  test('renders only provided actions', () => {
    render(ActionBar, { props: { onRotate: vi.fn() } });

    expect(screen.getByRole('group', { name: 'Dashboard actions' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Rotate now' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Purge all' })).not.toBeInTheDocument();
  });
});
