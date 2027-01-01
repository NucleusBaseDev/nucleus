import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test, type Page } from './test.ts'
import { cmd, isolatedOrg, isPhone, type Org } from './kb-helpers.ts'

// FEN-223: sorted by Manual, a list row moves up and down from its "⋯" menu
// (button, Shift+F10, long press), among its siblings: a sub-issue under its
// parent, a top-level row past whole blocks. Focus stays on the row.

type Project = { id: string; keyPrefix: string }
type Issue = { id: string; key: string }

const issueRow = (page: Page, title: string) => page.getByTestId('issue-row').filter({ has: page.getByTestId('row-title').getByText(title, { exact: true }) })
// An open menu hides the rest of the page from the role tree.
const link = (page: Page, title: string) => issueRow(page, title).getByRole('link', { includeHidden: true })
const button = (page: Page, title: string) => issueRow(page, title).getByTestId('row-menu-button')
const menu = (page: Page) => page.getByTestId('row-menu')
const item = (page: Page, name: string) => menu(page).getByRole('menuitem', { name })
const titles = (page: Page) => page.getByTestId('row-title')

/** Issues by title, in the order by hand: the last one named is made first. A parent comes after its sub-issues. */
async function setUp(page: Page, list: [title: string, parent?: string][]) {
  const org = await isolatedOrg(page.request, 'List order')
  const project = await cmd<Project>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'House', keyPrefix: 'HSE' })
  const made: Record<string, Issue> = {}
  for (const [title, parent] of list.toReversed()) {
    made[title] = await cmd<Issue>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title, ...(parent ? { parent: made[parent].key } : {}) })
  }
  const open = async (search = 'sort=manual', on = page) => {
    await on.goto(`/o/${org.orgId}/p/${project.keyPrefix}?${search}`)
    await expect(titles(on).first()).toBeVisible()
  }
  return { org, project, made, open }
}

/** The project's order by hand as the server has it. */
async function storedOrder(page: Page, org: Org, project: Project): Promise<string[]> {
  const res = await page.request.get(`/api/v1/o/${org.orgId}/projects/${project.id}/issues?sort=manual`)
  return (await res.json()).issues.map((i: { title: string }) => i.title)
}

async function press(page: Page, title: string, name: string) {
  await link(page, title).focus()
  await page.keyboard.press('Shift+F10')
  await item(page, name).press('Enter')
}

test('a row moves up and down with the button and the keyboard, keeps focus, and stops at the ends', async ({ page }) => {
  const { org, project, made, open } = await setUp(page, [['Alder'], ['Birch'], ['Cedar']])
  await open()
  await expect(titles(page)).toHaveText(['Alder', 'Birch', 'Cedar'])

  await activate(button(page, 'Cedar'))
  await activate(item(page, 'Move up'))
  await expect(titles(page)).toHaveText(['Alder', 'Cedar', 'Birch'])
  await expect(page.getByTestId('announcer')).toHaveText(`${made.Cedar.key} moved up in Todo, now position 2`)
  await expect(menu(page)).toBeHidden()
  await expect(link(page, 'Cedar')).toBeFocused()

  await press(page, 'Cedar', 'Move up')
  await expect(titles(page)).toHaveText(['Cedar', 'Alder', 'Birch'])
  await expect(menu(page)).toBeHidden()
  await expect(link(page, 'Cedar')).toBeFocused()

  // First: the item says so and does nothing.
  await press(page, 'Cedar', 'Move up')
  await expect(item(page, 'Move up')).toHaveAttribute('aria-disabled', 'true')
  await expect(item(page, 'Move up')).toHaveAccessibleDescription('First here')
  await page.keyboard.press('Escape')
  await expect(menu(page)).toBeHidden()
  await expect(link(page, 'Cedar')).toBeFocused()
  // The row's other keys still work.
  await page.keyboard.press('j')
  await expect(link(page, 'Alder')).toBeFocused()

  await press(page, 'Birch', 'Move down')
  await expect(item(page, 'Move down')).toHaveAccessibleDescription('Last here')
  await page.keyboard.press('Escape')
  await expect.poll(() => storedOrder(page, org, project)).toEqual(['Cedar', 'Alder', 'Birch'])
  await page.reload()
  await expect(titles(page)).toHaveText(['Cedar', 'Alder', 'Birch'])
})

test('a sub-issue moves among its siblings, and a top-level row past whole blocks', async ({ page }) => {
  const { made, open } = await setUp(page, [['Nails', 'Gutter'], ['Gutter', 'Roof'], ['Tiles', 'Roof'], ['Fence'], ['Roof'], ['Shed']])
  await open()
  await expect(titles(page)).toHaveText(['Fence', 'Roof', 'Gutter', 'Nails', 'Tiles', 'Shed'])

  // Gutter goes below Tiles with its own sub-issue, and no further than its parent's last place.
  await press(page, 'Gutter', 'Move down')
  await expect(titles(page)).toHaveText(['Fence', 'Roof', 'Tiles', 'Gutter', 'Nails', 'Shed'])
  await expect(page.getByTestId('announcer')).toHaveText(`${made.Gutter.key} moved down under ${made.Roof.key}, now position 2`)
  await expect(menu(page)).toBeHidden()
  await expect(link(page, 'Gutter')).toBeFocused()
  await press(page, 'Gutter', 'Move down')
  await expect(item(page, 'Move down')).toHaveAccessibleDescription('Last here')
  await page.keyboard.press('Escape')
  // An only sub-issue is at both ends.
  await press(page, 'Nails', 'Move up')
  await expect(item(page, 'Move up')).toHaveAccessibleDescription('First here')
  await expect(item(page, 'Move down')).toHaveAccessibleDescription('Last here')
  await page.keyboard.press('Escape')

  // Shed passes all of Roof's rows; then Roof passes Fence and takes its rows along.
  await press(page, 'Shed', 'Move up')
  await expect(titles(page)).toHaveText(['Fence', 'Shed', 'Roof', 'Tiles', 'Gutter', 'Nails'])
  await press(page, 'Fence', 'Move down')
  await press(page, 'Roof', 'Move up')
  await expect(titles(page)).toHaveText(['Shed', 'Roof', 'Tiles', 'Gutter', 'Nails', 'Fence'])
  await expect(page.getByTestId('announcer')).toHaveText(`${made.Roof.key} moved up in Todo, now position 2`)
  await page.reload()
  await expect(titles(page)).toHaveText(['Shed', 'Roof', 'Tiles', 'Gutter', 'Nails', 'Fence'])
})

test('a sub-issue shown without its parent moves among the top-level rows', async ({ page }) => {
  const { org, made, open } = await setUp(page, [['Alder'], ['Gutter', 'Roof'], ['Birch'], ['Roof']])
  await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: made.Roof.id, status: 'In progress' })
  await open()
  await expect(titles(page)).toHaveText(['Alder', 'Gutter', 'Birch', 'Roof'])
  await expect(issueRow(page, 'Gutter').getByTestId('row-parent')).toContainText(made.Roof.key)
  await press(page, 'Gutter', 'Move up')
  await expect(titles(page)).toHaveText(['Gutter', 'Alder', 'Birch', 'Roof'])
  await expect(page.getByTestId('announcer')).toHaveText(`${made.Gutter.key} moved up in Todo, now position 1`)
  await press(page, 'Gutter', 'Move up')
  await expect(item(page, 'Move up')).toHaveAccessibleDescription('First here')
})

test('sorted another way, the items say what to do first', async ({ page }) => {
  const { org, project, open } = await setUp(page, [['Alder'], ['Birch'], ['Cedar']])
  await open('sort=title')
  await press(page, 'Birch', 'Move up')
  for (const name of ['Move up', 'Move down']) {
    await expect(item(page, name)).toHaveAttribute('aria-disabled', 'true')
    await expect(item(page, name)).toHaveAccessibleDescription('Sort by Manual first')
  }
  await page.keyboard.press('Escape')
  await expect(link(page, 'Birch')).toBeFocused()
  expect(await storedOrder(page, org, project)).toEqual(['Alder', 'Birch', 'Cedar'])
})

test('grouped by label, a row moves within its own group and focus stays on that copy', async ({ page }) => {
  const { org, project, made, open } = await setUp(page, [['Alder'], ['Birch'], ['Cedar']])
  const labels = { Bug: uuidv7(), Docs: uuidv7() }
  for (const [name, labelId] of Object.entries(labels)) await cmd(page.request, 'issues.CreateLabel', { orgId: org.orgId, projectId: project.id, labelId, name, color: 'red' })
  // Bug: Birch, Cedar. Docs: Alder, Cedar.
  for (const [title, add] of [['Alder', [labels.Docs]], ['Birch', [labels.Bug]], ['Cedar', [labels.Bug, labels.Docs]]] as const) {
    await cmd(page.request, 'issues.ChangeLabels', { orgId: org.orgId, issueId: made[title].id, add, remove: [] })
  }
  await open('sort=manual&group=label')
  const docs = page.getByRole('region', { name: /^Docs/ })
  await expect(docs.getByTestId('row-title')).toHaveText(['Alder', 'Cedar'])
  const copy = docs.getByTestId('issue-row').filter({ hasText: 'Cedar' })
  await copy.getByRole('link').focus()
  await page.keyboard.press('Shift+F10')
  await item(page, 'Move up').press('Enter')
  await expect(docs.getByTestId('row-title')).toHaveText(['Cedar', 'Alder'])
  await expect(page.getByTestId('announcer')).toHaveText(`${made.Cedar.key} moved up in Docs, now position 1`)
  await expect(menu(page)).toBeHidden()
  await expect(copy.getByRole('link')).toBeFocused()
})

test('phone: a held row opens its menu when let go; the button is large enough to touch', async ({ page }) => {
  test.skip(!isPhone(page), 'touch on the phone list')
  const { org, project, open } = await setUp(page, [['Alder'], ['Gutter', 'Roof'], ['Roof']])
  await open()
  const cdp = await page.context().newCDPSession(page)
  const box = (await link(page, 'Roof').boundingBox())!
  // A draggable link would start the browser's own drag on a real hold.
  await expect(link(page, 'Roof')).toHaveAttribute('draggable', 'false')
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: box.x + box.width / 2, y: box.y + box.height / 2 }] })
  await expect(link(page, 'Roof')).toHaveAttribute('data-held', '')
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  await expect(menu(page)).toBeVisible()
  await expect(link(page, 'Roof')).not.toHaveAttribute('data-held', '')
  await item(page, 'Move up').tap()
  await expect(titles(page)).toHaveText(['Roof', 'Gutter', 'Alder'])
  // The hold opened no issue.
  await expect(page.getByTestId('project')).toBeVisible()
  await expect.poll(() => storedOrder(page, org, project)).toEqual(['Roof', 'Alder', 'Gutter'])

  // 44px of touch area around the button, which is this button's at each edge.
  const reach = await button(page, 'Alder').evaluate((el) => {
    const { x, y, width, height } = el.getBoundingClientRect()
    const [cx, cy] = [x + width / 2, y + height / 2]
    return [[-21, 0], [21, 0], [0, -21], [0, 21]].map(([dx, dy]) => el.contains(document.elementFromPoint(cx + dx, cy + dy)))
  })
  expect(reach).toEqual([true, true, true, true])
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('read-only users see no menu on the rows', async ({ page, browser, baseURL }) => {
  const { org, project, open } = await setUp(page, [['Alder'], ['Birch']])
  const username = `reader-${uuidv7().slice(-8)}`
  const password = 'member password 1234'
  const { id: userId } = await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username, password })
  await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'project', resourceId: project.id, role: 'read_only' })
  const context = await browser.newContext({ storageState: { cookies: [], origins: [] }, viewport: page.viewportSize() ?? undefined, baseURL })
  const reader = await context.newPage()
  await reader.goto('/login')
  await reader.getByLabel('Username').fill(username)
  await reader.getByLabel('Password', { exact: true }).fill(password)
  await reader.getByRole('button', { name: 'Sign in to Nucleus' }).click()
  await expect(reader).not.toHaveURL(/\/login/)
  await open('sort=manual', reader)
  await expect(reader.getByTestId('status-readonly')).toHaveCount(2)
  await expect(reader.getByTestId('row-menu-button')).toHaveCount(0)
  await link(reader, 'Alder').focus()
  await reader.keyboard.press('Shift+F10')
  await expect(menu(reader)).toHaveCount(0)
  await context.close()
})
