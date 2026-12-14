import { defineConfig, devices } from '@playwright/test'

// Runs against the built binary (make build), which serves the embedded web
// app. Every story's acceptance tests run in the desktop and phone projects
// (AD-26), and again in Firefox and WebKit.
const port = Number(process.env.NUCLEUS_E2E_PORT ?? 7071)
const baseURL = `http://127.0.0.1:${port}`
const dataDir = process.env.NUCLEUS_E2E_DATA_DIR ?? '../test-results/e2e-data'
// The shared server starts with root's password from the environment; specs
// that need a first start (setup token) or their own rate limiter start a
// fresh server (e2e/fresh-server.ts).
export const E2E_ROOT_PASSWORD = 'e2e-root-password'
const authState = '../test-results/e2e-auth.json'

export default defineConfig({
  testDir: './e2e',
  outputDir: '../test-results/playwright',
  reporter: [['list'], ['html', { outputFolder: '../playwright-report', open: 'never' }]],
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  // Signed in as root on the shared server (e2e/global-setup.ts).
  globalSetup: './e2e/global-setup.ts',
  use: { baseURL, trace: 'retain-on-failure', storageState: authState },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'phone-touch', use: { ...devices['Pixel 7'] } },
    // Cross-engine desktop runs (FEN-32). Tests that need a Chromium-only
    // API skip themselves there with chromiumOnly(), naming the reason.
    // Firefox renders slower under the full parallel run on one shared
    // server; its assertions get 10 s instead of the default 5 s.
    { name: 'firefox', use: { ...devices['Desktop Firefox'] }, expect: { timeout: 10_000 } },
    // WebKit page routing cannot intercept requests from a controlled page.
    // The PWA spec explicitly allows the worker for its lifecycle checks.
    { name: 'webkit', use: { ...devices['Desktop Safari'], serviceWorkers: 'block' } },
  ],
  webServer: {
    command: `rm -rf ${dataDir} && ../bin/nucleus serve --data ${dataDir} --listen 127.0.0.1:${port}`,
    url: `${baseURL}/healthz`,
    env: { NUCLEUS_ROOT_PASSWORD: E2E_ROOT_PASSWORD },
    reuseExistingServer: false,
    timeout: 30_000,
    stdout: 'ignore',
    stderr: 'pipe',
  },
})
