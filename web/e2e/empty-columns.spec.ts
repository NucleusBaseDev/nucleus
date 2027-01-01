import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { closeQuickAdd, cmd, isPhone, isolatedOrg, openQuickAdd } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

// Groups without issues don't show on List, and are narrow strips on the board that open when they are
// needed. Each open column has a + that adds to it.

type Project = { id: string; keyPrefix: string; statuses: { id: string; name: string }[] }

/** A project of its own workspace, with issues by title and status. */
async function setUp(page: Page, issues: Record<string, string> = {}) {
  const { orgId, wsId } = await isolatedOrg(page.request, 'Empty columns')
  const project = await cmd<Project>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: wsId, name: 'Garden', keyPrefix: 'GDN' })
  const create = (title: string, status = 'Todo') => cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId, projectId: project.id, issueId: uuidv7(), title, status })
  for (const [title, status] of Object.entries(issues)) await create(title, status)
  const url = `/o/${orgId}/p/GDN`
  const openBoard = async (search = '') => {
    await page.goto(url + search)
    await activate(page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }))
    await expect(page.getByTestId('board')).toBeVisible()
  }
  /** The status of each issue on the server, by title. */
  const stored = async () => {
    const res = (await (await page.request.get(`/api/v1/o/${orgId}/projects/${project.id}/issues`)).json()) as { issues: { title: string; statusId: string }[] }
    return Object.fromEntries(res.issues.map((i) => [i.title, project.statuses.find((s) => s.id === i.statusId)!.name]))
  }
  return { orgId, project, create, url, openBoard, stored }
}

const column = (page: Page, name: string) => page.getByTestId('board-column').filter({ has: page.getByTestId('column-name').getByText(name, { exact: true }) })
const strip = (page: Page, name: string) => column(page, name).getByRole('button', { name: `${name}, empty. Open` })
const card = (page: Page, title: string) => page.getByTestId('board').getByTestId('board-card').filter({ hasText: title })
const groups = (page: Page) => page.getByTestId('issue-list').getByTestId('group-name')
const box = async (l: Locator) => (await l.boundingBox())!

/** Waits until the columns have opened and closed. */
const still = (page: Page) => page.getByTestId('board-columns').evaluate((el) => Promise.allSettled(el.getAnimations({ subtree: true }).map((a) => a.finished)).then(() => undefined))

const isOpen = async (page: Page, name: string) => {
  await expect(column(page, name)).not.toHaveAttribute('data-folded')
  await still(page)
  expect((await box(column(page, name))).width).toBeGreaterThan(200)
}
const isStrip = async (page: Page, name: string) => {
  await expect(strip(page, name)).toHaveAttribute('aria-expanded', 'false')
  await still(page)
  expect((await box(column(page, name))).width).toBeCloseTo(44, 0)
}

async function showTab(page: Page, name: string) {
  if (isPhone(page)) await activate(page.getByTestId('board-tab').filter({ hasText: name }))
}

test('a group comes and goes with its issues, and the row you are on stays where it is', async ({ page }) => {
  await page.setViewportSize({ width: isPhone(page) ? 390 : 1280, height: 640 })
  const titles = Array.from({ length: 30 }, (_, k) => `Bed ${k + 10}`)
  const { orgId, create, url } = await setUp(page, Object.fromEntries(titles.map((t) => [t, 'Todo'])))
  await page.goto(url)
  await expect(groups(page)).toHaveText(['Todo'])
  const row = (title: string) => page.getByTestId('issue-row').filter({ hasText: title })
  const top = async (title: string) => Math.round((await box(row(title))).y)
  const comesAndGoes = async (title: string) => {
    const before = await top(title)
    const { id } = await create('Seeds', 'Backlog')
    await expect(groups(page)).toHaveText(['Backlog', 'Todo'])
    expect(Math.abs((await top(title)) - before)).toBeLessThanOrEqual(1)
    await cmd(page.request, 'history.TrashItem', { orgId, itemKind: 'issue', itemId: id })
    await expect(groups(page)).toHaveText(['Todo'])
    expect(Math.abs((await top(title)) - before)).toBeLessThanOrEqual(1)
  }
  // At the top of the page, where a browser holds nothing by itself.
  await row('Bed 38').getByRole('link').focus()
  await comesAndGoes('Bed 38')
  // Further down, without a focus: the row in sight.
  await row('Bed 38').getByRole('link').blur()
  await row('Bed 20').evaluate((el) => el.scrollIntoView({ block: 'center' }))
  await comesAndGoes('Bed 20')
})

test('the last issue that leaves a group takes it along, and the focus stays on the issue', async ({ page }) => {
  const { url } = await setUp(page, { Roses: 'Todo', Tulips: 'Backlog' })
  await page.goto(url)
  await expect(groups(page)).toHaveText(['Backlog', 'Todo'])
  const tulips = page.getByTestId('issue-row').filter({ hasText: 'Tulips' })
  await tulips.getByTestId('status-button').press('Enter')
  await page.getByRole('menuitemradio', { name: 'In progress' }).press('Enter')
  await expect(groups(page)).toHaveText(['Todo', 'In progress'])
  await expect(tulips.locator(':focus')).toHaveCount(1)
})

test('an empty column is a strip that opens by pointer and keyboard, until you leave the board', async ({ page }) => {
  const { openBoard } = await setUp(page, { Roses: 'Todo' })
  await openBoard()
  await expect(page.getByTestId('board-column').getByTestId('column-name')).toHaveText(['Backlog', 'Todo', 'In progress', 'Review', 'Done'])
  if (isPhone(page)) await expect(page.getByTestId('board-tab')).toHaveText(['Backlog0', 'Todo1', 'In progress0', 'Review0', 'Done0'])
  await isOpen(page, 'Todo')
  await isStrip(page, 'Backlog')
  await expect(column(page, 'Backlog')).toHaveText('Backlog0')
  // A strip has no +.
  await expect(column(page, 'Backlog').getByTestId('column-add')).toHaveCount(0)

  await activate(strip(page, 'Backlog'))
  await isOpen(page, 'Backlog')
  const fold = column(page, 'Backlog').getByRole('button', { name: 'Fold column, Backlog' })
  await fold.press('Enter')
  await isStrip(page, 'Backlog')
  await expect(strip(page, 'Backlog')).toBeFocused()
  await page.keyboard.press('Space')
  await isOpen(page, 'Backlog')
  await expect(fold).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(column(page, 'Backlog').getByRole('button', { name: 'New issue in Backlog' })).toBeFocused()

  await page.reload()
  await isStrip(page, 'Backlog')
})

test('phone: the tab of an empty status shows its column', async ({ page }) => {
  test.skip(!isPhone(page), 'the phone has the tabs')
  const { openBoard } = await setUp(page, { Roses: 'Todo' })
  await openBoard()
  for (const name of ['Done', 'In progress']) {
    await showTab(page, name)
    await isOpen(page, name)
    await expect(column(page, name)).toBeInViewport({ ratio: 0.9 })
    await expect(page.getByTestId('board-tab').filter({ hasText: name })).toHaveAttribute('aria-selected', 'true')
  }
})

test('with the mouse: strips open around a dragged card without moving its column, take it, and Undo closes them again', async ({ page }) => {
  test.skip(isPhone(page), 'the phone drags by touch')
  await page.setViewportSize({ width: 1280, height: 800 })
  const { openBoard, stored } = await setUp(page, { Roses: 'Todo', Tulips: 'Todo', Weeds: 'Done' })
  await openBoard()
  await isStrip(page, 'Backlog')
  const todo = column(page, 'Todo')
  const [home, at] = [await box(todo), await box(card(page, 'Roses'))]
  await page.mouse.move(at.x + 60, at.y + 20)
  await page.mouse.down()
  await page.mouse.move(at.x + 70, at.y + 26, { steps: 3 })
  await expect(page.locator('[data-ghost]')).toHaveCount(1)
  // At every step of the way, and after it.
  for (const name of ['Backlog', 'In progress', 'Review']) await expect(column(page, name)).not.toHaveAttribute('data-folded')
  expect(Math.abs((await box(todo)).x - home.x)).toBeLessThanOrEqual(2)
  await isOpen(page, 'In progress')
  const held = await box(todo)
  expect(Math.abs(held.x - home.x)).toBeLessThanOrEqual(2)
  expect(held.width).toBeCloseTo(home.width, 0)

  // The board still scrolls at its edge, to a column that isn't in sight.
  const board = await box(page.getByTestId('board-columns'))
  const review = column(page, 'Review')
  const right = board.x + board.width
  for (let i = 0; i < 80 && (await box(review)).x + 120 > right; i++) await page.mouse.move(right - 10 - (i % 2) * 4, at.y + 30)
  const target = await box(review)
  await page.mouse.move(target.x + 60, target.y + 60, { steps: 5 })
  await expect(review).toHaveAttribute('data-over', '')
  await page.mouse.up()
  await expect(review.getByTestId('board-card')).toHaveText(/Roses/)
  await isStrip(page, 'In progress')
  await expect(review).toBeInViewport({ ratio: 0.9 })
  await expect.poll(stored).toMatchObject({ Roses: 'Review' })

  await page.getByTestId('message').getByRole('button', { name: 'Undo' }).click()
  await expect(todo.getByTestId('board-card')).toHaveCount(2)
  await isStrip(page, 'Review')
  await expect(card(page, 'Roses').getByRole('link')).toBeFocused()
  await expect.poll(stored).toMatchObject({ Roses: 'Todo' })

  // A drag given up over an opened strip closes them too, and moves nothing.
  const again = await box(card(page, 'Roses'))
  await page.mouse.move(again.x + 60, again.y + 20)
  await page.mouse.down()
  await page.mouse.move(again.x + 70, again.y + 26, { steps: 3 })
  await isOpen(page, 'In progress')
  const over = await box(column(page, 'In progress'))
  await page.mouse.move(over.x + 30, over.y + 60, { steps: 5 })
  await expect(column(page, 'In progress')).toHaveAttribute('data-over', '')
  await page.keyboard.press('Escape')
  await expect(page.locator('[data-ghost]')).toHaveCount(0)
  await page.mouse.up()
  for (const name of ['Backlog', 'In progress', 'Review']) await isStrip(page, name)
  await expect(todo.getByTestId('board-card')).toHaveCount(2)
  expect(await stored()).toMatchObject({ Roses: 'Todo' })
})

test('by touch: a card drops on a strip beside its column', async ({ page }) => {
  test.skip(!isPhone(page), 'touch on the phone board')
  const { openBoard, stored } = await setUp(page, { Roses: 'Todo', Tulips: 'Todo' })
  await openBoard()
  await showTab(page, 'Todo')
  await expect(column(page, 'Todo')).toBeInViewport({ ratio: 0.9 })
  await still(page)
  const cdp = await page.context().newCDPSession(page)
  const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', x = 0, y = 0) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] })
  const at = await box(card(page, 'Roses'))
  const [x, y] = [at.x + 60, at.y + 24]
  await touch('touchStart', x, y)
  await expect(card(page, 'Roses')).toHaveAttribute('data-lifted', '')
  await touch('touchMove', x + 10, y + 10)
  await expect(page.locator('[data-ghost]')).toHaveCount(1)
  await isOpen(page, 'In progress')
  const target = column(page, 'In progress')
  const width = page.viewportSize()!.width
  for (let i = 0; i < 80 && (await box(target)).x + 60 > width; i++) await touch('touchMove', width - 8 - (i % 2) * 4, y + 30)
  const to = await box(target)
  await touch('touchMove', Math.min(to.x + 30, width - 4), y + 30)
  await expect(target).toHaveAttribute('data-over', '')
  await touch('touchEnd')
  await expect(target.getByTestId('board-card')).toHaveText(/Roses/)
  await expect.poll(stored).toMatchObject({ Roses: 'In progress', Tulips: 'Todo' })
})

test('from the keyboard: Move to an empty column opens it and keeps the card in sight', async ({ page }) => {
  await page.setViewportSize({ width: isPhone(page) ? 390 : 900, height: 800 })
  const { openBoard, stored } = await setUp(page, { Roses: 'Todo', Tulips: 'Todo' })
  await openBoard()
  await showTab(page, 'Todo')
  await card(page, 'Roses').getByRole('link').focus()
  await page.keyboard.press('Shift+F10')
  await page.getByTestId('card-menu').getByRole('menuitemradio', { name: 'Done' }).press('Enter')
  await expect(column(page, 'Done').getByTestId('board-card')).toHaveText(/Roses/)
  await isOpen(page, 'Done')
  await expect(card(page, 'Roses').getByRole('link')).toBeFocused()
  await expect(card(page, 'Roses')).toBeInViewport({ ratio: 0.9 })
  await expect.poll(stored).toMatchObject({ Roses: 'Done' })
})

test('with a filter on, only the issues that match count', async ({ page }) => {
  const { openBoard, url } = await setUp(page, { Roses: 'Todo', Tulips: 'Backlog' })
  await openBoard('?q=roses')
  await isStrip(page, 'Backlog')
  await isOpen(page, 'Todo')
  await activate(page.getByTestId('view-switch').getByRole('radio', { name: 'List' }))
  await expect(groups(page)).toHaveText(['Todo'])
  // Nothing matches: one message, and it isn't the one of an empty project.
  await page.goto(`${url}?q=zzz`)
  await expect(page.getByTestId('filtered-empty')).toContainText('No issues match these filters.')
  await expect(page.getByTestId('no-issues')).toHaveCount(0)
  await activate(page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }))
  await isStrip(page, 'Todo')
})

test('a project without issues says how to add the first one, on List and Board', async ({ page }) => {
  const { url } = await setUp(page)
  await page.goto(url)
  const message = page.getByTestId('no-issues')
  const words = `No issues yetWrite the first one ${isPhone(page) ? 'with + below' : 'in the field above'}, or let an agent file it.`
  await expect(message).toHaveText(words)
  await expect(groups(page)).toHaveCount(0)
  await activate(page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }))
  await expect(message).toHaveText(words)
  await isStrip(page, 'Todo')
  const field = await openQuickAdd(page)
  await field.fill('Roses')
  await field.press('Enter')
  await closeQuickAdd(page)
  await expect(message).toHaveCount(0)
  await isOpen(page, 'Todo')
  await expect(column(page, 'Todo').getByTestId('board-card')).toHaveText(/Roses/)
  await activate(page.getByTestId('view-switch').getByRole('radio', { name: 'List' }))
  await expect(groups(page)).toHaveText(['Todo'])
})

for (const by of ['pointer', 'keyboard'] as const) {
  test(`a column's + adds issues to that column, one after the other (${by})`, async ({ page }) => {
    const { openBoard, stored } = await setUp(page, { Roses: 'Todo', Tulips: 'In progress' })
    const press = (l: Locator) => (by === 'pointer' ? activate(l) : l.press('Enter'))
    await openBoard()
    // On an empty column, once it is opened.
    await showTab(page, 'Review')
    if (!isPhone(page)) await press(strip(page, 'Review'))
    await isOpen(page, 'Review')
    const add = column(page, 'Review').getByRole('button', { name: 'New issue in Review' })
    if (isPhone(page)) {
      const size = await box(add)
      expect(Math.min(size.width, size.height)).toBeGreaterThanOrEqual(44)
    }
    await press(add)
    const field = page.getByRole('textbox', { name: 'New issue title, in Review' })
    await expect(field).toBeFocused()
    if (isPhone(page)) await expect(page.getByRole('dialog', { name: 'New issue in Review' })).toBeVisible()
    else await expect(page.getByTestId('quick-add-place')).toHaveText('Review')
    for (const title of ['Lilies', 'Ferns']) {
      await field.fill(title)
      await page.keyboard.press('Enter')
      await expect(field).toHaveValue('')
      await expect(field).toBeFocused()
      await expect(column(page, 'Review').getByTestId('board-card').filter({ hasText: title })).toBeInViewport()
    }
    await expect.poll(stored).toMatchObject({ Lilies: 'Review', Ferns: 'Review', Roses: 'Todo' })

    // Left empty, the field adds to the project again.
    if (isPhone(page)) {
      await closeQuickAdd(page)
      await expect(add).toBeFocused()
    } else {
      await page.keyboard.press('Escape')
      await expect(page.getByTestId('quick-add-place')).toHaveCount(0)
    }
    await (await openQuickAdd(page)).fill('Moss')
    await page.keyboard.press('Enter')
    await expect.poll(stored).toMatchObject({ Moss: 'Todo' })
  })
}

test('an issue added to a column that is folded, or from List by then, is not called hidden', async ({ page }) => {
  test.skip(isPhone(page), 'the phone adds in a sheet, over the board')
  const { openBoard } = await setUp(page, { Roses: 'Todo' })
  await openBoard()
  const field = page.getByTestId('quick-add')
  const start = async (title: string) => {
    await activate(column(page, 'Todo').getByRole('button', { name: 'New issue in Todo' }))
    await field.fill(title)
  }
  await start('Lilies')
  await activate(column(page, 'Todo').getByRole('button', { name: 'Fold column, Todo' }))
  await field.press('Enter')
  await expect(column(page, 'Todo')).toContainText('2')
  await expect(page.getByTestId('message')).toHaveCount(0)
  await activate(column(page, 'Todo').getByRole('button'))
  await isOpen(page, 'Todo')

  await start('Ferns')
  await activate(page.getByTestId('view-switch').getByRole('radio', { name: 'List' }))
  await field.press('Enter')
  await expect(page.getByTestId('issue-row').filter({ hasText: 'Ferns' })).toBeVisible()
  await expect(page.getByTestId('message')).toHaveCount(0)
})

test('the + gives the value the board is grouped by, and says when a filter hides the new issue', async ({ page }) => {
  const { orgId, project, openBoard } = await setUp(page, { Roses: 'Todo' })
  const labelId = uuidv7()
  await cmd(page.request, 'issues.CreateLabel', { orgId, projectId: project.id, labelId, name: 'Shade', color: 'jade' })
  await cmd(page.request, 'issues.CreateIssue', { orgId, projectId: project.id, issueId: uuidv7(), title: 'Tulips', priority: 'high' })
  const add = async (name: string, title: string) => {
    await activate(page.getByRole('button', { name }))
    await page.getByTestId('quick-add').fill(title)
    await page.keyboard.press('Enter')
  }
  await openBoard('?group=priority&q=t')
  await showTab(page, 'High')
  await add('New issue with High priority', 'Asters')
  await expect(column(page, 'High').getByTestId('board-card')).toHaveCount(2)
  await page.getByTestId('quick-add').fill('Moss')
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('message')).toContainText('“Moss” was added with High priority, but this view doesn’t show it')

  await openBoard('?group=label')
  await showTab(page, 'Shade')
  if (!isPhone(page)) await activate(strip(page, 'Shade'))
  await add('New issue with label Shade', 'Ferns')
  await expect(column(page, 'Shade').getByTestId('board-card')).toHaveText(/Ferns/)
  await expect.poll(async () => {
    const { issues } = (await (await page.request.get(`/api/v1/o/${orgId}/projects/${project.id}/issues`)).json()) as { issues: { title: string; labelIds?: string[] }[] }
    return issues.find((i) => i.title === 'Ferns')?.labelIds
  }).toEqual([labelId])
})
