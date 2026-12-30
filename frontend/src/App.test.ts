import { render, screen } from '@testing-library/svelte';
import { expect, test } from 'vitest';
import App from './App.svelte';

test('renders the dashboard shell', () => {
  render(App);
  expect(screen.getByRole('heading', { name: 'IP Rotator' })).toBeInTheDocument();
});
