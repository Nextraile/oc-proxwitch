import { svelte } from '@sveltejs/vite-plugin-svelte';
import { svelteTesting } from '@testing-library/svelte/vite';
import { loadEnv } from 'vite';
import { defineConfig } from 'vitest/config';

function positivePort(value: string | undefined, fallback: number): number {
  const parsed = Number.parseInt(value ?? '', 10);
  return Number.isInteger(parsed) && parsed > 0 && parsed <= 65535 ? parsed : fallback;
}

export default defineConfig(({ mode }) => {
  const rootEnv = loadEnv(mode, '..', '');
  const readEnv = (name: string): string | undefined => {
    const value = rootEnv[name]?.trim();
    return value ? value : undefined;
  };
  const backendPort = positivePort(readEnv('ROTATOR_PORT'), 8787);
  const frontendPort = positivePort(readEnv('FRONTEND_PORT'), 5173);
  const proxyTarget = readEnv('VITE_API_PROXY_TARGET') ?? `http://localhost:${backendPort}`;

  return {
    plugins: [svelte(), svelteTesting()],
    server: {
      port: frontendPort,
      strictPort: true,
      proxy: {
        '/api': {
          target: proxyTarget,
          changeOrigin: true,
        },
        '/health': {
          target: proxyTarget,
          changeOrigin: true,
        },
        '/usage': {
          target: proxyTarget,
          changeOrigin: true,
        },
      },
    },
    test: {
      environment: 'jsdom',
      setupFiles: ['./src/test/setup.ts'],
      include: ['src/**/*.test.ts'],
    },
  };
});
