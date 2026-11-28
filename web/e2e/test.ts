import { test as base, type Page } from '@playwright/test'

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

export { expect } from '@playwright/test'
export type { APIRequestContext, Page } from '@playwright/test'
