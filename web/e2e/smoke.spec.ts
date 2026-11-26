import { expect, test } from '@playwright/test'

test('healthz answers ok', async ({ request }) => {
  const res = await request.get('/healthz')
  expect(res.status()).toBe(200)
  expect(await res.json()).toEqual({ status: 'ok' })
})

test('the embedded app loads and reaches the server', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Nucleus' })).toBeVisible()
  await expect(page.getByTestId('server-status')).toHaveText('ok')
  await expect(page.getByTestId('route')).toHaveText('Welcome to Nucleus.')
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
