/**
 * @file vitest.config.ts
 * @description Vitest config: jsdom, globals, same aliases as Vite.
 * Modelled on Drift's frontend/vitest.config.ts.
 */
import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import { resolve } from 'node:path';
import { fileURLToPath, URL } from 'node:url';

const __dirname = fileURLToPath(new URL('.', import.meta.url));

export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    setupFiles: ['./vitest.setup.ts'],
    include: ['src/**/*.{test,spec}.{ts,tsx}'],
    exclude: ['node_modules', 'dist', 'e2e', 'src/frameer/**'],
    globals: true,
    css: true,
    testTimeout: 10000,
    pool: 'forks',
    coverage: {
      provider: 'v8',
      reporter: ['text', 'json', 'html'],
      reportsDirectory: './coverage',
      exclude: ['node_modules/', 'dist/', 'e2e/', '**/*.d.ts', 'src/routeTree.gen.ts', 'src/main.tsx', 'src/routes/**', 'src/frameer/**'],
    },
  },
  resolve: {
    alias: {
      '@': resolve(__dirname, './src'),
      '@frameer': resolve(__dirname, './src/frameer/src'),
    },
  },
});
