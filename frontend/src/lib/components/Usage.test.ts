import { render, screen } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import Usage from './Usage.svelte';
import { usage, type UsageState } from '../stores/usage';

const initialState: UsageState = {
  windowSeconds: 0,
  generatedAt: null,
  today: { promptTokens: 0, completionTokens: 0, totalTokens: 0, requests: 0 },
  byModel: [],
  recent: { windowSeconds: 0, totalTokens: 0, requests: 0, tokensPerSecond: 0 },
  loading: false,
  error: null,
};

beforeEach(() => {
  usage.set({ ...initialState });
  vi.spyOn(usage, 'start').mockImplementation(() => undefined);
  vi.spyOn(usage, 'stop').mockImplementation(() => undefined);
  vi.spyOn(usage, 'cancel').mockImplementation(() => undefined);
});

afterEach(() => {
  vi.restoreAllMocks();
  usage.set({ ...initialState });
});

describe('Usage', () => {
  test('renders today totals, recent throughput, and per-model breakdown', () => {
    usage.set({
      ...initialState,
      windowSeconds: 300,
      generatedAt: '2025-03-10T15:04:05Z',
      today: { promptTokens: 111, completionTokens: 222, totalTokens: 333, requests: 7 },
      byModel: [
        { model: 'alpha', promptTokens: 40, completionTokens: 60, totalTokens: 100, requests: 1 },
        { model: 'beta', promptTokens: 71, completionTokens: 162, totalTokens: 233, requests: 6 },
      ],
      recent: { windowSeconds: 300, totalTokens: 444, requests: 9, tokensPerSecond: 12.5 },
    });
    render(Usage);

    expect(screen.getByRole('heading', { name: 'Usage' })).toBeInTheDocument();
    expect(screen.getByText('Today total')).toBeInTheDocument();
    expect(screen.getByText('333')).toBeInTheDocument();
    expect(screen.getByText('111')).toBeInTheDocument();
    expect(screen.getByText('222')).toBeInTheDocument();
    expect(screen.getByText('7')).toBeInTheDocument();
    expect(screen.getByText('300s')).toBeInTheDocument();
    expect(screen.getByText('444')).toBeInTheDocument();
    expect(screen.getByText('9')).toBeInTheDocument();
    expect(screen.getByText('12.5 tok/s')).toBeInTheDocument();

    const alphaRow = screen.getByRole('row', { name: /alpha/ });
    const betaRow = screen.getByRole('row', { name: /beta/ });
    expect(alphaRow.compareDocumentPosition(betaRow)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(alphaRow).toHaveTextContent('alpha40601001');
    expect(betaRow).toHaveTextContent('beta711622336');
    expect(screen.queryByText('No token usage yet')).not.toBeInTheDocument();
  });

  test('renders empty state and quiet error state without console errors', () => {
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const { unmount } = render(Usage);
    expect(screen.getByText('No token usage yet')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    unmount();

    usage.set({ ...initialState, error: 'usage endpoint unavailable' });
    render(Usage);
    expect(screen.getByRole('alert')).toHaveTextContent(
      'Usage unavailable: usage endpoint unavailable',
    );
    expect(consoleError).not.toHaveBeenCalled();
  });

  test('starts polling on mount and stops/cancels on unmount', () => {
    const start = vi.spyOn(usage, 'start');
    const stop = vi.spyOn(usage, 'stop');
    const cancel = vi.spyOn(usage, 'cancel');
    const { unmount } = render(Usage);

    expect(start).toHaveBeenCalledTimes(1);
    unmount();
    expect(stop).toHaveBeenCalledTimes(1);
    expect(cancel).toHaveBeenCalledTimes(1);
  });
});
