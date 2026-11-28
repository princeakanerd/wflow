/// <reference types="vitest/config" />
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type ProxyOptions } from 'vite';

// The Go API (backend/, `make run`) listens on 127.0.0.1:8787. In development
// Vite proxies API calls to it. The proxy drops the browser's Origin header so
// the API treats the dev server like its own served app (same-origin), without
// configuring PEHLI_ORIGIN and tokens. In production the API serves dist/
// itself (PEHLI_WEB_DIR), so there is no proxy.
const api = process.env.PEHLI_API ?? 'http://127.0.0.1:8787';

const proxy: ProxyOptions = {
  target: api,
  changeOrigin: true,
  configure: (p) => {
    p.on('proxyReq', (req) => req.removeHeader('origin'));
    p.on('proxyReqWs', (req) => req.removeHeader('origin'));
  },
};

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      '/api': { ...proxy, ws: true },
      '/health': proxy,
      '/ready': proxy,
      '/openapi.json': proxy,
      '/webhooks': proxy,
    },
  },
  build: {
    target: 'es2022',
    sourcemap: true,
    rollupOptions: {
      output: {
        // Keep the marketing site light: the ward app and its chart load on demand.
        manualChunks(id) {
          if (id.includes('node_modules/motion') || id.includes('node_modules/framer-motion')) return 'motion';
          if (id.includes('node_modules/react') || id.includes('node_modules/scheduler')) return 'react';
          return undefined;
        },
      },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}'],
    css: false,
  },
});
