import { defineConfig } from '@playwright/test'

// Runs against a running KubeLab (API + built frontend), e.g. `docker compose up`.
// E2E_BASE_URL defaults to http://localhost:8777.
export default defineConfig({
  testDir: './e2e',
  timeout: 120_000,
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:8777',
    viewport: { width: 1400, height: 900 },
    launchOptions: process.env.PLAYWRIGHT_CHROMIUM_PATH ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_PATH } : {},
    trace: 'retain-on-failure',
  },
})
