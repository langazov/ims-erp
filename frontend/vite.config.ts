import { fileURLToPath } from 'node:url';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vitest/config';

export default defineConfig({
  plugins: [svelte()],
  publicDir: 'static',
  resolve: {
    alias: {
      $lib: fileURLToPath(new URL('./src/lib', import.meta.url)),
      $components: fileURLToPath(new URL('./src/lib/shared/components', import.meta.url))
    },
    // Load Svelte's browser build in tests, where Vite would otherwise pick the server one
    conditions: process.env.VITEST ? ['browser'] : undefined
  },
  server: {
    port: 5173,
    host: true
  },
  test: {
    include: ['src/**/*.{test,spec}.{js,ts}'],
    environment: 'jsdom',
    setupFiles: ['src/test-setup.ts'],
    globals: true
  }
});
