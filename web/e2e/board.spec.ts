import type { Browser, Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, routedTest, test } from './fresh-server.ts'
import { closeViewControls, cmd, firstOrg, foldAll, isPhone, leaveIssue, openViewControls } from './kb-helpers.ts'
import { activate } from './test.ts'

// FEN-66, FEN-67 (FR-46, FR-47): the board. One column per value of the
// grouped field with counts (empty ones: empty-columns.spec.ts); dragging a card (or its "⋯"
// → Move to…) writes the grouped attribute and the card stays after reload;
// grouped by label, the source label is replaced; a refusal snaps back with
// the reason on the card; Back returns to the same board; read-only users get
// no drag and no menu. FEN-107: sorted by Manual, cards also move
// within a column, by dragging and from the menu, in one order everyone sees.

const PASSWORD = 'member password 1234'

type Project = { id: string; keyPrefix: string; statuses: { id: string; name: string }[] }

async function setUp(page: Page, base: string) {
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Board space' }, base)
  const org = await firstOrg(page.request, base)
  const project = await cmd<Project>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Board', keyPrefix: 'BRD' }, base)
  const labels: Record<string, string> = {}
  for (const [name, color] of [['Bug', 'red'], ['Docs', 'sky'], ['UI', 'jade']]) {
    labels[name] = uuidv7()
    await cmd(page.request, 'issues.CreateLabel', { orgId, projectId: project.id, labelId: labels[name], name, color }, base)
  }
  const create = (title: string) => cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title }, base)
  return { orgId, project, labels, create }
}

const card = (page: Page, title: string) => page.getByTestId('board').getByTestId('board-card').filter({ hasText: title }).first()
const column = (page: Page, name: string) => page.getByTestId('board-column').filter({ has: page.getByRole('heading', { name }) })

/** Drags a card with the pointer onto a column (desktop) or its tab (phone: one column at a time). */
async function drag(page: Page, from: Locator, to: string) {
  const target = isPhone(page) ? page.getByTestId('board-tab').filter({ hasText: to }) : column(page, to)
  await target.scrollIntoViewIfNeeded()
  await from.scrollIntoViewIfNeeded()
  const a = (await from.boundingBox())!
  await page.mouse.move(a.x + a.width / 2, a.y + 12)
  await page.mouse.down()
  await page.mouse.move(a.x + a.width / 2 + 24, a.y + 14, { steps: 4 })
  // Empty columns open now.
  await page.getByTestId('board-columns').evaluate((el) => Promise.allSettled(el.getAnimations({ subtree: true }).map((a) => a.finished)).then(() => undefined))
  // A column past the board's edge: hold the card at the edge until the board scrolls it in.
  const width = page.viewportSize()!.width
  const board = (await page.getByTestId('board-columns').boundingBox())!
  const right = Math.min(board.x + board.width, width)
  let b = (await target.boundingBox())!
  for (let i = 0; !isPhone(page) && i < 60 && b.x + b.width > right + 1; i++) {
    await page.mouse.move(right - 10 - (i % 2) * 4, a.y + 14)
    b = (await target.boundingBox())!
  }
  await page.mouse.move(b.x + b.width / 2, b.y + Math.min(b.height / 2, 40), { steps: 12 })
  b = (await target.boundingBox())!
  await page.mouse.move(b.x + b.width / 2, b.y + Math.min(b.height / 2, 40))
  await expect(page.locator('[data-ghost]')).toHaveCount(1)
  await page.mouse.up()
  await expect(page.locator('[data-ghost]')).toHaveCount(0)
}

/** On a phone, the column shown is chosen by its tab. */
async function show(page: Page, name: string) {
  if (!isPhone(page)) return
  await page.getByTestId('board-tab').filter({ hasText: name }).click()
  await expect(column(page, name)).toBeInViewport({ ratio: 0.9 })
}

test('drag and move cards between columns; they stay after reload', { tag: '@key-flow' }, async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  const paint = await create('Paint the shed')
  await create('Mow the lawn')
  const api = async (key: string) => (await (await page.request.get(`${base}/api/v1/o/${orgId}/issue/${key}`)).json()).issue

  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}`)
  const toolbar = page.getByRole('group', { name: 'View', exact: true }).first()
  await expect(toolbar).toBeVisible()
  const listBox = await toolbar.boundingBox()
  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await expect(page.getByTestId('board')).toBeVisible()
  // FEN-174: the toolbar keeps its width and place between List and Board.
  const boardBox = await toolbar.boundingBox()
  expect(boardBox!.width).toBe(listBox!.width)
  expect(boardBox!.x).toBe(listBox!.x)
  expect(boardBox!.height).toBe(listBox!.height)
  const contentBox = await page.locator('#content').boundingBox()
  await page.getByTestId('view-switch').getByRole('radio', { name: 'List' }).click()
  await expect(page.getByTestId('issue-list')).toBeVisible()
  const listContent = await page.locator('#content').boundingBox()
  expect(listContent!.width).toBe(contentBox!.width)
  expect(listContent!.height).toBe(contentBox!.height)
  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await expect(page.getByTestId('board')).toBeVisible()
  // Every status is a column, in list order, with counts; an empty one is a strip with its name and 0.
  await expect(page.getByTestId('board-column').getByTestId('column-name')).toHaveText(['Backlog', 'Todo', 'In progress', 'Review', 'Done'])
  await expect(column(page, 'Todo').getByTestId('column-count')).toHaveText('2')
  await expect(column(page, 'Review')).toHaveText('Review0')
  await expect(page.getByTestId('board-card')).toHaveCount(2)

  // Drag Todo → Done.
  await drag(page, card(page, 'Paint the shed'), 'Done')
  await expect.poll(async () => (await api(paint.key)).statusId).toBe(project.statuses.find((s) => s.name === 'Done')!.id)
  await show(page, 'Done')
  await expect(column(page, 'Done').getByTestId('board-card')).toHaveText(/Paint the shed/)
  await expect(column(page, 'Todo').getByTestId('column-count')).toHaveText('1')

  // The "⋯" menu (Shift+F10 on the focused card) → Move to… In progress.
  await page.reload()
  await expect(page.getByTestId('board')).toBeVisible()
  await show(page, 'Done')
  await expect(column(page, 'Done').getByTestId('board-card')).toHaveText(/Paint the shed/)
  await card(page, 'Paint the shed').locator('[data-issue-opener]').focus()
  await page.keyboard.press('Shift+F10')
  const menu = page.getByTestId('card-menu')
  await expect(menu).toBeVisible()
  await menu.getByRole('menuitemradio', { name: 'In progress' }).click()
  await expect.poll(async () => (await api(paint.key)).statusId).toBe(project.statuses.find((s) => s.name === 'In progress')!.id)
  await page.reload()
  await show(page, 'In progress')
  await expect(column(page, 'In progress').getByTestId('board-card')).toHaveText(/Paint the shed/)
})

test('fold columns in place and collapse list groups independently', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  const paint = await create('Paint the shed')
  const inStatus = async (title: string, name: string) => {
    const { id } = await create(title)
    await cmd(page.request, 'issues.SetStatus', { orgId, issueId: id, statusId: project.statuses.find((s) => s.name === name)!.id }, base)
  }
  await inStatus('Read the plans', 'Review')
  await inStatus('Buy the paint', 'Done')
  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}`)
  const list = page.getByTestId('issue-list')
  await expect(list.getByRole('button', { name: /^Done/ })).toHaveAttribute('aria-expanded', 'false')
  await openViewControls(page)
  await activate(await foldAll(page, 'Collapse all'))
  await closeViewControls(page)
  await expect(list.getByRole('button', { expanded: false })).toHaveCount(3)
  await page.reload()
  await openViewControls(page)
  await expect(await foldAll(page, 'Expand all')).toBeVisible()
  if (!isPhone(page)) await page.keyboard.press('Escape')
  await closeViewControls(page)
  await list.getByRole('button', { name: /^Todo/ }).press('Enter')
  await expect(list.getByTestId('issue-row')).toHaveCount(1)
  await openViewControls(page)
  await activate(await foldAll(page, 'Collapse all'))
  await activate(await foldAll(page, 'Expand all'))
  await closeViewControls(page)
  await expect(list.getByTestId('group-head').locator('button[aria-expanded=true]')).toHaveCount(3)

  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await show(page, 'Review')
  const review = column(page, 'Review')
  const toggle = review.getByRole('button', { name: /^(Fold column|Show Review)/ })
  await toggle.press('Enter')
  await expect(toggle).toBeFocused()
  await expect(toggle).toHaveAccessibleName('Show Review, 1 issue')
  await expect(review).toHaveCSS('width', '44px')
  await toggle.press('Space')
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect(review).toHaveCSS('transition-duration', '0s')
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  if (!isPhone(page)) {
    await drag(page, card(page, 'Paint the shed'), 'Review')
    await expect(toggle).toHaveAccessibleName('Show Review, 2 issues')
    await expect.poll(async () => (await (await page.request.get(`${base}/api/v1/o/${orgId}/issue/${paint.key}`)).json()).issue.statusId)
      .toBe(project.statuses.find((s) => s.name === 'Review')!.id)
  }
  await page.reload()
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  if (!isPhone(page)) await expect(review.getByTestId('board-card').filter({ hasText: 'Paint the shed' })).toHaveCount(1)
})

routedTest('grouped by label: a move replaces the label; a refusal snaps back with its reason', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, labels, create } = await setUp(page, base)
  const both = await create('Fix the gate')
  await cmd(page.request, 'issues.ChangeLabels', { orgId, issueId: both.id, add: [labels.Bug, labels.UI], remove: [] }, base)
  const api = async () => (await (await page.request.get(`${base}/api/v1/o/${orgId}/issue/${both.key}`)).json()).issue

  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}?group=label`)
  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await expect(page.getByTestId('board-column').getByTestId('column-name')).toHaveText(['Bug', 'Docs', 'UI', 'No label'])
  // An issue with two labels is in both columns.
  await expect(column(page, 'Bug').getByTestId('board-card')).toHaveCount(1)
  await show(page, 'UI')
  await expect(column(page, 'UI').getByTestId('board-card')).toHaveCount(1)

  // Bug → Docs: labels UI + Docs.
  await show(page, 'Bug')
  await drag(page, column(page, 'Bug').getByTestId('board-card'), 'Docs')
  await expect.poll(async () => [...(await api()).labelIds].sort()).toEqual([labels.Docs, labels.UI].sort())
  await expect(column(page, 'Bug').getByTestId('board-card')).toHaveCount(0)

  // Delete Bug after selecting the move, before the write reaches the server.
  // The live board can update while the server refuses the now-invalid move.
  await show(page, 'Docs')
  const docsCard = column(page, 'Docs').getByTestId('board-card')
  await docsCard.locator('[data-issue-opener]').focus()
  await page.keyboard.press('Shift+F10')
  await page.route('**/api/v1/cmd/issues.ChangeLabels', async (route) => {
    await cmd(page.request, 'issues.DeleteLabel', { orgId, projectId: project.id, labelId: labels.Bug }, base)
    await route.continue()
  }, { times: 1 })
  await page.getByTestId('card-menu').getByRole('menuitemradio', { name: 'Bug' }).click()
  await expect(page.getByTestId('card-error').first()).toContainText('Couldn’t change Fix the gate.')
  await expect(column(page, 'Bug')).toHaveCount(0)
  await show(page, 'Docs')
  await expect(column(page, 'Docs').getByTestId('board-card')).toHaveCount(1)
  expect([...(await api()).labelIds].sort()).toEqual([labels.Docs, labels.UI].sort())
})

test('Back from a card returns to the same filtered board, focus on the card', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  for (const t of ['Paint the shed', 'Paint the fence', 'Mow the lawn']) await create(t)
  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}`)
  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await openViewControls(page)
  await page.getByTestId('filter-text').fill('paint')
  await closeViewControls(page)
  await expect(page.getByTestId('board-card')).toHaveCount(2)
  await expect(page).toHaveURL(/q=paint/)
  await card(page, 'Paint the fence').locator('[data-issue-opener]').click()
  await expect(page.getByTestId('issue-title')).toBeFocused()
  // J/K step through the filtered order: two issues.
  await expect(page.getByTestId('issue-position')).toContainText('of 2')
  await leaveIssue(page)
  await expect(page.getByTestId('board')).toBeVisible()
  await expect(page).toHaveURL(/q=paint/)
  await expect(page.getByTestId('board-card')).toHaveCount(2)
  await expect(card(page, 'Paint the fence').locator('[data-issue-opener]')).toBeFocused()
  await openViewControls(page)
  await expect(page.getByTestId('filter-text')).toHaveValue('paint')
})

/** Real touches on the phone (Chromium's touch emulation): start, moves, end. */
async function touch(page: Page) {
  const cdp = await page.context().newCDPSession(page)
  const send = (type: 'touchStart' | 'touchMove' | 'touchEnd', x = 0, y = 0) =>
    cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] })
  return {
    start: (x: number, y: number) => send('touchStart', x, y),
    async move(from: { x: number; y: number }, to: { x: number; y: number }, steps: number) {
      for (let k = 1; k <= steps; k++) await send('touchMove', from.x + ((to.x - from.x) * k) / steps, from.y + ((to.y - from.y) * k) / steps)
    },
    end: () => send('touchEnd'),
  }
}

const centre = async (l: Locator) => {
  const b = (await l.boundingBox())!
  return { x: b.x + b.width / 2, y: b.y + Math.min(b.height / 2, 24) }
}

test('phone: a held card lifts, opens its menu when let go, and drags to a tab', async ({ page, freshRoot }) => {
  test.skip(!isPhone(page), 'touch on the phone board')
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  const paint = await create('Paint the shed')
  const api = async () => (await (await page.request.get(`${base}/api/v1/o/${orgId}/issue/${paint.key}`)).json()).issue
  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}`)
  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await show(page, 'Todo')
  const t = await touch(page)
  const shed = card(page, 'Paint the shed')

  // Held still, then let go: the card lifts, and its menu opens.
  const at = await centre(shed)
  await t.start(at.x, at.y)
  await expect(shed).toHaveAttribute('data-lifted', '')
  await t.end()
  await expect(page.getByTestId('card-menu')).toBeVisible()
  await expect(page.getByTestId('issue-title')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('card-menu')).toBeHidden()

  // Hold a dragged card at each end of the tab strip until an off-screen
  // destination comes into view. No scrolling the target into view first.
  const tabs = page.getByRole('tablist', { name: 'Columns' })
  const dragToHiddenTab = async (name: string, direction: 'left' | 'right') => {
    const target = tabs.getByRole('tab', { name: new RegExp(name) })
    await expect(target).not.toBeInViewport()
    const from = await centre(shed)
    const strip = (await tabs.boundingBox())!
    const edge = { x: direction === 'right' ? strip.x + strip.width - 10 : strip.x + 10, y: strip.y + strip.height / 2 }
    await t.start(from.x, from.y)
    await expect(shed).toHaveAttribute('data-lifted', '')
    await t.move(from, edge, 10)
    await expect(page.locator('[data-ghost]')).toHaveCount(1)
    await expect(target).toBeInViewport({ ratio: 0.9 })
    const tab = await centre(target)
    await t.move(edge, tab, 4)
    await expect(target).toHaveAttribute('data-over', '')
    await t.end()
    await expect(page.locator('[data-ghost]')).toHaveCount(0)
    await expect.poll(async () => (await api()).statusId).toBe(project.statuses.find((s) => s.name === name)!.id)
  }
  await dragToHiddenTab('Done', 'right')
  await show(page, 'Done')
  await dragToHiddenTab('Backlog', 'left')
  await page.reload()
  await show(page, 'Backlog')
  await expect(column(page, 'Backlog').getByTestId('board-card')).toHaveText(/Paint the shed/)
})

test('phone: a quick sideways swipe on a card moves one column and leaves the card', async ({ page, freshRoot }) => {
  test.skip(!isPhone(page), 'touch on the phone board')
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  const paint = await create('Paint the shed')
  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}`)
  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await show(page, 'Todo')
  const t = await touch(page)
  const bounds = (await card(page, 'Paint the shed').boundingBox())!
  // Start near the card's right edge so the swipe covers more than half
  // a column even when the browser does not give it inertial scrolling.
  const at = { x: bounds.x + bounds.width - 24, y: bounds.y + 12 }
  await t.start(at.x, at.y)
  await t.move(at, { x: 8, y: at.y }, 6)
  await t.end()
  await expect(page.getByTestId('board-tab').filter({ hasText: 'In progress' })).toHaveAttribute('aria-selected', 'true')
  await expect(page.locator('[data-ghost]')).toHaveCount(0)
  await expect(page.locator('[data-testid="board-card"][data-lifted]')).toHaveCount(0)
  const issue = (await (await page.request.get(`${base}/api/v1/o/${orgId}/issue/${paint.key}`)).json()).issue
  expect(issue.statusId).toBe(project.statuses.find((s) => s.name === 'Todo')!.id)
})

test('phone: the column tabs are one tab stop with arrow keys', async ({ page, freshRoot }) => {
  test.skip(!isPhone(page), 'the phone board')
  const base = freshRoot.baseURL
  const { orgId, project } = await setUp(page, base)
  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}`)
  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  const tabs = page.getByRole('tablist', { name: 'Columns' }).getByRole('tab')
  await expect(tabs.and(page.locator('[tabindex="0"]'))).toHaveCount(1)
  await tabs.first().focus()
  await page.keyboard.press('ArrowRight')
  await expect(tabs.nth(1)).toBeFocused()
  await expect(tabs.nth(1)).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tabpanel', { name: /Todo/ })).toBeInViewport({ ratio: 0.9 })
  await page.keyboard.press('End')
  await expect(tabs.last()).toBeFocused()
  await page.keyboard.press('Home')
  await expect(tabs.first()).toHaveAttribute('aria-selected', 'true')
})

async function signInAs(browser: Browser, base: string, username: string): Promise<Page> {
  const ctx = await browser.newContext({ baseURL: base, storageState: { cookies: [], origins: [] } })
  const page = await ctx.newPage()
  await page.goto(base + '/login')
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await page.getByRole('button', { name: 'Sign in to Nucleus' }).click()
  await expect(page).not.toHaveURL(/\/login/, { timeout: 10_000 })
  return page
}

test('read-only users see the board with no drag and no move menu', async ({ page, browser, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  await create('Paint the shed')
  const reader = (await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username: 'reader', password: PASSWORD }, base)).id
  await cmd(page.request, 'org.GrantRole', { orgId, userId: reader, resourceKind: 'project', resourceId: project.id, role: 'read_only' }, base)
  const other = await signInAs(browser, base, 'reader')
  await other.goto(`${base}/o/${orgId}/p/${project.keyPrefix}`)
  await other.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await expect(card(other, 'Paint the shed')).toBeVisible()
  await expect(other.getByTestId('card-menu-button')).toHaveCount(0)
  await expect(card(other, 'Paint the shed')).not.toHaveAttribute('data-movable', '')
})

// ---- the order by hand --------------------------------------------------------

const openManual = async (page: Page, base: string, orgId: string, project: Project) => {
  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}`)
  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await openViewControls(page)
  await page.getByTestId('sort-button').click()
  await page.getByTestId('sort-menu').getByRole('menuitemradio', { name: 'Manual' }).click()
  await expect(page.getByTestId('sort-button')).toHaveAccessibleName('Sort: Manual')
  // It has one direction, so none is offered.
  await page.getByTestId('sort-button').click()
  await expect(page.getByTestId('sort-menu').getByRole('menuitemradio', { name: 'Manual' })).toBeChecked()
  await expect(page.getByTestId('sort-menu').getByRole('menuitemradio', { name: 'Ascending' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('sort-menu')).toHaveCount(0)
  await closeViewControls(page)
  await show(page, 'Todo')
}

const titles = (page: Page, name: string) => column(page, name).getByTestId('card-title')

/** The project's order by hand as the server has it. */
const storedOrder = async (page: Page, base: string, orgId: string, project: Project): Promise<string[]> => {
  const res = await page.request.get(`${base}/api/v1/o/${orgId}/projects/${project.id}/issues?sort=manual`)
  return (await res.json()).issues.map((i: { title: string }) => i.title)
}

/** Drags a card with the mouse to just inside the top or bottom edge of another. */
async function dragNextTo(page: Page, from: Locator, to: Locator, edge: 'above' | 'below') {
  const start = await centre(from)
  await page.mouse.move(start.x, start.y)
  await page.mouse.down()
  await page.mouse.move(start.x + 10, start.y + 10, { steps: 3 })
  await expect(page.locator('[data-ghost]')).toHaveCount(1)
  const b = (await to.boundingBox())!
  await page.mouse.move(b.x + b.width / 2, edge === 'above' ? b.y + 4 : b.y + b.height - 4, { steps: 8 })
  await expect(page.getByTestId('board-drop-line')).toHaveCount(1)
  await page.mouse.up()
  await expect(page.locator('[data-ghost]')).toHaveCount(0)
}

test('sorted by Manual: a card dragged within its column stays there after reload', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  for (const title of ['Cedar', 'Birch', 'Alder']) await create(title)
  await openManual(page, base, orgId, project)
  // New issues are on top.
  await expect(titles(page, 'Todo')).toHaveText(['Alder', 'Birch', 'Cedar'])

  await dragNextTo(page, card(page, 'Alder'), card(page, 'Birch'), 'below')
  await expect(titles(page, 'Todo')).toHaveText(['Birch', 'Alder', 'Cedar'])
  await expect.poll(() => storedOrder(page, base, orgId, project)).toEqual(['Birch', 'Alder', 'Cedar'])
  await dragNextTo(page, card(page, 'Cedar'), card(page, 'Birch'), 'above')
  await expect.poll(() => storedOrder(page, base, orgId, project)).toEqual(['Cedar', 'Birch', 'Alder'])

  // The sort is kept with the project's view, and the order with the project.
  await page.reload()
  await openViewControls(page)
  await expect(page.getByTestId('sort-button')).toHaveAccessibleName('Sort: Manual')
  await closeViewControls(page)
  await expect(titles(page, 'Todo')).toHaveText(['Cedar', 'Birch', 'Alder'])
  await page.getByTestId('view-switch').getByRole('radio', { name: 'List' }).click()
  await expect(page.getByTestId('issue-list').getByTestId('issue-row')).toHaveText([/Cedar/, /Birch/, /Alder/])
})

test('Move up and Move down work from the keyboard, and only sorted by Manual', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  for (const title of ['Cedar', 'Birch', 'Alder']) await create(title)
  await openManual(page, base, orgId, project)
  const main = card(page, 'Birch').locator('[data-issue-opener]')
  const menu = page.getByTestId('card-menu')
  const choose = async (name: string) => {
    await main.focus()
    await page.keyboard.press('Shift+F10')
    await expect(menu).toBeVisible()
    await menu.getByRole('menuitem', { name }).press('Enter')
  }

  await choose('Move up')
  await expect(titles(page, 'Todo')).toHaveText(['Birch', 'Alder', 'Cedar'])
  await expect(page.getByTestId('announcer')).toHaveText('BRD-2 moved up in Todo, now position 1')
  await expect(menu).toBeHidden()
  await expect(main).toBeFocused()
  await choose('Move down')
  await choose('Move down')
  await expect(titles(page, 'Todo')).toHaveText(['Alder', 'Cedar', 'Birch'])
  await expect.poll(() => storedOrder(page, base, orgId, project)).toEqual(['Alder', 'Cedar', 'Birch'])

  // Last in the column: nothing happens, and the item says why.
  await choose('Move down')
  const down = menu.getByRole('menuitem', { name: 'Move down' })
  await expect(down).toHaveAttribute('aria-disabled', 'true')
  await expect(down).toHaveAccessibleDescription('Last here')
  await page.keyboard.press('Escape')

  await openViewControls(page)
  await page.getByTestId('sort-button').click()
  await page.getByTestId('sort-menu').getByRole('menuitemradio', { name: 'Number' }).click()
  await closeViewControls(page)
  await choose('Move up')
  await expect(menu.getByRole('menuitem', { name: 'Move up' })).toHaveAccessibleDescription('Sort by Manual first')
  await page.keyboard.press('Escape')
  expect(await storedOrder(page, base, orgId, project)).toEqual(['Alder', 'Cedar', 'Birch'])
})

test('sorted by Manual: a card dropped in another column lands where it was dropped', async ({ page, freshRoot }) => {
  test.skip(isPhone(page), 'one column at a time on a phone')
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  const backlog = project.statuses.find((s) => s.name === 'Backlog')!.id
  for (const title of ['Cedar', 'Birch']) {
    const { id } = await create(title)
    await cmd(page.request, 'issues.SetStatus', { orgId, issueId: id, statusId: backlog }, base)
  }
  await create('Alder')
  await openManual(page, base, orgId, project)
  await expect(titles(page, 'Backlog')).toHaveText(['Birch', 'Cedar'])
  await dragNextTo(page, card(page, 'Alder'), card(page, 'Birch'), 'below')
  await expect(titles(page, 'Backlog')).toHaveText(['Birch', 'Alder', 'Cedar'])
  await expect.poll(() => storedOrder(page, base, orgId, project)).toEqual(['Birch', 'Alder', 'Cedar'])
  await page.reload()
  await expect(titles(page, 'Backlog')).toHaveText(['Birch', 'Alder', 'Cedar'])
})

test('another person sees a new order live; read-only gives no way to change it', async ({ page, browser, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  for (const title of ['Birch', 'Alder']) await create(title)
  const reader = (await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username: 'reader', password: PASSWORD }, base)).id
  await cmd(page.request, 'org.GrantRole', { orgId, userId: reader, resourceKind: 'project', resourceId: project.id, role: 'read_only' }, base)
  const other = await signInAs(browser, base, 'reader')
  await openManual(other, base, orgId, project)
  await expect(titles(other, 'Todo')).toHaveText(['Alder', 'Birch'])
  await expect(card(other, 'Alder')).not.toHaveAttribute('data-movable', '')
  await expect(other.getByTestId('card-menu-button')).toHaveCount(0)

  await openManual(page, base, orgId, project)
  await dragNextTo(page, card(page, 'Birch'), card(page, 'Alder'), 'above')
  await expect(titles(page, 'Todo')).toHaveText(['Birch', 'Alder'])
  await expect(titles(other, 'Todo')).toHaveText(['Birch', 'Alder'])
})

test('phone: a held card drags within its column', async ({ page, freshRoot }) => {
  test.skip(!isPhone(page), 'touch on the phone board')
  test.slow()
  const base = freshRoot.baseURL
  const { orgId, project, create } = await setUp(page, base)
  for (const title of ['Birch', 'Alder']) await create(title)
  await openManual(page, base, orgId, project)
  const t = await touch(page)
  const alder = card(page, 'Alder')
  const from = await centre(alder)
  const b = (await card(page, 'Birch').boundingBox())!
  await t.start(from.x, from.y)
  await expect(alder).toHaveAttribute('data-lifted', '')
  await t.move(from, { x: from.x, y: b.y + b.height - 4 }, 8)
  await expect(page.getByTestId('board-drop-line')).toHaveCount(1)
  await t.end()
  await expect(titles(page, 'Todo')).toHaveText(['Birch', 'Alder'])
  await expect(page.getByTestId('card-menu')).toHaveCount(0)
  await expect.poll(() => storedOrder(page, base, orgId, project)).toEqual(['Birch', 'Alder'])

  // Held without moving, it still opens its menu.
  const at = await centre(alder)
  await t.start(at.x, at.y)
  await expect(alder).toHaveAttribute('data-lifted', '')
  await t.end()
  await expect(page.getByTestId('card-menu').getByRole('menuitem', { name: 'Move up' })).toBeVisible()
})
