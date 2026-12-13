import { defineConfig } from '@playwright/test'

// Playwright config for Context Forge e2e tests.
// The webServer target builds the Go binary and starts `ctxforge serve` on a
// loopback port so the tests run against the embedded SPA + real API.
const port = process.env.CTXFORGE_E2E_PORT || 7718

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: 30_000,
  expect: { timeout: 10_000 },
  reporter: 'list',
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    headless: true,
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure'
  },
  projects: [
    { name: 'chromium', use: { browserName: 'chromium' } }
  ],
  webServer: {
    command: `go build -o /tmp/ctxforge-e2e ./cmd/ctxforge && /tmp/ctxforge-e2e serve --host 127.0.0.1 --port ${port}`,
    cwd: '../',
    port: Number(port),
    timeout: 60_000,
    reuseExistingServer: !process.env.CI
  }
})
