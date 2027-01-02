import type { Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { agentOf } from './agent-helpers.ts'
import { cmd, createPage, isolatedOrg, isPhone, leaveIssue, openRail, readPage, uniq } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

const password = 'member password 1234'
type Issue = { id: string; key: string }

/** A member with an empty Today of their own, and what the instance's first user and an agent of theirs do around it. */
async function memberToday(root: Page, browser: Browser, baseURL: string | undefined) {
  const { request } = root
  const org = await isolatedOrg(request, 'Today groups')
  const project = await cmd<{ id: string; statuses: { id: string; name: string }[] }>(request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Groups', keyPrefix: 'GRP' })
  const check = project.statuses.find((s) => s.name === 'Review')!
  await cmd(request, 'issues.SetStatusWaits', { orgId: org.orgId, projectId: project.id, statusId: check.id, waitsForPerson: true })
  const [userId, username] = [uuidv7(), uniq('groups').replace(' ', '-')]
  await cmd(request, 'org.CreateUser', { userId, username, password })
  await cmd(request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'org', resourceId: org.orgId, role: 'editor' })
  const ctx = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] }, viewport: root.viewportSize() ?? undefined, hasTouch: isPhone(root), serviceWorkers: 'block' })
  const page = await ctx.newPage()
  expect((await page.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password } } })).ok()).toBe(true)
  const { today } = (await (await page.request.get(`/api/v1/o/${org.orgId}/today?workspaceId=${org.wsId}`)).json()) as { today: string }

  const add = (title: string, more: object = {}) => cmd<Issue>(request, 'issues.CreateIssue', { orgId: org.orgId, projectId: project.id, issueId: uuidv7(), title, ...more })
  const due = async (title: string, days = 0) => {
    const issue = await add(title)
    const day = new Date(`${today}T00:00:00Z`)
    day.setUTCDate(day.getUTCDate() + days)
    await cmd(request, 'issues.SetAssignee', { orgId: org.orgId, issueId: issue.id, assigneeId: userId })
    await cmd(request, 'issues.SetDueDate', { orgId: org.orgId, issueId: issue.id, dueDate: day.toISOString().slice(0, 10) })
    return issue
  }
  const url = `/o/${org.orgId}/w/${org.wsId}/today`
  return { ctx, page, org, project, add, due, url, agent: await agentOf(request) }
}

const group = (page: Page, name: string) => page.getByRole('region', { name, exact: true })
const head = (page: Page, name: string) => group(page, name).getByTestId('group-head')
const rows = (page: Page, name: string) => group(page, name).getByTestId('today-row')
const CHANGED = 'Changed since you last looked'

/** Today's number: in the tab bar on a phone, in the rail elsewhere. */
async function number(page: Page) {
  return isPhone(page) ? page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: /^Today/ }) : (await openRail(page)).getByTestId('nav-today')
}

test('Today sorts issues and pages into its four groups, and follows an agent while it is open', async ({ page: root, browser, baseURL }) => {
  const { ctx, page, org, add, due, url, agent } = await memberToday(root, browser, baseURL)
  const now = await due('Keep titles one colour')
  const late = await due('Load large projects', -1)
  const waiting = await add('Show the level as a path', { status: 'Review' })
  const work = await add('Use the full width')
  await agent('issue_claim', { orgId: org.orgId, key: work.key, place: 'a-branch' })
  const moved = await add('Pin the comment box')
  await agent('issue_set_status', { orgId: org.orgId, key: moved.key, status: 'In progress' })
  const pageId = await createPage(root.request, org, { name: 'Build order' })
  await page.goto(url)

  await expect(page.getByTestId('group-name')).toHaveText(['Due', 'Needs you', 'Agents at work', CHANGED])
  await expect(head(page, 'Due')).toHaveText('Due21 overdue')
  await expect(page.getByTestId('today-date')).toContainText('. 2 due, 1 of them overdue')
  await expect(rows(page, 'Due').getByTestId('row-key')).toHaveText([late.key, now.key])
  await expect(rows(page, 'Needs you')).toContainText(['Review'])
  await expect(rows(page, 'Needs you').getByRole('time')).toHaveText(/^since \d/)
  await expect(rows(page, 'Agents at work').getByTestId('claim')).toHaveText('root (Claude Code), 1 min')
  const changedRow = (text: string) => rows(page, CHANGED).filter({ hasText: text })
  await expect(changedRow('Pin the comment box').getByTestId('what-changed')).toHaveText('2 changes, last: Claude Code moved it to In progress')
  await expect(changedRow('Build order')).toContainText('Page')
  await expect(rows(page, CHANGED)).toHaveCount(2)
  // Only what waits for the user counts.
  await expect(await number(page)).toHaveAccessibleName(/Today, 3 issues/)
  if (isPhone(page)) await expect(page.getByTestId('tab-today-count')).toHaveAttribute('data-count', '3')

  // An agent at work, while Today is open: a claim, a change of status and a page.
  await agent('issue_claim', { orgId: org.orgId, key: moved.key, place: 'a-branch' })
  await expect(rows(page, 'Agents at work')).toHaveCount(2)
  await expect(changedRow('Pin the comment box')).toHaveCount(0)
  await agent('issue_set_status', { orgId: org.orgId, key: work.key, status: 'Review' })
  await expect(rows(page, 'Needs you')).toHaveCount(2)
  await expect(await number(page)).toHaveAccessibleName(/Today, 4 issues/)
  await expect(rows(page, 'Agents at work')).toHaveCount(1)
  const { contentRevision } = await readPage(root.request, org, pageId)
  await agent('kb_update_page', { orgId: org.orgId, pageId, markdown: 'First, the groups.', baseContentRevision: contentRevision })
  await expect(changedRow('Build order').getByTestId('what-changed')).toHaveText('2 changes, last: Claude Code changed the text')

  // The status is changed in place: the row leaves at once, and Undo brings it back.
  const row = rows(page, 'Needs you').filter({ hasText: waiting.key })
  await activate(row.getByTestId('status-button'))
  await activate(page.getByRole('menuitemradio', { name: 'Done', exact: true }))
  await expect(row).toHaveCount(0)
  await expect(await number(page)).toHaveAccessibleName(/Today, 3 issues/)
  await activate(page.getByRole('button', { name: /^Undo/ }))
  await expect(row).toBeVisible()
  await ctx.close()
})

test('Today says when all is clear, and names the last issue done', async ({ page: root, browser, baseURL }) => {
  const { ctx, page, due, url } = await memberToday(root, browser, baseURL)
  await page.goto(url)
  const clear = page.getByTestId('all-clear')
  await expect(clear).toHaveText('All clearNothing is due and nothing needs you.')
  await expect(page.getByTestId('group-head')).toHaveCount(0)
  await expect(page.getByTestId('today-date')).toContainText('. Nothing due')
  await expect(page.getByTestId('today-done')).toHaveCount(0)
  await due('Show priority icons')
  const issue = await due('Tidy the menu')
  await expect(rows(page, 'Due')).toHaveCount(2)
  await expect(clear).toHaveCount(0)
  for (const title of ['Show priority icons', 'Tidy the menu']) {
    await activate(rows(page, 'Due').filter({ hasText: title }).getByTestId('status-button'))
    await activate(page.getByRole('menuitemradio', { name: 'Done', exact: true }))
    await expect(rows(page, 'Due').filter({ hasText: title })).toHaveCount(0)
  }
  await expect(clear).toBeVisible()
  await expect(page.getByTestId('today-done')).toHaveText(`2 done today · ${issue.key} Tidy the menu`)
  await ctx.close()
})

test('going back to Today returns to the same row, scope and folded groups', async ({ page: root, browser, baseURL }) => {
  test.slow()
  const { ctx, page, org, project, due, url } = await memberToday(root, browser, baseURL)
  const names = Array.from({ length: 60 }, (_, i) => `Waits ${String(i).padStart(2, '0')}`)
  for (let i = 0; i < names.length; i += 30) {
    await cmd(root.request, 'issues.CreateIssues', { orgId: org.orgId, projectId: project.id, issues: names.slice(i, i + 30).map((title) => ({ title, status: 'Review' })) })
  }
  await due('Folded away')
  await createPage(root.request, org, { name: 'Build order' })
  await page.goto(url)
  await activate(page.getByRole('switch', { name: 'All workspaces' }))
  await activate(head(page, 'Due').getByRole('button'))
  await expect(rows(page, 'Due')).toHaveCount(0)

  // The count is the whole group's; the rows come a page at a time, and the focus goes on to the first new one.
  await expect(head(page, 'Needs you')).toHaveText('Needs you60')
  const first = await rows(page, 'Needs you').count()
  expect(first).toBeLessThan(60)
  const more = group(page, 'Needs you').getByRole('button', { name: 'Show more in Needs you' })
  await more.focus()
  await more.press('Enter')
  await expect(rows(page, 'Needs you')).toHaveCount(60)
  await expect(rows(page, 'Needs you').nth(first).getByRole('link')).toBeFocused()

  const box = page.locator('#content')
  const returned = async (row: ReturnType<typeof rows>, top: number) => {
    await expect(row.getByRole('link')).toBeFocused()
    await expect.poll(() => box.evaluate((el) => el.scrollTop)).toBe(top)
    await expect(page.getByRole('switch', { name: 'All workspaces' })).toBeChecked()
    await expect(head(page, 'Due').getByRole('button')).toHaveAttribute('aria-expanded', 'false')
  }
  const last = rows(page, 'Needs you').nth(55)
  await last.scrollIntoViewIfNeeded()
  const top = await box.evaluate((el) => el.scrollTop)
  expect(top).toBeGreaterThan(500)
  await last.getByRole('link').press('Enter')
  await expect(page.getByTestId('issue-title')).toBeVisible()
  await page.goBack()
  await returned(last, top)
  // The app's own way back: Esc, or Back on a phone.
  await last.getByRole('link').press('Enter')
  await expect(page.getByTestId('issue-title')).toBeFocused()
  await leaveIssue(page)
  await expect(page).toHaveURL(new RegExp(`${url}$`))
  await returned(last, top)

  const pageRow = rows(page, CHANGED).filter({ hasText: 'Build order' })
  await pageRow.scrollIntoViewIfNeeded()
  const below = await box.evaluate((el) => el.scrollTop)
  await pageRow.getByRole('link').press('Enter')
  await expect(page.getByTestId('editor')).toBeVisible()
  await page.goBack()
  await returned(pageRow, below)

  // A new visit starts afresh.
  await (await number(page)).click()
  await page.goto(`/o/${org.orgId}/p/GRP`)
  await page.goto(url)
  await expect(rows(page, 'Due')).toHaveCount(1)
  await expect(page.getByRole('switch', { name: 'All workspaces' })).not.toBeChecked()
  await ctx.close()
})

test('a group folds with the arrow keys, and a pill or a claim fits beside a long title on a phone', async ({ page: root, browser, baseURL }) => {
  const { ctx, page, org, add, url, agent } = await memberToday(root, browser, baseURL)
  const long = 'Show the level of every setting as a path in words'
  await add(long, { status: 'Review' })
  const work = await add(long)
  await agent('issue_claim', { orgId: org.orgId, key: work.key, place: 'a-branch' })
  await page.goto(url)
  for (const width of isPhone(page) ? [390, 320] : [1280]) {
    await page.setViewportSize({ width, height: 844 })
    for (const name of ['Needs you', 'Agents at work']) {
      const line = (await rows(page, name).getByTestId('row-line').boundingBox())!
      expect(line.height).toBeGreaterThanOrEqual(44)
      const row = rows(page, name)
      const time = (await (name === 'Needs you' ? row.getByRole('time') : row.getByTestId('claim')).boundingBox())!
      expect(time.x + time.width, `${name} at ${width}`).toBeLessThanOrEqual(line.x + line.width)
      expect(time.width).toBeGreaterThan(20)
    }
  }
  const button = head(page, 'Needs you').getByRole('button')
  await button.focus()
  await button.press('ArrowLeft')
  await expect(rows(page, 'Needs you')).toHaveCount(0)
  await button.press('ArrowRight')
  await expect(rows(page, 'Needs you')).toHaveCount(1)
  await ctx.close()
})

test('the switch in Settings says which status waits for a person, and Today follows', async ({ page: root, browser, baseURL }) => {
  const { ctx, page, org, project, add, url } = await memberToday(root, browser, baseURL)
  await add('Show the level as a path', { status: 'Review' })
  const settings = `/settings/statuses?org=${org.orgId}&level=project&id=${project.id}`
  const choice = (p: Page, name: string) => p.getByRole('switch', { name: `Waits for a person: ${name}`, exact: true })
  const named = (p: Page) => p.getByTestId('catalog-status').getByTestId('catalog-row').filter({ hasText: 'Waits for a person' })
  await page.goto(url)
  await expect(rows(page, 'Needs you')).toHaveCount(1)

  await root.goto(settings)
  await expect(choice(root, 'Review')).toBeChecked()
  await expect(choice(root, 'In progress')).not.toBeChecked()
  // Finished work waits for nobody.
  await expect(root.getByTestId('catalog-status').getByRole('switch')).toHaveCount(4)
  await expect(choice(root, 'Done')).toHaveCount(0)
  expect(await root.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await activate(choice(root, 'Review'))
  await expect(choice(root, 'Review')).not.toBeChecked()
  await expect(page.getByTestId('all-clear')).toBeVisible()
  await expect(await number(page)).toHaveAccessibleName('Today, 0 issues')

  // In the tab that changed it, too, without a reload.
  await activate(await number(root))
  await expect(root.getByTestId('all-clear')).toBeVisible()
  await root.goBack()
  await activate(choice(root, 'Review'))
  await expect(choice(root, 'Review')).toBeChecked()
  await expect(rows(page, 'Needs you')).toHaveCount(1)
  await expect(await number(page)).toHaveAccessibleName(/Today, 1 issue/)
  await expect(await number(root)).toHaveAccessibleName(/Today, 1 issue/)

  // Who may not change it reads it.
  await page.goto(settings)
  await expect(page.getByTestId('catalog-viewonly')).toBeVisible()
  await expect(named(page)).toHaveCount(1)
  await expect(named(page)).toContainText('Review')
  await expect(page.getByTestId('catalog-status').getByRole('switch')).toHaveCount(0)
  await ctx.close()
})
