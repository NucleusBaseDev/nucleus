import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { closeQuickAdd, cmd, createPage, isolatedOrg, openQuickAdd } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

/** A project of its own workspace, with these issues, each in Todo or in its status. */
async function setUp(page: Page, titles: string[] = [], statuses: string[] = []) {
  const org = await isolatedOrg(page.request, 'Project looks')
  const project = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Looks', keyPrefix: 'LOOK' })
  const keys: string[] = []
  for (const [k, title] of titles.entries()) {
    keys.push((await cmd<{ key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, projectId: project.id, issueId: uuidv7(), title, status: statuses[k] })).key)
  }
  return { org, keys, url: `/o/${org.orgId}/p/${project.keyPrefix}` }
}

const viewSwitch = (page: Page) => page.getByTestId('view-switch')
const box = async (target: ReturnType<Page['locator']>) => (await target.boundingBox())!

async function show(page: Page, mode: 'Board' | 'List') {
  await activate(viewSwitch(page).getByRole('radio', { name: mode }))
  await expect(page.getByTestId(mode === 'Board' ? 'board' : 'issue-list')).toBeVisible()
}

test('desktop: every toolbar control is as tall as the switch, and the board uses the whole box', async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 900 })
  const { url } = await setUp(page, [1, 2, 3, 4, 5].map((n) => `Paint shed ${n}`), ['Backlog', 'Todo', 'In progress', 'Review', 'Done'])
  await page.goto(`${url}?q=paint`)
  const toolbar = page.getByRole('group', { name: 'View', exact: true })
  const fields = page.getByTestId('project-fields')
  const sizes: unknown[] = []
  for (const mode of ['List', 'Board'] as const) {
    await show(page, mode)
    // FEN-254
    const { height } = await box(viewSwitch(page))
    const controls = [page.getByTestId('filter-button'), page.getByTestId('filter-clear'), page.getByTestId('sort-button'), page.getByTestId('group-button')]
    for (const control of controls) expect((await box(control)).height, `${mode}: ${await control.innerText()}`).toBe(height)
    sizes.push([await box(toolbar), await box(page.locator('#content'))])
  }
  // FEN-260
  expect(sizes[1]).toEqual(sizes[0])
  const { y, height } = await box(fields)
  await show(page, 'List')
  // The field and the title filter end where the list does, which has a limit.
  expect(await box(fields)).toMatchObject({ y, height, width: (await box(page.getByTestId('issue-list'))).width })
  await show(page, 'Board')
  const inner = await page.locator('#content').evaluate((el) => {
    const s = getComputedStyle(el)
    return el.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight)
  })
  const columns = page.getByTestId('board-columns')
  expect((await box(columns)).width).toBeCloseTo(inner, 0)
  expect(await columns.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
  // Columns that don't fit scroll inside the board, not the page.
  await page.setViewportSize({ width: 1000, height: 900 })
  await expect.poll(() => columns.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeGreaterThan(0)
  expect(await page.locator('#content').evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
})

test('phone: one short toolbar row, and the Filter sheet has the rest', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  const { url } = await setUp(page, ['Mow the lawn', 'Paint the shed'])
  await page.goto(url)
  const filter = page.getByTestId('filter-button')
  // FEN-258, FEN-259
  for (const mode of ['List', 'Board'] as const) {
    await show(page, mode)
    for (const width of [390, 320]) {
      await page.setViewportSize({ width, height: 844 })
      const [a, b] = [await box(viewSwitch(page)), await box(filter)]
      expect([b.y, b.height], `${mode} at ${width}`).toEqual([a.y, a.height])
    }
    await page.setViewportSize({ width: 390, height: 844 })
    for (const id of ['quick-add', 'filter-text', 'sort-button', 'group-button']) await expect(page.getByTestId(id)).toHaveCount(0)
  }
  expect((await box(page.getByTestId('board-column').first())).y).toBeLessThan(300)

  // By keyboard: the sheet opens on its title, and Esc returns to the button.
  await show(page, 'List')
  await filter.press('Enter')
  const sheet = page.getByRole('dialog', { name: 'Filter, sort and group' })
  await expect(sheet.getByRole('heading', { name: 'Filter, sort and group' })).toBeFocused()
  const search = sheet.getByRole('searchbox', { name: 'Filter issues by title' })
  await search.fill('zzz')
  await search.press('Escape')
  await expect(search).toHaveValue('')
  await expect(sheet).toBeVisible()
  await search.fill('paint')
  // Closed at once: what was typed still counts.
  await activate(sheet.getByRole('button', { name: 'Close' }))
  await expect(sheet).toHaveCount(0)
  await expect(filter).toBeFocused()
  const titles = page.getByTestId('issue-list').getByTestId('row-title')
  await expect(titles).toHaveText(['Paint the shed'])
  // The title filter shows, and clears, without the sheet.
  await expect(filter).toHaveAccessibleName('Filter, 1 on')
  const chip = page.getByRole('button', { name: 'Clear title filter: paint' })
  await expect(chip).toHaveText('Title: paint')
  await activate(chip)
  await expect(titles).toHaveText(['Paint the shed', 'Mow the lawn'])
  await expect(chip).toHaveCount(0)
  await expect(filter).toBeFocused()

  // Sort, group and a filter, from the sheet.
  await activate(filter)
  await sheet.getByRole('button', { name: /^Sort/ }).press('Enter')
  await page.getByRole('menuitemradio', { name: 'Title' }).press('Enter')
  await expect(sheet.getByRole('button', { name: 'Sort: Title, ascending' })).toBeFocused()
  await activate(sheet.getByRole('button', { name: /^Group/ }))
  await activate(page.getByRole('menuitemradio', { name: 'No grouping' }))
  await expect(page).toHaveURL(/group=none/)
  const todo = sheet.getByRole('group', { name: 'Status' }).getByRole('checkbox', { name: 'Todo' })
  await todo.press('Space')
  await expect(todo).toBeChecked()
  await page.keyboard.press('Escape')
  await expect(filter).toHaveAccessibleName('Filter, 1 on')
  await expect(titles).toHaveText(['Mow the lawn', 'Paint the shed'])
})

test('phone: the + button adds to the open project from the list and the board', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  const { url } = await setUp(page)
  await page.goto(url)
  await show(page, 'Board')
  // FEN-255
  const add = page.getByRole('button', { name: 'New issue', exact: true })
  const { width, height } = await box(add)
  expect([width, height]).toEqual([48, 48])
  // FEN-259: with no issue yet, then from the list.
  const field = await openQuickAdd(page)
  await expect(page.getByRole('dialog', { name: 'New issue in Looks' })).toBeVisible()
  await field.fill('First from the board')
  await field.press('Enter')
  await expect(field).toHaveValue('')
  await expect(field).toBeFocused()
  await closeQuickAdd(page)
  await expect(add).toBeFocused()
  await expect(page.getByTestId('board-card')).toHaveText(/First from the board/)
  await show(page, 'List')
  // What was typed and not sent is there when the sheet opens again.
  await (await openQuickAdd(page)).fill('Second from the list')
  await closeQuickAdd(page)
  await expect(await openQuickAdd(page)).toHaveValue('Second from the list')
  await page.keyboard.press('Enter')
  await closeQuickAdd(page)
  await expect(page.getByTestId('issue-list').getByTestId('row-title')).toHaveText(['Second from the list', 'First from the board'])
})

test('phone: the + button stays off issues, knowledge pages and Settings', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  const { org, url, keys } = await setUp(page, ['Paint the shed'])
  const pageId = await createPage(page.request, org)
  const add = page.getByRole('button', { name: 'New issue' })
  const o = `/o/${org.orgId}`
  for (const path of [url, `${o}/w/${org.wsId}/today`, `${o}/search`, `${o}/w/${org.wsId}/activity`]) {
    await page.goto(path)
    await expect(add, path).toBeVisible()
  }
  // FEN-266, FEN-270, FEN-274. The Search tab stands for the whole bar.
  const query = `?org=${org.orgId}`
  for (const [path, heading] of [
    [`${o}/issue/${keys[0]}`, /Paint the shed/], [`${o}/page/${pageId}`, /./], [`/settings/level${query}`, /./],
    [`/settings/accessibility${query}`, /Accessibility/], [`/settings/tokens${query}`, /./], [`/settings/password${query}`, /./],
  ] as const) {
    await page.goto(path)
    await expect(page.getByRole('main').getByRole('heading', { level: 1, name: heading }).or(page.getByTestId('issue-title')).or(page.getByTestId('editor')).first(), path).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Main' }).getByText('Search'), path).toBeVisible()
    await expect(add, path).toHaveCount(0)
  }
})
