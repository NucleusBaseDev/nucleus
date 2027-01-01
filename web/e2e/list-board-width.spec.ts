import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, isolatedOrg } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

// List and Board use the width of the content box, with the rail shown and hidden; List up to a limit.
// Hiding or showing the rail keeps the place, and a phone opens the board at a column with issues.

const LIST_MAX = 1440
const COLUMN_MIN = 264

/** A project of its own workspace, with as many issues in each of these statuses; statuses it lacks are made. */
async function setUp(page: Page, issues: Record<string, number>) {
  const { orgId, wsId } = await isolatedOrg(page.request, 'Widths')
  const project = await cmd<{ id: string; statuses: { name: string }[] }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: wsId, name: 'Wide', keyPrefix: 'WIDE' })
  for (const [status, count] of Object.entries(issues)) {
    if (!project.statuses.some((s) => s.name === status)) await cmd(page.request, 'issues.CreateStatus', { orgId, projectId: project.id, statusId: uuidv7(), name: status, category: 'started' })
    for (let n = 1; n <= count; n++) await cmd(page.request, 'issues.CreateIssue', { orgId, projectId: project.id, issueId: uuidv7(), title: `${status} work on two lines of a narrow card ${n}`, status, priority: 'high' })
  }
  return { url: `/o/${orgId}/p/WIDE`, today: `/o/${orgId}/w/${wsId}/today` }
}

const box = async (target: Locator) => (await target.boundingBox())!
const columns = (page: Page) => page.getByTestId('board-columns')

async function show(page: Page, mode: 'Board' | 'List') {
  await activate(page.getByTestId('view-switch').getByRole('radio', { name: mode }))
  await expect(page.getByTestId(mode === 'Board' ? 'board' : 'issue-list')).toBeVisible()
}

/** The room the content box has between its sides. */
const room = (page: Page) => page.locator('#content').evaluate((el) => {
  const s = getComputedStyle(el)
  return el.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight)
})

/** Hides or shows the rail and waits until the box has its new width. */
async function rail(page: Page, to: 'Hide' | 'Show') {
  await page.getByRole('button', { name: `${to} navigation` }).click()
  await expect(page.getByRole('button', { name: `${to === 'Hide' ? 'Show' : 'Hide'} navigation` })).toBeVisible()
  await page.evaluate(() => Promise.allSettled(document.getAnimations().filter((a) => a.effect?.getComputedTiming().iterations !== Infinity).map((a) => a.finished)).then(() => undefined))
}

test('desktop: List and Board fill the box at every width, with and without the rail', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 })
  const { url, today } = await setUp(page, { Backlog: 1, Todo: 1, 'In progress': 1, Review: 1, Testing: 1, 'To check': 1, Released: 1, Done: 1 })
  await page.goto(url)
  const row = page.getByTestId('issue-row').filter({ hasText: 'Todo work' })
  const seen: { title: number; priority: number; key: number; inner: number; whole: number }[] = []
  for (const width of [1280, 1440, 1920, 2560]) {
    await page.setViewportSize({ width, height: 900 })
    for (const to of ['Hide', 'Show'] as const) {
      // First with the rail, then without; the second click brings it back for the next width.
      const at = `${width} px, rail ${to === 'Hide' ? 'shown' : 'hidden'}`
      await show(page, 'List')
      const inner = await room(page)
      const wanted = Math.min(inner, LIST_MAX)
      for (const part of [page.getByTestId('issue-list'), row, page.getByTestId('project-fields')]) expect((await box(part)).width, at).toBeCloseTo(wanted, 0)
      const sizes = { title: (await box(row.getByTestId('row-title'))).width, priority: (await box(row.getByRole('img', { name: 'Priority: High' }))).width, key: (await box(row.getByTestId('row-key'))).width }
      await show(page, 'Board')
      expect((await box(columns(page))).width, at).toBeCloseTo(inner, 0)
      const wide = await columns(page).evaluate((el) => [...el.children].map((c) => c.getBoundingClientRect()).map((r) => ({ width: r.width, right: r.right - el.getBoundingClientRect().left })))
      expect(Math.min(...wide.map((c) => c.width)), at).toBeGreaterThanOrEqual(COLUMN_MIN - 0.5)
      // Up to the last one: where all fit, they share the rest.
      expect(Math.max(...wide.map((c) => c.right)), at).toBeGreaterThanOrEqual(inner - 1)
      seen.push({ ...sizes, inner, whole: wide.filter((c) => c.right <= inner + 1).length })
      await rail(page, to)
    }
  }
  // The title takes the extra room, and the rest keeps its width.
  expect(seen.at(-1)!.title - seen[0].title).toBeGreaterThan(400)
  for (const s of seen) expect([s.key, s.priority]).toEqual([seen[0].key, seen[0].priority])
  // More room, more columns; without the rail too.
  const byRoom = [...seen].sort((a, b) => a.inner - b.inner).map((s) => s.whole)
  expect(byRoom).toEqual([...byRoom].sort((a, b) => a - b))
  expect(seen[1].whole).toBeGreaterThan(seen[0].whole)
  expect(seen.at(-1)!.whole).toBe(8)

  await page.goto(today)
  await expect(page.getByTestId('today')).toBeVisible()
  expect((await box(page.getByTestId('today'))).width).toBe(960)
})

test('desktop: hiding and showing the rail keeps the place in List and on the board', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 600 })
  const { url } = await setUp(page, { Backlog: 1, Todo: 14, 'In progress': 1, Review: 1, Done: 1 })
  await page.goto(url)
  const top = () => page.locator('#content').evaluate((el) => Math.round(el.scrollTop))
  const left = () => columns(page).evaluate((el) => Math.round(el.scrollLeft))

  const row = page.getByTestId('issue-row').filter({ hasText: 'Todo work' }).nth(6)
  await expect(row).toBeVisible()
  await page.locator('#content').evaluate((el) => el.scrollTo(0, 300))
  await expect.poll(top).toBe(300)
  const y = (await box(row)).y
  for (const to of ['Hide', 'Show'] as const) {
    await rail(page, to)
    expect((await box(row)).y, to).toBeCloseTo(y, 0)
  }
  expect(await top()).toBe(300)

  // The board, at its right and lower ends: with the rail hidden there is less to scroll both ways.
  await show(page, 'Board')
  await columns(page).evaluate((el) => el.scrollTo(el.scrollWidth, 0))
  await page.locator('#content').evaluate((el) => el.scrollTo(0, el.scrollHeight))
  await expect.poll(left).toBeGreaterThan(100)
  await expect.poll(top).toBeGreaterThan(300)
  const was = [await left(), await top()]
  await rail(page, 'Hide')
  expect(await left()).toBeLessThan(was[0])
  await rail(page, 'Show')
  await expect.poll(async () => [await left(), await top()]).toEqual(was)
})

test('phone: the board opens at the first column with issues, and the strips before it are a swipe away', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  const { url } = await setUp(page, { Todo: 2 })
  await page.goto(url)
  await show(page, 'Board')
  const column = (name: string) => page.getByTestId('board-column').filter({ has: page.getByTestId('column-name').getByText(name, { exact: true }) })
  await expect(page.getByRole('tab', { name: /^Todo/ })).toHaveAttribute('aria-selected', 'true')
  const [board, todo] = [await box(columns(page)), await box(column('Todo'))]
  expect(todo.x).toBeCloseTo(board.x, 0)
  expect(todo.x + todo.width).toBeLessThanOrEqual(board.x + board.width)
  // Back to the strip: the board doesn't return by itself.
  await columns(page).evaluate((el) => el.scrollTo({ left: 0, behavior: 'instant' }))
  await expect(page.getByRole('tab', { name: /^Backlog/ })).toHaveAttribute('aria-selected', 'true')
  await expect(column('Backlog').getByRole('button', { name: 'Backlog, empty. Open' })).toBeInViewport({ ratio: 1 })
})
