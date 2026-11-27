import { expect, test } from '@playwright/test'

test('healthz answers ok', async ({ request }) => {
  const res = await request.get('/healthz')
  expect(res.status()).toBe(200)
  expect(await res.json()).toEqual({ status: 'ok' })
})

// The shared server's root is signed in (global-setup.ts) and has no
// organization yet.
test('the embedded app loads and reaches the server', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible()
  await expect(page.getByTestId('server-status')).toHaveText('ok')
  await expect(page.getByTestId('account-name')).toHaveText('@root')
})

test('deep links fall back to the app', async ({ page }) => {
  await page.goto('/o/x/page/y')
  await expect(page.getByTestId('route')).toHaveText('Page y in organization x')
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
  await expect(page.getByTestId('server-status')).toHaveText('ok')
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

  test('the shell shows the Core N lockup and brand line', async ({ page }) => {
    await page.goto('/')
    await expect(page.locator('.brand').getByTestId('logo-mark')).toBeVisible()
    await expect(page.getByText('Your work has a home')).toBeVisible()
    const font = await page.getByTestId('server-status').evaluate((el) => el.ownerDocument.defaultView!.getComputedStyle(el).fontFamily)
    expect(font).toContain('monospace')
  })

  test('the frame margin applies on desktop and not on the phone layout', async ({ page }, info) => {
    await page.goto('/')
    const rect = (await page.locator('main').boundingBox())!
    const width = page.viewportSize()!.width
    if (width < 600) {
      expect(info.project.name).toBe('phone-touch')
      expect(rect.x).toBe(0)
      expect(rect.width).toBe(width)
    } else {
      expect(rect.x).toBe(14)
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
