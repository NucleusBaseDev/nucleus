import { expect, test } from './test.ts'
import { openRail } from './kb-helpers.ts'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

test('healthz answers ok', async ({ request }) => {
  const res = await request.get('/healthz')
  expect(res.status()).toBe(200)
  expect(await res.json()).toEqual({ status: 'ok' })
})

// The shared server's root is signed in and owns the "E2E" organization
// (global-setup.ts).
test('the embedded app loads and reaches the server', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL(/\/o\/[0-9a-f-]{36}/)
  const rail = await openRail(page)
  await expect(rail.getByTestId('org-pill')).toContainText('E2E')
  await expect(rail.getByRole('button', { name: 'root (@root), account menu' })).toBeVisible()
})

test('deep links into an unknown organization say not found', async ({ page }) => {
  await page.goto('/o/x/page/y')
  await expect(page.getByTestId('route')).toHaveText('Not found or no access.')
})

test('unknown API routes return AD-18 not_found', async ({ request }) => {
  const res = await request.get('/api/v1/does-not-exist')
  expect(res.status()).toBe(404)
  expect(await res.json()).toMatchObject({ code: 'not_found' })
})

test('the app makes no external requests', async ({ page, baseURL }) => {
  const external: string[] = []
  page.on('request', (req) => {
    if (!req.url().startsWith(baseURL!) && !req.url().startsWith('data:')) external.push(req.url())
  })
  await page.goto('/')
  await expect(page.locator('main')).toBeVisible()
  await openRail(page)
  expect(external).toEqual([])
})

test.describe('design foundation', () => {
  // Chromium reports "no preference" as light (the CSS spec dropped
  // no-preference), so the dark fallback is covered by theme.test.ts.
  test('the theme follows the system', async ({ page }) => {
    await page.emulateMedia({ colorScheme: 'light' })
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    await page.emulateMedia({ colorScheme: 'dark' })
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  })

  test('a stored choice wins over the system', async ({ page }) => {
    await page.emulateMedia({ colorScheme: 'dark' })
    await page.addInitScript(() => localStorage.setItem('nucleus.theme', 'light'))
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
    const box = await page.locator('main').evaluate((el) => el.ownerDocument.defaultView!.getComputedStyle(el).backgroundColor)
    expect(box).toBe('rgb(255, 255, 255)')
  })

  test('the frame shows the Core N lockup', async ({ page }) => {
    await page.goto('/')
    const lockup = page.getByRole('img', { name: 'Nucleus' }).first()
    await expect(lockup).toBeVisible()
    await expect(lockup.locator('path.logo-n')).toHaveCount(1)
    await expect(lockup.locator('text.wordmark')).toHaveText('NUCLEUS')
    expect(await lockup.evaluate((svg) => {
      const outer = svg.getBoundingClientRect()
      const text = svg.querySelector('text')!.getBoundingClientRect()
      return text.left >= outer.left - 1 && text.right <= outer.right + 1 && text.top >= outer.top - 1 && text.bottom <= outer.bottom + 1
    })).toBe(true)
    await page.emulateMedia({ forcedColors: 'active' })
    expect(await lockup.locator('text.wordmark').evaluate((el) => getComputedStyle(el).fill)).toBe(
      await lockup.locator('path.logo-n').evaluate((el) => getComputedStyle(el).stroke),
    )
    expect(await lockup.locator('circle.logo-core').evaluate((el) => getComputedStyle(el).fill)).toBe(
      await lockup.locator('path.logo-n').evaluate((el) => getComputedStyle(el).stroke),
    )
    await expect(lockup.locator('circle.logo-halo')).toHaveCSS('display', 'none')
  })

  test('all logo reference lockups contain the mark and wordmark in one SVG', async ({ page }) => {
    const mockup = join(import.meta.dirname, '..', '..', '_bmad-output', 'planning-artifacts', 'ux-designs', 'ux-nucleus-2026-11-25', 'mockups', 'logo-n-options.html')
    await page.setContent(readFileSync(mockup, 'utf8'))
    const lockups = page.locator('.rail > svg.svg-lockup, .login > svg.svg-lockup')
    await expect(lockups).toHaveCount(32)
    for (const lockup of await lockups.all()) {
      await expect(lockup).toHaveAttribute('aria-label', 'Nucleus')
      await expect(lockup.locator('g.mk')).toHaveCount(1)
      await expect(lockup.locator('text.wm')).toHaveText('NUCLEUS')
      const fits = await lockup.evaluate((svg) => {
        const text = svg.querySelector('text')!
        const outer = svg.getBoundingClientRect()
        const inner = text.getBoundingClientRect()
        return inner.left >= outer.left - 1 && inner.right <= outer.right + 1 && inner.top >= outer.top - 1 && inner.bottom <= outer.bottom + 1
      })
      expect(fits).toBe(true)
      const referencesResolve = await lockup.evaluate((svg) => {
        const mark = svg.querySelector('g.mk')!
        if (!mark.querySelector('path, rect, circle, ellipse')) return false
        return [...mark.querySelectorAll('*')].every((element) => {
          const style = getComputedStyle(element)
          const values = [element.getAttribute('mask'), element.getAttribute('clip-path'), style.fill, style.stroke]
          return values.every((value) => {
            const id = value?.match(/url\(["']?#([^"')]+)["']?\)/)?.[1]
            return !id || !!document.getElementById(id)
          })
        })
      })
      expect(referencesResolve).toBe(true)
    }
    expect(await page.locator('.pan.l .wm').first().evaluate((el) => getComputedStyle(el).fill)).not.toBe(
      await page.locator('.pan.d .wm').first().evaluate((el) => getComputedStyle(el).fill),
    )
  })

  test('the frame margin applies on desktop and not on the phone layout', async ({ page }, info) => {
    await page.goto('/')
    await expect(page.locator('main')).toBeVisible()
    const width = page.viewportSize()!.width
    if (width < 600) {
      expect(info.project.name).toBe('phone-touch')
      const rect = (await page.locator('main').boundingBox())!
      expect(rect.x).toBe(0)
      expect(rect.width).toBe(width)
    } else {
      const rail = (await page.getByRole('navigation', { name: 'Workspace' }).boundingBox())!
      const box = (await page.locator('main').boundingBox())!
      expect(rail.x).toBe(14)
      expect(rail.width).toBe(260)
      expect(box.x).toBe(14 + 260 + 14)
    }
  })

  test('the favicon and app icon are served', async ({ request }) => {
    for (const icon of ['/favicon.svg', '/app-icon.svg']) {
      const res = await request.get(icon)
      expect(res.status()).toBe(200)
      expect(await res.text()).toContain('M13 37V11l22 26V11')
    }
  })
})
