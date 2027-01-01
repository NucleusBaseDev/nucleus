import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, isolatedOrg, uniq } from './kb-helpers.ts'
import { expect, test } from './test.ts'

// An issue's row below 600 px: its title has the full width and up to two lines, with the key and the
// rest on a line below it, the same wherever issues are listed.

// As long as a title should be.
const LONG = 'Show what people need most when they open Nucleus.'

type Issue = { id: string; key: string }

/** Signs in as a member of a project with issues nested four deep, all assigned to them, due today and of high priority, with a label. */
async function setUp(page: Page) {
  const org = await isolatedOrg(page.request, 'Phone rows')
  const [userId, username, password] = [uuidv7(), uniq('rows').replace(' ', '-'), 'member password 1234']
  await cmd(page.request, 'org.CreateUser', { userId, username, password })
  await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'workspace', resourceId: org.wsId, role: 'editor' })
  const { today } = (await (await page.request.get(`/api/v1/o/${org.orgId}/today?workspaceId=${org.wsId}`)).json()) as { today: string }
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Rows', keyPrefix: 'ROWS' })
  const labelId = uuidv7()
  await cmd(page.request, 'issues.CreateLabel', { orgId: org.orgId, projectId: project.id, labelId, name: 'Today', color: 'rose' })
  const made: Issue[] = []
  for (const title of ['Parent', LONG, 'Third level of this work', 'Fourth level of this work']) {
    const issue = await cmd<Issue>(page.request, 'issues.CreateIssue', {
      orgId: org.orgId, projectId: project.id, issueId: uuidv7(), title, priority: 'high', ...(made.length ? { parent: made.at(-1)!.key } : {}),
    })
    const on = { orgId: org.orgId, issueId: issue.id }
    await cmd(page.request, 'issues.SetAssignee', { ...on, assigneeId: userId })
    await cmd(page.request, 'issues.SetDueDate', { ...on, dueDate: today })
    await cmd(page.request, 'issues.ChangeLabels', { ...on, add: [labelId] })
    made.push(issue)
  }
  expect((await page.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password } } })).ok()).toBe(true)
  const o = `/o/${org.orgId}`
  return { org, project, made, list: `${o}/p/ROWS`, today: `${o}/w/${org.wsId}/today`, parent: `${o}/issue/${made[0].key}`, search: `${o}/search?q=Nucleus` }
}

const box = async (target: Locator) => (await target.boundingBox())!
const line = (page: Page, title: string) => page.getByRole('main').getByTestId('row-line').filter({ hasText: title })

/** As wide as the widest font a computer may bring. */
const wideFont = (page: Page) => page.evaluate(() => document.documentElement.style.setProperty('--font-ui', 'Verdana, "DejaVu Sans", sans-serif'))

/** How wide and high the area is that presses the button, through its middle. */
const reach = (button: Locator) => button.evaluate((el) => {
  const r = el.getBoundingClientRect()
  const [x, y] = [r.x + r.width / 2, r.y + r.height / 2]
  const far = (dx: number, dy: number) => {
    let n = 0
    while (n < 60 && el.contains(document.elementFromPoint(x + dx * (n + 1), y + dy * (n + 1)))) n++
    return n
  }
  return [far(-1, 0) + far(1, 0) + 1, far(0, -1) + far(0, 1) + 1]
})

test('phone: a title of 50 characters shows in full in every list, above the key and the rest', async ({ page }) => {
  expect(LONG).toHaveLength(50)
  await page.setViewportSize({ width: 375, height: 812 })
  const urls = await setUp(page)
  for (const place of ['list', 'today', 'parent', 'search'] as const) {
    await page.goto(urls[place])
    const row = line(page, LONG)
    const title = row.getByTestId('row-title')
    await expect(title, place).toBeVisible()
    for (const font of ['own', 'wide']) {
      if (font === 'wide') await wideFont(page)
      const at = `${place}, ${font} font`
      expect(await title.evaluate((el) => el.scrollHeight - el.clientHeight), at).toBeLessThanOrEqual(0)
      const [whole, words, key] = [await box(row), await box(title), await box(row.getByTestId('row-key'))]
      expect(whole.height, at).toBeGreaterThanOrEqual(62)
      // To the row's right edge: nothing stands beside it.
      expect(whole.x + whole.width - words.x - words.width, at).toBeLessThanOrEqual(4)
      expect(key.y, at).toBeGreaterThanOrEqual(words.y + words.height)
      expect(key.x, at).toBeCloseTo(words.x, 0)
    }
    if (place !== 'search') {
      const [priority, key] = [await box(row.getByRole('img', { name: 'Priority: High' })), await box(row.getByTestId('row-key'))]
      expect(Math.abs(priority.y + priority.height / 2 - key.y - key.height / 2), place).toBeLessThan(3)
      await expect(row.getByText(/^Due /), place).toHaveCount(1)
    }
  }
})

test('phone: the status and the row’s menu are easy to touch, and clear of the rest', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  const { list } = await setUp(page)
  await page.goto(list)
  const row = line(page, 'Parent')
  const status = row.getByTestId('status-button')
  await expect(status).toHaveAccessibleName('Status: Todo, change status')
  // Beside the arrow of a parent too. Half a pixel may be lost at each end.
  for (const button of [status, row.getByTestId('sub-issues-toggle'), line(page, LONG).getByTestId('status-button')]) expect(Math.min(...(await reach(button)))).toBeGreaterThanOrEqual(43)
  const menu = row.getByRole('button', { name: /^Actions for/ })
  const { width, height } = await box(menu)
  expect(Math.min(width, height)).toBeGreaterThanOrEqual(44)
  // It stands on the second line, clear of the title and the assignee.
  const [title, assignee, dots] = [await box(row.getByTestId('row-title')), await box(row.getByText('Assigned to').locator('..')), await box(menu.locator('svg'))]
  expect(dots.y).toBeGreaterThan(title.y + title.height)
  expect(dots.x).toBeGreaterThan(assignee.x + assignee.width)
})

test('phone: a touch on the title of a linked issue never reaches the button that removes the link', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  const { org, project, made, parent } = await setUp(page)
  // One title of two lines, and one of one.
  const short = await cmd<Issue>(page.request, 'issues.CreateIssue', { orgId: org.orgId, projectId: project.id, issueId: uuidv7(), title: 'Short' })
  for (const to of [made[1], short]) await cmd(page.request, 'links.LinkIssues', { orgId: org.orgId, linkId: uuidv7(), fromIssueId: made[0].id, toIssueId: to.id, type: 'blocks' })
  await page.goto(parent)
  const links = page.getByTestId('issue-link')
  await expect(links).toHaveCount(2)
  for (const title of [LONG, 'Short']) {
    const row = links.filter({ hasText: title })
    const [words, button, whole] = [await box(row.getByTestId('row-title')), await box(row.getByTestId('issue-link-remove')), await box(row.getByTestId('row-line'))]
    expect(Math.min(button.width, button.height), title).toBeGreaterThanOrEqual(44)
    expect(button.y, title).toBeGreaterThanOrEqual(words.y + words.height)
    expect(button.y + button.height, title).toBeLessThanOrEqual(whole.y + whole.height)
  }
})

test('phone: nested sub-issues stay readable at 320 px', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 })
  const { list } = await setUp(page)
  await page.goto(list)
  await expect(page.getByTestId('issue-row')).toHaveCount(4)
  for (const font of ['own', 'wide']) {
    if (font === 'wide') await wideFont(page)
    for (const name of ['Parent', LONG, 'Third level of this work', 'Fourth level of this work']) {
      const row = line(page, name)
      const title = row.getByTestId('row-title')
      const at = `${name}, ${font} font`
      expect((await box(title)).width, at).toBeGreaterThan(150)
      if (name !== LONG) expect(await title.evaluate((el) => el.scrollHeight - el.clientHeight), at).toBeLessThanOrEqual(0)
      // Nothing is cut off at the right, and nothing stands under the menu's button.
      const whole = await box(row)
      const dots = await box(row.getByRole('button', { name: /^Actions for/ }).locator('svg'))
      for (const part of [row.getByTestId('row-key'), row.getByRole('img', { name: 'Priority: High' }), row.getByText('Assigned to').locator('..')]) {
        const b = await box(part)
        expect(b.x + b.width, at).toBeLessThanOrEqual(whole.x + whole.width)
        expect(b.x + b.width <= dots.x || b.y + b.height <= dots.y, at).toBe(true)
      }
      // The label can be read, on a line of its own where it has to.
      expect(await row.getByTestId('label-chip').evaluate((el) => el.parentElement!.getBoundingClientRect().right - el.getBoundingClientRect().right), at).toBeGreaterThanOrEqual(-0.5)
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  }
})

test('desktop: a row stays one line, with the key before the title', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 720 })
  const { list } = await setUp(page)
  await page.goto(list)
  const row = line(page, LONG)
  await expect(row).toBeVisible()
  const [whole, title, key] = [await box(row), await box(row.getByTestId('row-title')), await box(row.getByTestId('row-key'))]
  expect(whole.height).toBe(44)
  expect(key.x + key.width).toBeLessThan(title.x)
  expect(Math.abs(title.y + title.height / 2 - whole.y - 22)).toBeLessThan(2)
})
