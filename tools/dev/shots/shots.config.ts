// Written by `dev shots` as web/.dev-shots.config.ts (next to the real
// config, so every relative path in it still holds). One Chromium project.
import base from './playwright.config.ts'

export default {
  ...base,
  testDir: './.dev',
  testMatch: 'shots.spec.ts',
  reporter: 'line',
  retries: 0,
  projects: [{ name: 'shots', use: { ...base.projects![0].use } }],
}
