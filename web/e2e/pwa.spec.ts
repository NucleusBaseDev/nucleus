import { v7 as uuidv7 } from 'uuid'
import { routedTest as routedFreshTest, signInForm } from './fresh-server.ts'
import { cmd, firstOrg } from './kb-helpers.ts'
import { activate, expect, routedTest, test } from './test.ts'

const workerTest = test.extend({ serviceWorkers: 'allow' })

workerTest('home-screen metadata launches the authenticated app and caches only shell assets', async ({ page }) => {
  const response = await page.request.get('/manifest.webmanifest')
  expect(response.headers()['content-type']).toContain('application/manifest+json')
  const manifest = await response.json()
  expect(manifest).toMatchObject({ name: 'Nucleus', start_url: '/', scope: '/', display: 'standalone' })
  expect(manifest.icons.map((icon: { sizes: string }) => icon.sizes)).toEqual(['192x192', '512x512'])
  await page.goto(manifest.start_url)
  await expect(page).toHaveURL(/\/o\//)
  await expect(page.locator('link[rel=manifest]')).toHaveAttribute('href', '/manifest.webmanifest')
  await expect(page.locator('link[rel=apple-touch-icon]')).toHaveAttribute('href', '/app-icon-180.png')
  for (const icon of [...manifest.icons, { src: '/app-icon-180.png', sizes: '180x180' }]) {
    expect(await page.evaluate(async (src) => {
      const img = new Image()
      img.src = src
      await img.decode()
      return img.naturalWidth + 'x' + img.naturalHeight
    }, icon.src)).toBe(icon.sizes)
  }
  await expect.poll(() => page.evaluate(async () => (await navigator.serviceWorker.getRegistration())?.active?.state))
    .toBe('activated')
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller?.scriptURL)).toContain('/sw.js')
  const { cached, entries, ids } = await page.evaluate(async () => {
    const entries = Array.from(document.querySelectorAll<HTMLScriptElement | HTMLLinkElement>('script[src^="/assets/"], link[href^="/assets/"]'),
      (el) => el instanceof HTMLScriptElement ? el.src : el.href).sort()
    const ids = []
    for (const url of ['/api/v1/session', '/api/v1/session', '/events/missing', '/files/missing', '/mcp', '/', entries[0] + '?other']) {
      // oxlint-disable-next-line no-restricted-properties -- Probe routing through the browser worker from the test page.
      const res = await window.fetch(url)
      ids.push(res.headers.get('X-Request-ID'))
      await res.body?.cancel()
    }
    const names = await caches.keys()
    const cached = (await Promise.all(names.map(async (name) => (await caches.open(name)).keys()))).flat().map((r) => r.url).sort()
    return { cached, entries, ids }
  })
  expect(ids.every(Boolean)).toBe(true)
  expect(new Set(ids).size).toBe(ids.length)
  expect(entries.length).toBeGreaterThanOrEqual(2)
  expect(cached).toEqual(entries)
})

test('a signed-out browser without worker support can still sign in', async ({ context, page }) => {
  await context.clearCookies()
  await page.addInitScript(() => { Reflect.deleteProperty(Navigator.prototype, 'serviceWorker') })
  await page.goto('/')
  await expect(page).toHaveURL(/\/login/)
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
})

test('a browser policy blocking service workers leaves the workspace available', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'serviceWorker', {
      get() { throw new DOMException('Disabled by browser policy', 'SecurityError') },
    })
  })
  await page.goto('/')
  await expect(page).toHaveURL(/\/o\//)
  await expect(page.getByRole('main')).toBeVisible()
})


routedTest('an upgrade on a refused comment keeps the recovered draft until explicit reload', async ({ page }) => {
  const { orgId, wsId } = await firstOrg(page.request)
  const projectId = uuidv7()
  await cmd(page.request, 'issues.CreateProject', {
    orgId, workspaceId: wsId, projectId, name: 'Upgrade ' + projectId, keyPrefix: 'U' + projectId.slice(-5).toUpperCase(),
  })
  const { key } = await cmd<{ key: string }>(page.request, 'issues.CreateIssue', {
    orgId, projectId, issueId: uuidv7(), title: 'Upgrade while commenting',
  })
  await page.route('**/api/v1/cmd/issues.AddComment', (route) => route.fulfill({
    status: 400, headers: { 'X-Nucleus-Build': 'next' }, json: { code: 'validation', message: 'Refused' },
  }))
  await page.goto(`/o/${orgId}/issue/${key}`)
  const box = page.getByRole('textbox', { name: 'Write a comment' })
  await activate(box)
  await page.keyboard.type('Keep my draft')
  await activate(page.getByTestId('comment-post'))
  const reload = page.getByRole('button', { name: 'Reload', exact: true })
  await expect(reload).toBeEnabled()
  await expect(box).toHaveText('Keep my draft')
  await activate(reload)
  // The outbox can start checking for another tab's work during the tap.
  // Only a visible explanation warrants a second explicit choice.
  const notice = page.getByTestId('build-notice')
  await expect(notice.filter({ hasText: 'Nucleus has an update.' })).toHaveCount(0)
  if (await notice.isVisible()) {
    await expect(notice).toContainText('Reload paused to check for pending saves')
    await expect(box).toHaveText('Keep my draft')
    await expect(reload).toBeEnabled()
    await activate(reload)
  }
  await expect(reload).toHaveCount(0)
  await expect(box).toHaveText('')
})

routedFreshTest('a first-session upgrade checks the outbox and reloads without an organization', async ({ page, freshRoot }) => {
  await page.goto(freshRoot.baseURL + '/login')
  await signInForm(page)
  const heading = page.getByRole('heading', { name: 'No organization yet' })
  await expect(heading).toBeVisible()
  let reads = 0
  await page.route('**/api/v1/session', async (route) => {
    reads++
    const response = await route.fetch()
    await route.fulfill({ response, headers: { ...response.headers(), 'x-nucleus-build': reads === 1 ? 'next' : response.headers()['x-nucleus-build'] } })
  })
  await page.reload({ waitUntil: 'commit' })
  await expect.poll(() => reads).toBeGreaterThanOrEqual(2)
  await expect(heading).toBeVisible()
  await expect(page.getByTestId('build-notice')).toHaveCount(0)
})
