import { defineConfig } from '@playwright/test'
import { e2ePort, host } from './ctxconfig'

// Playwright config for Context Forge e2e tests.
// The webServer target builds the Go binary and starts `ctxforge serve` on a
// loopback port so the tests run against the embedded SPA + real API. The port
// comes from the shared root ctxforge.config.json (see ctxconfig.ts),
// overridable with CTXFORGE_E2E_PORT.

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: 30_000,
  expect: { timeout: 10_000 },
  reporter: 'list',
  use: {
    baseURL: `http://${host}:${e2ePort}`,
    headless: true,
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure'
  },
  projects: [{ name: 'chromium', use: { browserName: 'chromium' } }],
  webServer: {
    command: `go build -o /tmp/ctxforge-e2e ./cmd/ctxforge && /tmp/ctxforge-e2e serve --host ${host} --port ${e2ePort}`,
    cwd: '../',
    port: e2ePort,
    timeout: 60_000,
    reuseExistingServer: !process.env.CI
  }
})
