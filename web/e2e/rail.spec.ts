import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test } from './test.ts'
import { ROOT_PASSWORD, signInForm, test as freshTest } from './fresh-server.ts'
import { cmd, firstOrg, isPhone, openRail } from './kb-helpers.ts'

// FEN-177: the rail's navigation rows; FEN-178: the avatar menu.


// Firefox: it takes hover from the hardware, so the project sets a mouse (playwright.config.ts).
test('the nav rows are 34px, 2px apart, with icons, Today count, Search key cap and a hover/focus Activity button', { tag: '@firefox' }, async ({ page }) => {
  test.skip(isPhone(page), 'desktop rail geometry and hover')
  const org = await firstOrg(page.request)
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/today`)
  const rail = await openRail(page)
  const rows = rail.getByTestId('rail-nav').locator('[data-nav-item]')
  await expect(rows).toHaveCount(4) // Today, Search, Activity, Audit log (root)
  const boxes = await rows.evaluateAll((els) => els.map((e) => e.getBoundingClientRect()).map((b) => ({ top: b.top, bottom: b.bottom, height: b.height })))
  expect([...new Set(boxes.map((b) => Math.round(b.height)))]).toEqual([34])
  expect([...new Set(boxes.slice(1).map((b, i) => Math.round(b.top - boxes[i].bottom)))]).toEqual([2])
  for (let i = 0; i < 4; i++) await expect(rows.nth(i).locator('svg').first()).toHaveAttribute('width', '17')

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

  // Content and order as drawn (FEN-178).
  const rail = await openRail(page)
  const avatar = rail.getByTestId('avatar')
  await avatar.focus()
  await page.keyboard.press('Enter')
  const menu = page.getByTestId('avatar-menu')
  await expect(menu.getByTestId('menu-label')).toHaveText(['Account', 'Preferences'])
  await expect(menu.getByTestId('account-name')).toContainText('root@root')
  const names = await menu.locator('[role^="menuitem"]').evaluateAll((els) => els.map((e) => e.getAttribute('aria-label') ?? e.textContent?.trim()))
  expect(names.map((n) => n?.replace(/\s*\(\d+\)$/, ''))).toEqual([
    'Profile & password', 'Access tokens', 'Light', 'Dark', 'System',
    'Safe modeIgnores custom themes and images', 'Single-key shortcutsC, S, J, K without a modifier', 'Sign out',
  ])

  // Keyboard: focus starts on the first item, arrows move, Space toggles a switch and keeps the menu open, Esc closes.
  await expect(menu.getByRole('menuitem', { name: 'Profile & password' })).toBeFocused()
  const keys = menu.getByRole('menuitemcheckbox', { name: 'Single-key shortcuts' })
  // Each arrow moves one item down, through the Appearance segments and both switches.
  const focused = page.locator(':focus')
  for (const name of ['Access tokens', 'Light', 'Dark', 'System', 'Safe mode', 'Single-key shortcuts', 'Sign out']) {
    await page.keyboard.press('ArrowDown')
    await expect(focused).toHaveAccessibleName(name === 'Access tokens' ? /^Access tokens/ : name)
  }
  await page.keyboard.press('ArrowUp')
  await expect(keys).toBeFocused()
  const was = await keys.getAttribute('aria-checked')
  await page.keyboard.press('Space')
  await expect(keys).not.toHaveAttribute('aria-checked', was!)
  await expect(menu).toBeVisible()
  await page.keyboard.press('Space')
  await expect(keys).toHaveAttribute('aria-checked', was!)
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await expect(avatar).toBeFocused()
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
