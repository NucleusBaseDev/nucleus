import { test as base, type Locator, type Page } from '@playwright/test'

/**
 * The `test` every spec uses: it fails a test whose pages hit a
 * Content-Security-Policy violation (AD-33), whether the browser reports it
 * as a `securitypolicyviolation` event or as a console error.
 */
export const test = base.extend<{ cspGuard: void }>({
  cspGuard: [
    async ({ context }, use, testInfo) => {
      const violations: string[] = []
      await context.exposeBinding('__nucleusCSPViolation', (_source, v: string) => {
        violations.push(v)
      })
      await context.addInitScript(() => {
        document.addEventListener(
          'securitypolicyviolation',
          (e) => {
            const report = (window as unknown as { __nucleusCSPViolation?: (v: string) => void }).__nucleusCSPViolation
            report?.(`${e.effectiveDirective} blocked ${e.blockedURI || '(inline)'} on ${e.documentURI} (${e.sourceFile}:${e.lineNumber})`)
          },
          true,
        )
      })
      const watch = (p: Page) =>
        p.on('console', (m) => {
          if (m.type() === 'error' && /Content Security Policy/i.test(m.text())) violations.push(m.text())
        })
      context.pages().forEach(watch)
      context.on('page', watch)
      await use()
      if (violations.length > 0) {
        testInfo.annotations.push({ type: 'csp', description: violations.join('\n') })
      }
      base.expect(violations, 'Content-Security-Policy violations').toEqual([])
    },
    { auto: true },
  ],
})

// A worker that takes control after navigation can bypass page.route. Keep the
// worker in ordinary tests and give network fakes a direct path to Playwright.
export const routedTest = test.extend({ serviceWorkers: 'block' })

export { expect } from '@playwright/test'
export type { APIRequestContext, Page } from '@playwright/test'

/**
 * Skips the rest of a test outside Chromium (FEN-32). Use it only for
 * Chromium-only APIs (CDP, clipboard permissions, Chromium's keepalive and
 * beforeunload behaviour, the latency budget), with the reason.
 */
export function chromiumOnly(page: Page, reason: string) {
  base.skip(page.context().browser()?.browserType().name() !== 'chromium', `Chromium only: ${reason}`)
}

/**
 * Skips the rest of a test in one engine (FEN-32), naming why: a test-tool
 * limit there, or a recorded engine difference still open.
 */
export function skipIn(page: Page, engine: 'firefox' | 'webkit', reason: string) {
  base.skip(page.context().browser()?.browserType().name() === engine, `${engine}: ${reason}`)
}

/** Use the project's actual input device, even when a test resizes its viewport. */
export function activate(target: Locator) {
  return test.info().project.use.hasTouch ? target.tap() : target.click()
}
