import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test } from './test.ts'
import { ROOT_PASSWORD, signInForm, test as freshTest } from './fresh-server.ts'
import { cmd, firstOrg, isPhone, openRail } from './kb-helpers.ts'

// FEN-177: the rail's navigation rows; FEN-178, FEN-298: its foot and the avatar menu.


// Firefox: it takes hover from the hardware, so the project sets a mouse (playwright.config.ts).
test('the nav rows are 34px, 2px apart, with icons, Today count, Search key cap and a hover/focus Activity button', { tag: '@firefox' }, async ({ page }) => {
  test.skip(isPhone(page), 'desktop rail geometry and hover')
  const org = await firstOrg(page.request)
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/today`)
  const rail = await openRail(page)
  const rows = rail.getByTestId('rail-nav').locator('[data-nav-item]')
  await expect(rows).toHaveCount(3) // Today, Search, Activity
  const boxes = await rows.evaluateAll((els) => els.map((e) => e.getBoundingClientRect()).map((b) => ({ top: b.top, bottom: b.bottom, height: b.height })))
  expect([...new Set(boxes.map((b) => Math.round(b.height)))]).toEqual([34])
  expect([...new Set(boxes.slice(1).map((b, i) => Math.round(b.top - boxes[i].bottom)))]).toEqual([2])
  for (let i = 0; i < 3; i++) await expect(rows.nth(i).locator('svg').first()).toHaveAttribute('width', '17')

  // Search's key cap follows the platform.
  const mac = await page.evaluate(() => /mac|iphone|ipad/i.test(navigator.platform || navigator.userAgent))
  await expect(rail.getByTestId('search-keycap')).toHaveText(mac ? '⌘K' : 'Ctrl K')

  // Today's count is on the active row.
  const today = rail.getByTestId('nav-today')
  await expect(today).toHaveAttribute('aria-current', 'page')
  await expect(rail.getByTestId('today-count')).toBeVisible()

  // Activity's panel button: hidden at rest, shown on hover and on focus within, reachable by Tab, opens the panel.
  // The desktop projects have a mouse whatever the machine has (FEN-209); without hover the button always shows.
  expect(await page.evaluate(() => matchMedia('(hover: hover) and (pointer: fine)').matches)).toBe(true)
  const toggle = rail.getByTestId('activity-panel-toggle')
  await page.mouse.move(0, 0)
  await expect(toggle).toHaveCSS('opacity', '0')
  await rail.getByTestId('nav-activity').hover()
  await expect(toggle).toHaveCSS('opacity', '1')
  await page.mouse.move(0, 0)
  await expect(toggle).toHaveCSS('opacity', '0')
  await rail.getByTestId('nav-activity').focus()
  await expect(toggle).toHaveCSS('opacity', '1')
  await page.keyboard.press('Tab')
  await expect(toggle).toBeFocused()
  await expect(toggle).toHaveCSS('opacity', '1')
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('activity-panel')).toBeVisible()
  await expect(toggle).toHaveAttribute('aria-pressed', 'true')
})

test('the avatar menu is as wide as the rail, flush with its edges, in the drawn order, and works by keyboard', async ({ page }) => {
  test.skip(isPhone(page), 'the phone uses the avatar sheet')
  const org = await firstOrg(page.request)
  for (const [width, height] of [[1440, 900], [1024, 700], [1920, 1080]]) {
    await page.setViewportSize({ width, height })
    await page.goto(`/o/${org.orgId}/w/${org.wsId}/today`)
    const rail = await openRail(page)
    const avatar = rail.getByTestId('avatar')
    await activate(avatar)
    const menu = page.getByTestId('avatar-menu')
    await expect(menu).toBeVisible()
    // Measured once it has settled (the menu scales in).
    let last = ''
    await expect.poll(async () => {
      const now = JSON.stringify(await menu.boundingBox())
      const same = now === last
      last = now
      return same
    }).toBe(true)
    const m = (await menu.boundingBox())!
    // The open menu hides the rest of the page from the accessibility tree: measure the rail by its element.
    const r = (await page.locator('nav[data-rail]').boundingBox())!
    const foot = (await page.locator('nav[data-rail] [data-rail-foot]').boundingBox())!
    expect([Math.round(m.x - r.x), Math.round(m.x + m.width - (r.x + r.width))], `menu edges at ${width}px`).toEqual([0, 0])
    expect(m.y + m.height).toBeLessThanOrEqual(foot.y)
    // No open dot beside the avatar; it keeps its glow.
    expect(await page.locator('nav[data-rail] [data-testid="avatar"]').evaluate((el) => getComputedStyle(el, '::before').content)).toBe('none')
    await page.keyboard.press('Escape')
  }

  // Who you are, your organizations (organizations.spec.ts) and Sign out; the rest is in Settings (FEN-298).
  const rail = await openRail(page)
  const avatar = rail.getByTestId('avatar')
  await avatar.focus()
  await page.keyboard.press('Enter')
  const menu = page.getByTestId('avatar-menu')
  await expect(menu.getByTestId('account-name')).toContainText('root@root')
  await expect(menu.getByRole('menuitem').last()).toHaveText('Sign out')
  for (const name of ['Settings', 'Trash', 'Audit log']) await expect(menu.getByRole('menuitem', { name, exact: true })).toHaveCount(0)
  await expect(menu.getByRole('menuitem').first()).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await expect(avatar).toBeFocused()
})

test('the foot has Settings, the theme and the avatar, and Settings is marked while it is open', async ({ page }) => {
  const org = await firstOrg(page.request)
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/today`)
  const rail = await openRail(page)
  const foot = rail.locator('[data-rail-foot]')
  const settings = foot.getByRole('link', { name: 'Settings' })
  await expect(foot.getByRole('link')).toHaveCount(1)
  await expect(foot.getByRole('button')).toHaveCount(2)
  await expect(settings).not.toHaveAttribute('aria-current')
  await expect(rail.getByRole('link', { name: /Trash|Audit log/ })).toHaveCount(0)

  await settings.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(isPhone(page) ? /\/settings\?/ : /\/settings\/general\?/)
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
  await expect((await openRail(page)).getByTestId('settings-link')).toHaveAttribute('aria-current', 'page')
})

// Its own server: the theme is the account's.
freshTest('the theme button in the foot switches light and dark', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Themes' }, base)
  await page.goto(`${base}/o/${orgId}`)
  const foot = (await openRail(page)).locator('[data-rail-foot]')
  const theme = foot.getByRole('button', { name: /^Theme/ })
  const was = (await page.locator('html').getAttribute('data-theme'))!
  const other = was === 'dark' ? 'light' : 'dark'
  await activate(theme)
  await expect(page.locator('html')).toHaveAttribute('data-theme', other)
  await activate(theme)
  await expect(page.locator('html')).toHaveAttribute('data-theme', was)
})

freshTest('Today\'s count in the rail follows Today\'s issues (FEN-177)', async ({ page, browser, freshRoot }) => {
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Counts' }, base)
  const org = await firstOrg(page.request, base)
  const project = await cmd<{ id: string; statuses: { id: string; category: string }[] }>(page.request, 'issues.CreateProject',
    { orgId, workspaceId: org.wsId, projectId: uuidv7(), name: 'Counted', keyPrefix: 'CNT' }, base)
  const userId = uuidv7()
  const password = 'member password 1234'
  await cmd(page.request, 'org.CreateUser', { userId, username: 'member', password }, base)
  await cmd(page.request, 'org.GrantRole', { orgId, userId, resourceKind: 'org', resourceId: orgId, role: 'editor' }, base)
  const ctx = await browser.newContext({ baseURL: base, storageState: { cookies: [], origins: [] }, viewport: page.viewportSize() ?? undefined })
  const member = await ctx.newPage()
  const destination = `/o/${orgId}/w/${org.wsId}/today`
  await member.goto(base + destination)
  await member.getByLabel('Username').fill('member')
  await member.getByLabel('Password', { exact: true }).fill(password)
  await activate(member.getByRole('button', { name: 'Sign in to Nucleus' }))
  await expect(member).toHaveURL(new RegExp(destination + '$'), { timeout: 15_000 })
  let rail = await openRail(member)
  await expect(rail.getByTestId('today-count')).toHaveText('0')
  const date = ((await (await member.request.get(`${base}/api/v1/o/${orgId}/today?workspaceId=${org.wsId}`)).json()) as { today: string }).today
  const ids: string[] = []
  for (const title of ['First due', 'Second due']) {
    const issue = await cmd<{ id: string }>(page.request, 'issues.CreateIssue', { orgId, projectId: project.id, issueId: uuidv7(), title }, base)
    await cmd(page.request, 'issues.SetAssignee', { orgId, issueId: issue.id, assigneeId: userId }, base)
    await cmd(page.request, 'issues.SetDueDate', { orgId, issueId: issue.id, dueDate: date }, base)
    ids.push(issue.id)
  }
  await member.reload()
  rail = await openRail(member)
  await expect(rail.getByTestId('today-count')).toHaveText('2')
  await expect(rail.getByTestId('nav-today')).toHaveAccessibleName('Today, 2 issues')
  // Done on Today drops out of the count at once.
  const done = project.statuses.find((s) => s.category === 'done')!
  await cmd(page.request, 'issues.SetStatus', { orgId, issueId: ids[0], statusId: done.id }, base)
  await member.reload()
  rail = await openRail(member)
  await expect(rail.getByTestId('today-count')).toHaveText('1')
  await expect(rail.getByTestId('nav-today')).toHaveAccessibleName('Today, 1 issue')
  await ctx.close()
})
