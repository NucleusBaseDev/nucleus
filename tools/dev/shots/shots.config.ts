// Written by `dev shots` as web/.dev-shots.config.ts (next to the real
// config, so every relative path in it still holds). One Chromium project.
import base from './playwright.config.ts'

export default {
  ...base,
  testDir: './.dev',
  testMatch: 'shots.spec.ts',
  // The JSON report is what `dev log shots` reads failures from.
  reporter: [['line'], ['json', { outputFile: `${process.env.NUCLEUS_E2E_OUT}/e2e.json` }]],
  retries: 0,
  projects: [{ name: 'shots', use: { ...base.projects![0].use } }],
}
