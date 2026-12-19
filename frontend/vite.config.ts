/**
 * @file vite.config.ts
 * @description Vite for Reel's app: React, TanStack Router's file routes, the PWA (precache the shell; never the
 * API, streams or pictures) and the dev proxy to the Go server on :3014.
 */
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { TanStackRouterVite } from '@tanstack/router-plugin/vite';
import { VitePWA } from 'vite-plugin-pwa';
import { resolve } from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath, URL } from 'node:url';

const __dirname = fileURLToPath(new URL('.', import.meta.url));
const apiUrl = process.env.API_URL || 'http://localhost:3014';

if (!process.env.VITE_APP_VERSION || process.env.VITE_APP_VERSION === 'dev') {
  try {
    process.env.VITE_APP_VERSION = readFileSync(resolve(__dirname, '../VERSION'), 'utf8').trim();
  } catch {
    // The Docker stage copies only frontend/.
  }
}

const proxy = Object.fromEntries(['/v1', '/api', '/health', '/images', '/stream'].map((p) => [p, { target: apiUrl, changeOrigin: true }]));

export default defineConfig({
  plugins: [
    react(),
    TanStackRouterVite(),
    VitePWA({
      strategies: 'generateSW',
      registerType: 'autoUpdate',
      manifest: false,
      workbox: {
        globPatterns: ['**/*.{js,css,html,svg,woff2}'],
        maximumFileSizeToCacheInBytes: 4 * 1024 * 1024,
        navigateFallbackDenylist: [/^\/v1\//, /^\/api\//, /^\/health/, /^\/images\//, /^\/stream\//, /^\/manifest\.json$/],
        runtimeCaching: [
          {
            urlPattern: /\/images\/w(92|154|185|300|342|500)\//,
            handler: 'CacheFirst',
            options: { cacheName: 'posters', expiration: { maxEntries: 1500, maxAgeSeconds: 60 * 24 * 60 * 60 }, cacheableResponse: { statuses: [200] } },
          },
        ],
      },
      devOptions: { enabled: false },
    }),
  ],
  resolve: {
    alias: {
      '@': resolve(__dirname, './src'),
      '@frameer': resolve(__dirname, './src/frameer/src'),
    },
  },
  server: { host: process.env.VITE_HOST || 'localhost', port: 3004, strictPort: true, proxy },
  build: { outDir: 'dist', sourcemap: true },
});
