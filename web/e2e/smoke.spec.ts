import { expect, test } from '@playwright/test'
import { openRail } from './kb-helpers.ts'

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
    await expect(page.getByTestId('logo-mark').first()).toBeVisible()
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
