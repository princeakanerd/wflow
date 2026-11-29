import { defineConfig } from '@playwright/test';
import os from 'node:os';
import path from 'node:path';

// End-to-end tests run against the real stack: the Go API serving the built
// web app (PEHLI_WEB_DIR) on its own port with a fresh database per run.
// Uses the locally installed Microsoft Edge or Chrome, so no browser download.
const port = 8790;
const db = path.join(os.tmpdir(), `pehli-e2e-${process.pid}-${Date.now()}.sqlite`);
const channel = process.env.PW_CHANNEL ?? (process.platform === 'win32' ? 'msedge' : 'chrome');

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? 'github' : [['list']],
  timeout: 45_000,
  expect: { timeout: 8_000 },
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    channel,
    // Silence media elements and Web Audio; speech synthesis is silenced
    // in e2e/fixtures.ts, where it is also recorded for assertions.
    launchOptions: { args: ['--mute-audio'] },
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    reducedMotion: 'reduce',
    locale: 'en-IN',
    timezoneId: 'Asia/Kolkata',
  },
  projects: [
    { name: 'desktop', use: { viewport: { width: 1440, height: 900 } }, testIgnore: /mobile.spec.ts/ },
    { name: 'mobile', use: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }, testMatch: /mobile\.spec\.ts/ },
  ],
  webServer: {
    command: 'go run ./cmd/pehli-saans',
    cwd: '../backend',
    url: `http://127.0.0.1:${port}/health`,
    reuseExistingServer: false,
    timeout: 180_000,
    env: {
      PEHLI_PORT: String(port),
      PEHLI_DB: db,
      PEHLI_WEB_DIR: path.resolve('dist'),
      PEHLI_SWEEP_SECONDS: '1',
      PEHLI_LOG_LEVEL: 'warn',
      PEHLI_ESPEAK_PATH: 'off',
      PEHLI_MACOS_SAY: 'off', // keep speech in the browser, where tests record it silently
    },
  },
});
