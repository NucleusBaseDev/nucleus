import type { APIRequestContext, Browser, Locator } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, isolatedOrg, isPhone, uniq } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

const password = 'member password 1234'
// The longest a title may be (50 characters), in the widest letter.
const longTitle = 'W'.repeat(50)

/** A member's Today with one overdue issue and one due today. */
async function memberToday(request: APIRequestContext, browser: Browser, baseURL: string | undefined, width: number) {
  const org = await isolatedOrg(request, 'Today looks')
  const project = await cmd<{ id: string }>(request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Looks', keyPrefix: 'LOOKS' })
  const userId = uuidv7()
  const username = uniq('looks').replace(' ', '-')
  await cmd(request, 'org.CreateUser', { userId, username, password })
  await cmd(request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'org', resourceId: org.orgId, role: 'editor' })
  const ctx = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] }, viewport: { width, height: 844 }, serviceWorkers: 'block' })
  const page = await ctx.newPage()
  expect((await page.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password } } })).ok()).toBe(true)
  const { today } = await (await page.request.get(`/api/v1/o/${org.orgId}/today?workspaceId=${org.wsId}`)).json() as { today: string }
  const late = new Date(`${today}T00:00:00Z`)
  late.setUTCDate(late.getUTCDate() - 12)
  for (const [title, dueDate, priority] of [['Ship the priority field', late.toISOString().slice(0, 10), 'urgent'], ['Tidy the menu', today, 'none'], [longTitle, today, 'none']]) {
    const issueId = uuidv7()
    await cmd(request, 'issues.CreateIssue', { orgId: org.orgId, projectId: project.id, issueId, title, priority })
    await cmd(request, 'issues.SetAssignee', { orgId: org.orgId, issueId, assigneeId: userId })
    await cmd(request, 'issues.SetDueDate', { orgId: org.orgId, issueId, dueDate })
  }
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/today`)
  await expect(page.getByTestId('today-row')).toHaveCount(3)
  return { ctx, page }
}

const lines = (target: Locator) => target.evaluate((el) => {
  const range = document.createRange()
  range.selectNodeContents(el)
  return new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size
})

test('Today on the phone: room for titles, a short scope switch and the whole watermark', async ({ page: root, browser, baseURL }) => {
  const { ctx, page } = await memberToday(root.request, browser, baseURL, 390)
  const title = page.getByTestId('row-title').filter({ hasText: 'Ship the priority field' })
  const mark = page.getByTestId('today-watermark')
  const tabs = page.getByRole('navigation', { name: 'Main' })
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 844 })
    // FEN-242
    expect(await lines(title), `title lines at ${width}`).toBeLessThanOrEqual(2)
    // A very long one is cut after its second line.
    expect((await page.getByTestId('row-title').filter({ hasText: longTitle }).boundingBox())!.height).toBeLessThanOrEqual(50)
    // FEN-250: inside the screen, above the tab bar and clear of the floating button.
    const m = (await mark.boundingBox())!
    const button = (await tabs.getByRole('button', { name: 'New issue' }).boundingBox())!
    expect(m.x, `watermark at ${width}`).toBeGreaterThanOrEqual(0)
    expect(m.x + m.width).toBeLessThanOrEqual(width)
    expect(m.y + m.height).toBeLessThanOrEqual((await tabs.boundingBox())!.y)
    expect(m.y + m.height).toBeLessThanOrEqual(button.y)
  }
  // FEN-248
  const scope = page.getByRole('switch', { name: 'All workspaces' })
  expect(await scope.innerText()).toBe('All')
  // FEN-244
  await expect(page.getByRole('heading', { name: 'Today', exact: true })).toHaveCSS('font-size', '28px')
  await ctx.close()
})

test('Today on the desktop: the gradient title, plain links, the chevron and the scope switch', async ({ page: root, browser, baseURL }) => {
  const { ctx, page } = await memberToday(root.request, browser, baseURL, 1280)
  const heading = page.getByRole('heading', { name: 'Today', exact: true })
  const link = page.getByRole('link', { name: 'Ship the priority field' })
  const title = link.getByTestId('row-title')
  await expect(heading).toHaveCSS('font-size', '28px')
  await expect(heading).toHaveCSS('font-weight', '800')
  for (const colorScheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme })
    // FEN-244
    await expect(heading).toHaveCSS('background-image', /^linear-gradient/)
    await expect(heading).toHaveCSS('background-clip', 'text')
    // FEN-243
    await expect(title).toHaveCSS('text-decoration-line', 'none')
  }
  await link.focus()
  await page.keyboard.press('Shift')
  await expect(title).toHaveCSS('text-decoration-line', 'underline')
  // FEN-249: the chevron points down while open, right when folded.
  const group = page.getByTestId('group-head').getByRole('button')
  const chevron = group.locator('svg').first()
  await expect(chevron).toHaveCSS('transform', 'matrix(0, 1, -1, 0, 0, 0)')
  await activate(group)
  await expect(chevron).toHaveCSS('transform', 'none')
  // FEN-248: from the keyboard.
  const scope = page.getByRole('switch', { name: 'All workspaces' })
  expect(await scope.innerText()).toBe('All workspaces')
  await expect(scope).not.toBeChecked()
  // FEN-277: no outline around it, only its track.
  await expect(scope).toHaveCSS('border-top-width', '0px')
  await expect(scope.locator('span').first()).toHaveCSS('width', '42px')
  await scope.press('Space')
  await expect(scope).toBeChecked()
  await ctx.close()
})

test('the focus of a row shows its due date in full', async ({ page: root, browser, baseURL }) => {
  const { ctx, page } = await memberToday(root.request, browser, baseURL, 1280)
  const row = page.getByTestId('today-row').filter({ hasText: 'Ship the priority field' })
  await page.keyboard.press('Tab')
  await row.getByRole('link').focus()
  await expect(page.getByTestId('date-tip')).toHaveText((await row.getByTestId('due-text').getAttribute('data-full-date'))!)
  await ctx.close()
})

test('the group header has the plain fill of the design, and its key in the font of keys', async ({ page: root, browser, baseURL }) => {
  const { ctx, page } = await memberToday(root.request, browser, baseURL, 1280)
  const head = page.getByTestId('group-head')
  // FEN-278
  for (const [colorScheme, fill] of [['light', 'rgb(238, 245, 243)'], ['dark', 'rgb(26, 27, 30)']] as const) {
    await page.emulateMedia({ colorScheme })
    await expect(head).toHaveCSS('background-color', fill)
    await expect(head).toHaveCSS('background-image', 'none')
  }
  expect((await head.boundingBox())!.height).toBe(34)
  await expect(head.getByTestId('group-code')).toHaveText('LOOKS')
  await expect(head.getByTestId('group-code')).toHaveCSS('font-family', /monospace/)
  await ctx.close()
})

test('a row of Today opens its issue from anywhere but its controls', async ({ page: root, browser, baseURL }) => {
  const { ctx, page } = await memberToday(root.request, browser, baseURL, isPhone(root) ? 390 : 1280)
  const row = page.getByTestId('today-row').filter({ hasText: 'Tidy the menu' })
  const line = row.getByTestId('row-line')
  const today = page.url()
  // FEN-279: the key, the due date, the right end of the row and its top edge (the left end is the status button's).
  const size = (await line.boundingBox())!
  const ends = [{ x: size.width - 3, y: size.height / 2 }, { x: 60, y: 1 }]
  const places = [() => row.getByTestId('row-key').click(), () => row.getByTestId('due-text').click(), ...ends.map((position) => () => line.click({ position }))]
  for (const press of places) {
    await press()
    await expect(page).toHaveURL(/\/issue\/LOOKS-2$/)
    await page.goBack()
    await expect(page).toHaveURL(today)
  }
  await row.getByRole('link').press('Enter')
  await expect(page).toHaveURL(/\/issue\/LOOKS-2$/)
  await page.goBack()
  // The status keeps its own action.
  await row.getByTestId('status-button').click()
  await expect(page.getByTestId('status-menu')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page).toHaveURL(today)
  // With the key for it, in a new tab.
  const opened = ctx.waitForEvent('page')
  await row.getByTestId('row-key').click({ modifiers: ['ControlOrMeta'] })
  await expect(await opened).toHaveURL(/\/issue\/LOOKS-2$/)
  await expect(page).toHaveURL(today)
  await ctx.close()
})
