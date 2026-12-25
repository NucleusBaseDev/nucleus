import { storybookTest } from '@storybook/addon-vitest/vitest-plugin'
import { playwright } from '@vitest/browser-playwright'
import { defineConfig } from 'vitest/config'
import app from './vite.config.ts'

/** Every story in Chromium in one theme: `vitest run --project stories-dark`. */
const stories = (theme: 'light' | 'dark') => ({
  extends: true as const,
  plugins: [storybookTest({ configDir: '.storybook', initialGlobals: { theme } })],
  // Finds every dependency before the first story: one that Vite meets later reloads the tests.
  optimizeDeps: { entries: ['src/main.tsx', 'src/**/*.stories.tsx'] },
  test: {
    name: `stories-${theme}`,
    setupFiles: ['./.storybook/storyChecks.ts'],
    // After the unit tests: browsers beside them would make their timeouts fail.
    sequence: { groupOrder: 1 },
    provide: { storyTheme: theme },
    browser: { enabled: true, headless: true, provider: playwright({ contextOptions: { reducedMotion: 'reduce' } }), instances: [{ browser: 'chromium' as const }] },
  },
})

export default defineConfig({
  ...app,
  // A story never reaches a real server (.storybook/server.ts answers it).
  server: {},
  test: {
    projects: [
      {
        extends: true,
        test: {
          name: 'unit',
          environment: 'jsdom',
          include: ['src/**/*.test.{ts,tsx}', 'scripts/**/*.test.ts'],
          // The contrast and outline tests read the style sheets' text.
          css: { include: [/\.css/] },
        },
      },
      // Storybook's own Run tests button gives every project of stories one name, so it gets one.
      ...(process.env.VITEST_STORYBOOK ? [stories('dark')] : [stories('light'), stories('dark')]),
    ],
    // Off unless asked for: `dev coverage` compares the total with .coverage.json.
    coverage: {
      provider: 'v8',
      include: ['src/**/*.{ts,tsx}'],
      exclude: ['src/**/*.{test,stories}.{ts,tsx}'],
      reporter: ['json-summary'],
      reportsDirectory: '../test-results/coverage',
    },
  },
})
