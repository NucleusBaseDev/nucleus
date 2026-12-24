import { defineConfig, devices } from '@playwright/test'
import { fileURLToPath } from 'node:url'

// Runs against the built binary (make build), which serves the embedded web
// app. Every test runs in the desktop and phone projects (AD-26). Firefox and
// WebKit run the key flows (@key-flow: sign in, create and edit a page, create
// and edit an issue, move a card on the board, search) and the tests that
// exist because of a bug in that browser (@firefox, @webkit). An untagged test
// can still be run there by naming it: dev e2e <spec>:<line> --project firefox.
const port = Number(process.env.NUCLEUS_E2E_PORT ?? 7071)
const baseURL = `http://127.0.0.1:${port}`
// The dev tool gives each run its own folder (AIO-22), so two runs from one
// checkout never clear or rewrite each other's traces, data or session.
const out = process.env.NUCLEUS_E2E_OUT ?? '../test-results'
const dataDir = process.env.NUCLEUS_E2E_DATA_DIR ?? `${out}/e2e-data`
// The shared server starts with root's password from the environment; specs
// that need a first start (setup token) or their own rate limiter start a
// fresh server (e2e/fresh-server.ts).
export const E2E_ROOT_PASSWORD = 'e2e-root-password'
const authState = `${out}/e2e-auth.json`
// The binary from the build gate (bin/nucleus.exe on Windows), as an
// absolute native path so cmd.exe and sh both run it.
export const nucleusBin = fileURLToPath(
  new URL(`../bin/nucleus${process.platform === 'win32' ? '.exe' : ''}`, import.meta.url),
)
// Empties the data dir with Node rather than `rm -rf`, which cmd.exe lacks.
const clearData = `node -e "require('node:fs').rmSync(process.argv[1], { recursive: true, force: true })" "${dataDir}"`

// The dev tool sets NUCLEUS_E2E_ANY_TEST when the tests and browsers are named.
const tagged = (engine: 'firefox' | 'webkit') =>
  process.env.NUCLEUS_E2E_ANY_TEST ? undefined : new RegExp(`@key-flow\\b|@${engine}\\b`)

export default defineConfig({
  testDir: './e2e',
  outputDir: `${out}/playwright`,
  // The JSON report is what dev ci reads a failed CI run from (AIO-18); the
  // dev tool's own runs pass --reporter=json instead.
  reporter: [
    ['list'],
    ['html', { outputFolder: '../playwright-report', open: 'never' }],
    ['json', { outputFile: `${out}/e2e.json` }],
  ],
  forbidOnly: !!process.env.CI,
  // A loaded machine slows every engine, desktop Chromium included (FEN-144,
  // FEN-148): the page can still be on "Loading" past the 30 s and 5 s
  // defaults. Firefox and WebKit below get 15 s for assertions.
  timeout: 60_000,
  expect: { timeout: 10_000 },
  retries: process.env.CI ? 1 : 0,
  // Signed in as root on the shared server (e2e/global-setup.ts).
  globalSetup: './e2e/global-setup.ts',
  use: { baseURL, trace: 'retain-on-failure', storageState: authState },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'phone-touch', use: { ...devices['Pixel 7'] } },
    // Cross-engine desktop runs (FEN-32) of the tagged tests. Tests that need
    // a Chromium-only API skip themselves there with chromiumOnly(), naming the reason.
    // Firefox and WebKit render slower than Chromium under the full parallel
    // run on one shared server, whose KB tree grows to hundreds of rows as
    // the run goes, and a loaded machine slows them further. Their
    // assertions get 15 s instead of the global 10 s and every project's tests 60 s
    // instead of 30 s, so a page still on "Loading" (FEN-145, 153, 157, 180,
    // 184, 185) doesn't make a test flaky.
    {
      name: 'firefox',
      grep: tagged('firefox'),
      use: {
        ...devices['Desktop Firefox'],
        // Firefox answers hover and pointer media queries from the hardware,
        // and Windows reports no mouse in an SSH session or with none
        // connected. Always report one that is fine (2) and hovers (4)
        // (FEN-209).
        launchOptions: {
          firefoxUserPrefs: { 'ui.primaryPointerCapabilities': 6, 'ui.allPointerCapabilities': 6 },
        },
      },
      expect: { timeout: 15_000 },
    },
    // WebKit page routing cannot intercept requests from a controlled page.
    // The PWA spec explicitly allows the worker for its lifecycle checks.
    {
      name: 'webkit',
      grep: tagged('webkit'),
      use: {
        ...devices['Desktop Safari'],
        serviceWorkers: 'block',
        // On macOS the trace's filmstrip captures each WebKit frame on the
        // browser's main thread, through the window server, and every command
        // waits behind it: one browser could turn 10 times slower or more and
        // time out test after test (FEN-41, 204, 205, 207, 208). The trace
        // keeps its DOM snapshots, network and console.
        trace: { mode: 'retain-on-failure', screenshots: process.platform !== 'darwin' },
      },
      expect: { timeout: 15_000 },
    },
  ],
  webServer: {
    command: `${clearData} && "${nucleusBin}" serve --data "${dataDir}" --listen 127.0.0.1:${port}`,
    url: `${baseURL}/healthz`,
    env: { NUCLEUS_ROOT_PASSWORD: E2E_ROOT_PASSWORD },
    reuseExistingServer: false,
    timeout: 30_000,
    stdout: 'ignore',
    stderr: 'pipe',
  },
})
