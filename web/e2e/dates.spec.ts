import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, isPhone, isolatedOrg } from './kb-helpers.ts'
import { activate, chromiumOnly, expect, test } from './test.ts'

// Dates and times (EXPERIENCE): the full date behind a short one, and midnight.

const DAY_MS = 86_400_000
const inDays = (days: number) => new Date(Date.now() + days * DAY_MS).toISOString().slice(0, 10)
const tip = (page: Page) => page.getByTestId('date-tip')
const rowOf = (page: Page, title: string) => page.getByTestId('issue-row').filter({ hasText: title })

/** A project of its own with these issues, each with its due date. */
async function setUp(page: Page, issues: [title: string, dueDate: string][]) {
  const org = await isolatedOrg(page.request, 'Dates')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Dates', keyPrefix: 'DAT' })
  const keys: string[] = []
  for (const [title, dueDate] of issues) {
    const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title })
    await cmd(page.request, 'issues.SetDueDate', { orgId: org.orgId, issueId: issue.id, dueDate })
    keys.push(issue.key)
  }
  return { list: `/o/${org.orgId}/p/DAT`, issue: (n: number) => `/o/${org.orgId}/issue/${keys[n]}` }
}

test('pointing at a date shows it in full, clear of its row, and a press goes through', async ({ page }) => {
  test.skip(isPhone(page), 'hover needs a pointer')
  const at = await setUp(page, [['Paint the shed', inDays(400)], ['Fix the gate', inDays(401)], ['Cut the grass', inDays(402)]])
  await page.goto(at.list)
  const row = rowOf(page, 'Fix the gate')
  const date = row.getByTestId('due-text')
  await date.hover()
  await expect(tip(page)).toHaveText((await date.getAttribute('data-full-date'))!)
  const [shown, line] = [(await tip(page).boundingBox())!, (await row.boundingBox())!]
  expect(shown.y + shown.height <= line.y + 1 || shown.y >= line.y + line.height - 1).toBe(true)
  // It stays while the pointer is on it, and Escape closes it.
  const middle = [shown.x + shown.width / 2, shown.y + shown.height / 2] as const
  await page.mouse.move(...middle, { steps: 4 })
  await expect(tip(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(tip(page)).toHaveCount(0)
  // What it covers can be pressed as if it weren't there.
  await page.mouse.move(0, 0)
  await date.hover()
  await expect(tip(page)).toBeVisible()
  await page.mouse.move(...middle, { steps: 4 })
  await page.mouse.click(...middle)
  await expect(page.getByTestId('issue-title')).toBeVisible()
  await expect(tip(page)).toHaveCount(0)
})

test('going straight from one date to the next shows the next one in full', async ({ page }) => {
  test.skip(isPhone(page), 'hover needs a pointer')
  const at = await setUp(page, [['Paint the shed', inDays(400)], ['Fix the gate', inDays(401)], ['Cut the grass', inDays(402)]])
  await page.goto(at.list)
  for (const title of ['Paint the shed', 'Cut the grass', 'Fix the gate']) {
    const date = rowOf(page, title).getByTestId('due-text')
    await date.hover()
    await expect(tip(page)).toHaveText((await date.getAttribute('data-full-date'))!)
  }
})

test('the keyboard shows the full date with the row, the button or the date that has the focus', async ({ page }) => {
  test.skip(isPhone(page), 'keyboard')
  const at = await setUp(page, [['Paint the shed', inDays(400)]])
  await page.goto(at.list)
  const row = rowOf(page, 'Paint the shed')
  const full = (await row.getByTestId('due-text').getAttribute('data-full-date'))!
  await expect(row.getByRole('link')).toHaveAccessibleName(new RegExp(full))
  await page.keyboard.press('Tab')
  await row.getByRole('link').focus()
  await expect(tip(page)).toHaveText(full)
  await page.keyboard.press('Escape')
  await expect(tip(page)).toHaveCount(0)
  await expect(row.getByRole('link')).toBeFocused()

  await page.goto(at.issue(0))
  await expect(page.getByTestId('issue-due')).toHaveAccessibleName(new RegExp(full))
  await page.keyboard.press('Tab')
  await page.getByTestId('issue-due').focus()
  await expect(tip(page)).toHaveText(full)
  // Opening the picker takes the focus, and the tip with it.
  await page.keyboard.press('Enter')
  await expect(tip(page)).toHaveCount(0)
  await page.keyboard.press('Escape')
  const created = page.getByTestId('issue-meta').getByRole('time').first()
  await created.focus()
  await expect(tip(page)).toHaveText((await created.getAttribute('data-full-date'))!)
})

test('holding a date on the phone shows it in full; in a row the hold stays the row’s', async ({ page }) => {
  test.skip(!test.info().project.use.hasTouch, 'touch')
  chromiumOnly(page, 'touch events are sent through CDP')
  const at = await setUp(page, [['Paint the shed', inDays(400)]])
  const cdp = await page.context().newCDPSession(page)
  const press = async (x: number, y: number) => cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] })
  const letGo = () => cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })

  await page.goto(at.issue(0))
  const created = page.getByTestId('issue-meta').getByRole('time').first()
  const box = (await created.boundingBox())!
  await press(box.x + box.width / 2, box.y + box.height / 2)
  await expect(tip(page)).toHaveText((await created.getAttribute('data-full-date'))!)
  const shown = (await tip(page).boundingBox())!
  expect(shown.x).toBeGreaterThanOrEqual(0)
  expect(shown.x + shown.width).toBeLessThanOrEqual(page.viewportSize()!.width)
  // It stays for reading, until the next touch.
  await letGo()
  await expect(tip(page)).toBeVisible()
  await activate(page.getByTestId('issue-keyline'))
  await expect(tip(page)).toHaveCount(0)

  await page.goto(at.list)
  const row = rowOf(page, 'Paint the shed')
  const due = (await row.getByTestId('due-text').boundingBox())!
  await press(due.x + due.width / 2, due.y + due.height / 2)
  await expect(row.locator('[data-held]')).toBeVisible()
  await letGo()
  await expect(page.getByRole('menu')).toBeVisible()
  await expect(tip(page)).toHaveCount(0)
})

test('at midnight a due date turns from Today to overdue without a reload', async ({ page }) => {
  const day = '2031-03-14'
  const at = await setUp(page, [['Paint the shed', day]])
  await page.clock.install({ time: new Date(`${day}T23:58:00`) })
  await page.goto(at.list)
  const row = rowOf(page, 'Paint the shed')
  await expect(row.getByTestId('due-text')).toHaveText(/^Today, /)
  await expect(row).not.toHaveAttribute('data-overdue', '')
  await page.clock.runFor('02:01')
  await expect(row.getByTestId('due-text')).toHaveText(/^Yesterday, .*, overdue$/)
  await expect(row).toHaveAttribute('data-overdue', '')
})
