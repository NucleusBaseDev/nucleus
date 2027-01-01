import type { APIRequestContext, Browser, Locator } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, isolatedOrg, uniq } from './kb-helpers.ts'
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
  const title = page.getByRole('link', { name: 'Ship the priority field' })
  const mark = page.getByTestId('today-watermark')
  const tabs = page.getByRole('navigation', { name: 'Main' })
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 844 })
    // FEN-242
    expect(await lines(title), `title lines at ${width}`).toBeLessThanOrEqual(2)
    // A very long one is cut after its second line.
    expect((await page.getByRole('link', { name: longTitle }).boundingBox())!.height).toBeLessThanOrEqual(50)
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
  await expect(page.getByTestId('today-status').first()).toBeHidden()
  // FEN-244
  await expect(page.getByRole('heading', { name: 'Today', exact: true })).toHaveCSS('font-size', '28px')
  await ctx.close()
})

test('Today on the desktop: the gradient title, plain links, the status pill, the chevron and the scope switch', async ({ page: root, browser, baseURL }) => {
  const { ctx, page } = await memberToday(root.request, browser, baseURL, 1280)
  const heading = page.getByRole('heading', { name: 'Today', exact: true })
  const link = page.getByRole('link', { name: 'Ship the priority field' })
  const pill = page.getByTestId('today-status').first()
  await expect(heading).toHaveCSS('font-size', '40px')
  await expect(heading).toHaveCSS('font-weight', '800')
  for (const colorScheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme })
    // FEN-244
    await expect(heading).toHaveCSS('background-image', /^linear-gradient/)
    await expect(heading).toHaveCSS('background-clip', 'text')
    // FEN-243
    await expect(link).toHaveCSS('text-decoration-line', 'none')
    // FEN-247
    await expect(pill).toHaveCSS('border-top-width', '1px')
    await expect(pill).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
    expect((await pill.boundingBox())!.width).toBeGreaterThanOrEqual(92)
  }
  await link.focus()
  await page.keyboard.press('Shift')
  await expect(link).toHaveCSS('text-decoration-line', 'underline')
  // FEN-249: the chevron points down while open, right when folded.
  const group = page.getByTestId('today-group-heading')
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
  await expect(page.getByTestId('today-eyebrow')).toContainText('All workspaces')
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
