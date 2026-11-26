import { defineConfig, devices } from '@playwright/test'

// Runs against the built binary (make build), which serves the embedded web
// app. Every story's acceptance tests run in both projects (AD-26).
const port = Number(process.env.NUCLEUS_E2E_PORT ?? 7071)
const baseURL = `http://127.0.0.1:${port}`
const dataDir = '../test-results/e2e-data'

export default defineConfig({
  testDir: './e2e',
  outputDir: '../test-results/playwright',
  reporter: [['list'], ['html', { outputFolder: '../playwright-report', open: 'never' }]],
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  use: { baseURL, trace: 'retain-on-failure' },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'phone-touch', use: { ...devices['Pixel 7'] } },
  ],
  webServer: {
    command: `rm -rf ${dataDir} && ../bin/nucleus serve --data ${dataDir} --listen 127.0.0.1:${port}`,
    url: `${baseURL}/healthz`,
    reuseExistingServer: false,
    timeout: 30_000,
    stdout: 'ignore',
    stderr: 'pipe',
  },
})
