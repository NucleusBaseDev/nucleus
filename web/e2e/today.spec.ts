import { activate } from './test.ts'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { cmd, expectAllWorkspaces, firstOrg, isPhone, setAllWorkspaces } from './kb-helpers.ts'

const password = 'member password 1234'

test('Today keeps scope, queued writes and sign-in destinations consistent', async ({ page, browser, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Today space' }, base)
  const org = await firstOrg(page.request, base)
  const otherWS = await cmd<{ id: string }>(page.request, 'org.CreateWorkspace', { orgId, workspaceId: uuidv7(), name: 'Other workspace' }, base)
  const p = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'First project', keyPrefix: 'ONE' }, base)
  const p2 = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Recent project', keyPrefix: 'TWO' }, base)
  const p3 = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: otherWS.id, name: 'Other project', keyPrefix: 'THR' }, base)
  const userId = uuidv7()
  await cmd(page.request, 'org.CreateUser', { userId, username: 'member', password }, base)
  await cmd(page.request, 'org.GrantRole', { orgId, userId, resourceKind: 'org', resourceId: orgId, role: 'editor' }, base)
  const ctx = await browser.newContext({ baseURL: base, storageState: { cookies: [], origins: [] }, viewport: page.viewportSize() ?? undefined, serviceWorkers: 'block' })
  const member = await ctx.newPage()
  // Exercise the minute poll without waiting a real minute.
  await member.addInitScript(() => {
    const original = window.setInterval.bind(window)
    window.setInterval = ((handler: TimerHandler, timeout?: number, ...args: unknown[]) => {
      if (timeout === 60_000 && typeof handler === 'function') (window as unknown as { runTodayPoll?: () => void }).runTodayPoll = () => handler(...args)
      return original(handler, timeout, ...args)
    }) as typeof window.setInterval
  })
  const destination = `/o/${orgId}/w/${org.wsId}/today`
  await member.goto(base + destination)
  await member.getByLabel('Username').fill('member')
  await member.getByLabel('Password', { exact: true }).fill(password)
  await activate(member.getByRole('button', { name: 'Sign in to Nucleus' }))
  await expect(member).toHaveURL(new RegExp(destination + '$'), { timeout: 15_000 })
  // FEN-173: the whole watermark sits inside the content box, behind content, without pointer events.
  if (!isPhone(member)) {
    const mark = member.getByTestId('today-watermark')
    await expect(mark).toBeVisible()
    const m = (await mark.boundingBox())!
    const box = (await member.locator('#content').boundingBox())!
    expect(m.x).toBeGreaterThanOrEqual(box.x)
    expect(m.x + m.width).toBeLessThanOrEqual(box.x + box.width)
    expect(m.y + m.height).toBeLessThanOrEqual(box.y + box.height)
    await expect(mark).toHaveCSS('pointer-events', 'none')
  }
  const response = await member.request.get(`${base}/api/v1/o/${orgId}/today?workspaceId=${org.wsId}`)
  const date = ((await response.json()) as { today: string }).today
  const yesterday = new Date(`${date}T00:00:00Z`); yesterday.setUTCDate(yesterday.getUTCDate() - 1)
  const late = await cmd<{ id: string }>(page.request, 'issues.CreateIssue', { orgId, projectId: p.id, issueId: uuidv7(), title: 'Late issue' }, base)
  await cmd(page.request, 'issues.SetAssignee', { orgId, issueId: late.id, assigneeId: userId }, base)
  await cmd(page.request, 'issues.SetDueDate', { orgId, issueId: late.id, dueDate: yesterday.toISOString().slice(0, 10) }, base)
  const other = await cmd<{ id: string }>(page.request, 'issues.CreateIssue', { orgId, projectId: p3.id, issueId: uuidv7(), title: 'Other workspace issue' }, base)
  await cmd(page.request, 'issues.SetAssignee', { orgId, issueId: other.id, assigneeId: userId }, base)
  await cmd(page.request, 'issues.SetDueDate', { orgId, issueId: other.id, dueDate: date }, base)
  await member.reload()
  const lateRow = member.getByTestId('today-row').filter({ hasText: 'Late issue' })
  await expect(lateRow.getByTestId('due-text')).toHaveText(/^Yesterday, .*, overdue$/)
  const firstGroup = member.getByTestId('group-head').getByRole('button', { name: /^Due/ })
  await expect(firstGroup).toContainText('1 overdue')
  await expect(member.getByText('Other workspace issue')).toHaveCount(0)
  const count = member.getByTestId('today-count')
  if (!isPhone(member)) await expect(count).toHaveText('1')
  const scopeRequests: string[] = []
  member.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname === `/api/v1/o/${orgId}/today`) scopeRequests.push(url.searchParams.get('workspaceId') ?? '')
  })
  await setAllWorkspaces(member)
  await expect(member.getByText('Other workspace issue')).toBeVisible()
  if (!isPhone(member)) await expect(count).toHaveText('2')
  // Once for the scope, and once more when the server knows that it was opened.
  await expect.poll(() => scopeRequests).toEqual(['', ''])
  await setAllWorkspaces(member)
  await expect(member.getByText('Other workspace issue')).toHaveCount(0)
  if (!isPhone(member)) await expect(count).toHaveText('1')
  await setAllWorkspaces(member)
  await expect(member.getByText('Other workspace issue')).toBeVisible()
  if (!isPhone(member)) {
    await activate(member.getByRole('button', { name: 'Project: First project (ONE), change project' }))
    await expect(member.getByRole('listbox', { name: 'Project' }).getByRole('group', { name: 'Other workspace' })).toBeVisible()
    await member.keyboard.press('Escape')
  }
  await activate(firstGroup)
  await expect(lateRow).toHaveCount(0)
  await member.goto(`${base}/o/${orgId}/p/${p2.keyPrefix}`)
  await expect(member.getByRole('heading', { name: 'Recent project' })).toBeVisible()
  await member.goto(base + destination)
  await expectAllWorkspaces(member, false)
  await expect(member.getByTestId('today-row').filter({ hasText: 'Late issue' })).toBeVisible()
  const chip = member.getByRole('button', { name: 'Project: Recent project (TWO), change project' })
  const title = member.getByLabel('New issue title, due today')
  // A phone has no field for today: it is turned to add the issue, and back.
  const upright = member.viewportSize()!
  if (isPhone(member)) {
    await expect(title).toHaveCount(0)
    await member.setViewportSize({ width: upright.height, height: upright.width })
  }
  await expect(chip).toBeVisible()
  await expect(title).toHaveAccessibleDescription('in Recent project')
  await title.fill('Queue recovery')
  await chip.focus()
  await chip.press('ArrowDown')
  const picker = member.getByRole('listbox', { name: 'Project' })
  await expect(member.getByRole('combobox', { name: 'Filter projects' })).toBeFocused()
  await expect(picker.getByRole('option', { name: /Recent project/ })).toHaveAttribute('aria-selected', 'true')
  await expect(picker.getByText('Last opened')).toBeVisible()
  await member.keyboard.press('Escape')
  await expect(chip).toBeFocused()
  await expect(title).toHaveValue('Queue recovery')
  await activate(chip)
  const filter = member.getByRole('combobox', { name: 'Filter projects' })
  await filter.fill('First project')
  await filter.press('Enter')
  await expect(title).toBeFocused()
  await expect(title).toHaveAccessibleDescription('in First project')
  // Leaving the composer restores the workspace's last-opened default.
  await activate(member.getByRole('button', { name: 'Project: First project (ONE), change project' }))
  await firstGroup.focus()
  await expect(member.getByRole('button', { name: 'Project: Recent project (TWO), change project' })).toBeVisible()
  await expect(firstGroup).toBeFocused()
  await expect(title).toHaveValue('Queue recovery')
  await activate(member.getByRole('button', { name: 'Project: Recent project (TWO), change project' }))
  await member.getByRole('combobox', { name: 'Filter projects' }).fill('First')
  await member.getByRole('combobox', { name: 'Filter projects' }).press('Enter')
  await expect(title).toBeFocused()
  await expect(title).toHaveAccessibleDescription('in First project')
  let rejectCreate = true
  await member.route('**/api/v1/cmd/issues.CreateIssue', async (route) => {
    if (rejectCreate) { rejectCreate = false; await route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ code: 'validation', message: 'refused' }) }) }
    else await route.continue()
  })
  await activate(member.getByRole('button', { name: 'Add issue' }))
  const pending = member.getByTestId('today-row').filter({ hasText: 'Queue recovery' })
  await expect(pending).toBeVisible()
  await member.setViewportSize(upright)
  await expect(pending.getByRole('button', { name: 'Retry' })).toBeVisible()
  // A failed Today read must not hide a persisted failed create after reload.
  const todayURL = `**/api/v1/o/${orgId}/today?*`
  const projectsURL = `**/api/v1/o/${orgId}/w/*/projects*`
  const failToday = (route: import('@playwright/test').Route) => route.fulfill({ status: 503, contentType: 'application/json', body: JSON.stringify({ code: 'unavailable' }) })
  await member.route(todayURL, failToday)
  await member.route(projectsURL, failToday)
  await member.reload()
  await expect(member.getByText('Could not load today’s issues.')).toBeVisible()
  await expect(pending.getByRole('button', { name: 'Retry' })).toBeVisible()
  await expect(pending.getByRole('button', { name: 'Discard' })).toBeVisible()
  await member.unroute(todayURL, failToday)
  await member.unroute(projectsURL, failToday)
  await member.reload()
  const day = member.getByTestId('today-date').getByRole('time')
  await expect(day).toHaveAttribute('datetime', date)
  const nextDate = (day: string) => { const d = new Date(`${day}T00:00:00Z`); d.setUTCDate(d.getUTCDate() + 1); return d.toISOString().slice(0, 10) }
  let serverDate = nextDate(date)
  await member.route(`**/api/v1/o/${orgId}/today?*`, async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), today: serverDate } })
  })
  // Returning to the window asks the server for its date, not the browser's.
  await member.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(day).toHaveAttribute('datetime', serverDate)
  await expect(pending.getByTestId('due-text')).toHaveText(/^Yesterday, .*, overdue$/)
  await expect(pending.getByTestId('due-text')).toHaveAttribute('datetime', date)
  await expect(pending.getByRole('button', { name: 'Retry' })).toBeVisible()
  // The bounded poll also refreshes while the screen remains open.
  serverDate = nextDate(serverDate)
  await member.evaluate(() => (window as unknown as { runTodayPoll: () => void }).runTodayPoll())
  await expect(day).toHaveAttribute('datetime', serverDate)
  await expect(pending.getByRole('button', { name: 'Discard' })).toBeVisible()
  await activate(pending.getByRole('button', { name: 'Retry' }))
  await expect(pending.getByRole('link', { name: 'Queue recovery' })).toBeVisible({ timeout: 15_000 })
  const key = await pending.getByTestId('row-key').textContent()
  expect(key).toMatch(/^ONE-\d+$/)
  const saved = await (await member.request.get(`${base}/api/v1/o/${orgId}/issue/${key}`)).json()
  expect(saved.issue.assigneeId).toBe(userId)
  expect(saved.issue.dueDate).toBe(date)
  let rejectStatus = true
  await member.route('**/api/v1/cmd/issues.SetStatus', async (route) => {
    if (rejectStatus) { rejectStatus = false; await route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ code: 'validation', message: 'refused' }) }) }
    else await route.continue()
  })
  await activate(pending.getByRole('button', { name: /Status:/ }))
  await activate(member.getByRole('menuitemradio', { name: 'Done' }))
  await expect(pending).toContainText('Couldn’t change')
  await activate(pending.getByRole('button', { name: /Status:/ }))
  // The row disappears optimistically. Wait for the status acknowledgement
  // and let any in-flight Today refresh finish reading its response before teardown.
  const savedStatus = member.waitForResponse('**/api/v1/cmd/issues.SetStatus')
  await activate(member.getByRole('menuitemradio', { name: 'Done' }))
  expect((await savedStatus).ok()).toBe(true)
  await expect(pending).toHaveCount(0)
  await member.unrouteAll({ behavior: 'wait' })
  await ctx.close()
})
