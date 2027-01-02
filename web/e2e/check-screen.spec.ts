import AxeBuilder from '@axe-core/playwright'
import type { Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { agentOf } from './agent-helpers.ts'
import { cmd, enterEdit, expectPosition, isolatedOrg, isPhone, leaveIssue, openAttributes, uniq, withIds, type DocNode } from './kb-helpers.ts'
import { activate, chromiumOnly, expect, test } from './test.ts'

// An issue that waits for a person: what was done and asked for first, and
// Accept and Send back in place of the comment box.

type Issue = { id: string; key: string; statusId: string; description: { content: DocNode[] } }

const words = (text: string): DocNode[] => [{ type: 'text', text }]
const heading = (text: string, level = 2): DocNode => ({ type: 'heading', attrs: { level }, content: words(text) })
const paragraph = (text: string): DocNode => ({ type: 'paragraph', content: words(text) })
const tasks = (...items: [string, boolean][]): DocNode => ({ type: 'taskList', content: items.map(([text, checked]) => ({ type: 'taskItem', attrs: { checked }, content: [paragraph(text)] })) })
/** As an agent leaves it, by the issue standard: the Outcome comes last. */
const WRITTEN = [
  heading('Problem'), paragraph('The level is a plain drop-down.'),
  heading('Acceptance criteria'), tasks(['It works', true], ['It works', false], ['By keyboard', true]),
  heading('Agent notes'), paragraph('Look at the picker.'),
  heading('Outcome'), paragraph('The level is now a path.'),
]
const ORDER = ['Problem', 'Acceptance criteria', 'Agent notes', 'Outcome']

const message = (page: Page) => page.getByTestId('message')
const undo = (page: Page) => message(page).getByRole('button', { name: 'Undo' })
const bar = (page: Page) => page.getByRole('group', { name: 'Accept or send back' })
const accept = (page: Page) => bar(page).getByRole('button', { name: 'Accept' })
const sendBack = (page: Page) => bar(page).getByRole('button', { name: 'Send back' })
const panel = (page: Page) => page.getByRole('region', { name: 'What to check' })
const title = (page: Page) => page.getByRole('heading', { level: 1 })
const field = (page: Page) => page.getByRole('textbox', { name: 'What is missing?' })
const next = (page: Page) => page.getByTestId('next-step')
const status = (page: Page) => page.getByTestId('issue-status')
const form = (page: Page) => page.getByTestId('send-back-form')

/** A project whose Review waits for a person, and that has a second done status after Done. */
async function setUp(page: Page, names: string[], content: DocNode[] = WRITTEN) {
  const { request } = page
  const org = await isolatedOrg(request, 'Check')
  const project = await cmd<{ id: string; statuses: { id: string; name: string }[] }>(request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Front', keyPrefix: 'FRT' })
  const review = project.statuses.find((s) => s.name === 'Review')!
  await cmd(request, 'issues.SetStatusWaits', { orgId: org.orgId, projectId: project.id, statusId: review.id, waitsForPerson: true })
  await cmd(request, 'issues.CreateStatus', { orgId: org.orgId, projectId: project.id, statusId: uuidv7(), name: 'Deployed', category: 'done' })
  const agent = await agentOf(request)
  const made: Record<string, Issue> = {}
  // The newest is the first under Needs you.
  for (const name of names.toReversed()) {
    made[name] = await cmd<Issue>(request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: name })
    if (content.length) await cmd(request, 'issues.UpdateDescription', { orgId: org.orgId, issueId: made[name].id, content: withIds({ schemaVersion: 1, content }), baseContentRevision: 1 })
    await agent('issue_set_status', { orgId: org.orgId, key: made[name].key, status: 'Review' })
  }
  const stored = async (name: string) => (await (await request.get(`/api/v1/o/${org.orgId}/issue/${made[name].key}`)).json()).issue as Issue
  const { statuses } = (await (await request.get(`/api/v1/o/${org.orgId}/projects/${project.id}/issues`)).json()) as { statuses: { id: string; name: string }[] }
  const statusOf = async (name: string) => { const { statusId } = await stored(name); return statuses.find((s) => s.id === statusId)?.name }
  const headings = async (name: string) => (await stored(name)).description.content.filter((n) => n.type === 'heading').map((n) => n.content![0].text)
  const ticks = async (name: string) => (await stored(name)).description.content.find((n) => n.type === 'taskList')!.content!.map((i) => i.attrs!.checked)
  const comments = async (name: string) => {
    const { entries } = await (await request.get(`/api/v1/o/${org.orgId}/issues/${made[name].id}/timeline`)).json()
    return (entries as { kind: string; body?: unknown }[]).filter((e) => e.kind === 'comment').length
  }
  const url = (name: string) => `/o/${org.orgId}/issue/${made[name].key}`
  return { org, project, made, agent, statusOf, headings, ticks, comments, url, today: `/o/${org.orgId}/w/${org.wsId}/today` }
}

test('the result comes first, and only on the screen', async ({ page }) => {
  const { url, headings, agent, org, made } = await setUp(page, ['Path', 'Header'])
  await page.goto(url('Path'))
  await expect(page.getByTestId('check-line')).toHaveText(/^Review since .*, from Claude Code$/)
  await expectPosition(page, '1 of 2 to check')
  await expect(panel(page).getByRole('heading', { level: 2 })).toHaveText(['Outcome', 'Acceptance criteria'])
  await expect(panel(page).getByRole('region', { name: 'Outcome' })).toContainText('The level is now a path.')
  await expect(panel(page).getByText('2 of 3 done')).toBeVisible()
  const text = page.getByTestId('issue-view').getByText('Look at the picker.')
  if (isPhone(page)) {
    const fold = page.getByRole('button', { name: 'Agent notes' })
    await expect(fold).toHaveAttribute('aria-expanded', 'false')
    expect((await fold.boundingBox())!.height).toBeGreaterThanOrEqual(44)
    await expect(text).toHaveCount(0)
    await activate(fold)
  }
  await expect(text).toBeVisible()
  await expect(page.getByTestId('comment-composer')).toHaveCount(0)
  await expect(accept(page)).toBeInViewport()
  await page.getByTestId('timeline').scrollIntoViewIfNeeded()
  await expect(accept(page)).toBeInViewport()
  await expect(sendBack(page)).toBeInViewport()
  expect(await headings('Path')).toEqual(ORDER)

  // An agent changes the Outcome: as on every open issue the newer text waits for Reload. A new status shows at once.
  await agent('issue_update_section', { orgId: org.orgId, key: made.Path.key, section: 'Outcome', markdown: '## Outcome\n\nEach step opens a menu.', baseContentRevision: 2 })
  await expect(page.getByTestId('stale-notice')).toBeVisible()
  await expect(panel(page)).toContainText('The level is now a path.')
  await activate(page.getByTestId('stale-notice').getByRole('button', { name: 'Reload' }))
  await expect(panel(page)).toContainText('Each step opens a menu.')
  await expect(text).toBeVisible()
  await agent('issue_set_status', { orgId: org.orgId, key: made.Path.key, status: 'In progress' })
  await expect(panel(page)).toHaveCount(0)
  await expect(page.getByTestId('editor').getByRole('heading')).toHaveText(ORDER)
  await expect(page.getByTestId('comment-composer')).toBeVisible()
  await expect(page.getByTestId('issue-meta')).toBeVisible()
})

test('a tick goes to its own box, and editing shows the text as written', async ({ page }) => {
  const { url, ticks, headings } = await setUp(page, ['Path'])
  await page.goto(url('Path'))
  const boxes = panel(page).getByRole('checkbox')
  await expect(boxes).toHaveCount(3)
  await activate(boxes.nth(1))
  await expect(panel(page).getByText('3 of 3 done')).toBeVisible()
  await expect.poll(() => ticks('Path')).toEqual([true, true, true])
  await activate(boxes.nth(0))
  await expect.poll(() => ticks('Path')).toEqual([false, true, true])

  await enterEdit(page)
  await expect(page.getByTestId('editor').getByRole('heading')).toHaveText(ORDER)
  await expect(page.getByTestId('editor').getByRole('checkbox').nth(0)).not.toBeChecked()
  await page.getByTestId('editor').getByText('The level is now a path.').click()
  await page.keyboard.press('End')
  await page.keyboard.type(' Tested.')
  await leaveEdit(page)
  await expect(panel(page)).toContainText('The level is now a path. Tested.')
  await expect.poll(() => headings('Path')).toEqual(ORDER)
  await expect.poll(() => ticks('Path')).toEqual([false, true, true])
  await page.reload()
  await expect(panel(page)).toContainText('The level is now a path. Tested.')
})

test('choices and headings work in the checking order too', async ({ page }) => {
  await permit(page, ['clipboard-read', 'clipboard-write'])
  const pick = (name: string, ...options: string[]): DocNode[] => [heading(name), { type: 'taskList', attrs: { choice: 'one' }, content: options.map((o) => ({ type: 'taskItem', attrs: { checked: false }, content: [paragraph(o)] })) }]
  const { url, made, agent, org } = await setUp(page, ['Path'], [...pick('Look', 'Round', 'Square'), ...WRITTEN.slice(2)])
  await page.goto(url('Path'))
  const view = page.getByTestId('issue-view')
  const choices = page.getByTestId('choices-panel')
  await expect(choices).toHaveAttribute('data-state', 'open')
  if (isPhone(page)) await activate(page.getByRole('button', { name: 'Look' }))
  await activate(view.getByRole('radio', { name: /Square$/ }))
  await expect(view.locator('[data-choice-count="1 chosen, pick one"]')).toBeVisible()
  await activate(choices.getByRole('button', { name: 'I’m done choosing' }))
  await expect(choices).toHaveAttribute('data-state', 'done')
  await expect(choices).toContainText('Your agent can see it.')
  const read = () => agent('issue_get', { orgId: org.orgId, key: made.Path.key }) as Promise<{ choicesDone: { current: boolean } | null }>
  expect((await read()).choicesDone).toMatchObject({ current: true })
  // A criterion is no choice: the mark holds.
  await activate(panel(page).getByRole('checkbox').nth(1))
  await expect(panel(page).getByText('3 of 3 done')).toBeVisible()
  await expect(choices).toHaveAttribute('data-state', 'done')
  await activate(view.getByRole('radio', { name: /Round$/ }))
  await expect(choices).toHaveAttribute('data-state', 'changed')
  await expect.poll(async () => (await read()).choicesDone?.current).toBe(false)

  const copies = page.getByRole('button', { name: 'Copy this heading for an agent' })
  for (const [name, at] of [['Outcome', 0], ['Acceptance criteria', 1], ['Look', 2]] as const) {
    if (!isPhone(page)) await view.getByRole('heading', { name }).hover()
    await expect(copies.nth(at)).toHaveAccessibleDescription(name)
    await expect(copies.nth(at)).toHaveCSS('opacity', '1')
    await activate(copies.nth(at))
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toMatch(new RegExp(`^${made.Path.key}: Path, section "${name}" \\(nucleus://issue/${made.Path.id}#.+\\)$`))
    await activate(message(page).getByRole('button', { name: 'Dismiss' }))
  }
  const section = (await page.evaluate(() => navigator.clipboard.readText())).match(/#(.+)\)$/)![1]
  expect(await agent('issue_read_section', { orgId: org.orgId, key: made.Path.key, section })).toMatchObject({ markdown: expect.stringContaining('## Look') })
})

async function permit(page: Page, permissions: string[]) {
  chromiumOnly(page, 'clipboard permissions')
  await page.context().grantPermissions(permissions)
}

async function leaveEdit(page: Page) {
  if (isPhone(page)) await activate(page.getByRole('button', { name: 'Done', exact: true }))
  else await page.keyboard.press('Escape')
}

test('Accept opens the next one, and the last one goes back to Today; Undo returns', async ({ page }) => {
  const { url, today, made, statusOf } = await setUp(page, ['Path', 'Header'])
  await page.goto(today)
  await activate(page.getByTestId('today-row').filter({ hasText: made.Path.key }).getByRole('link'))
  await expect(title(page)).toHaveText('Path')
  await activate(accept(page))
  await expect(title(page)).toHaveText('Header')
  await expect(title(page)).toBeFocused()
  await expect(message(page)).toContainText(`${made.Path.key} accepted. This is the next one`)
  await expectPosition(page, '1 left to check')
  // The first done status, not the last.
  await expect.poll(() => statusOf('Path')).toBe('Done')

  await activate(undo(page))
  await expect(title(page)).toHaveText('Path')
  await expect(title(page)).toBeFocused()
  await expect(panel(page)).toBeVisible()
  await expect.poll(() => statusOf('Path')).toBe('Review')

  // A press elsewhere in between: two on the same place at once are a double click.
  await activate(title(page))
  await activate(accept(page))
  await expect(title(page)).toHaveText('Header')
  await activate(title(page))
  await activate(accept(page))
  await expect(page).toHaveURL(new RegExp(`${today}$`))
  await expect(message(page)).toContainText(`${made.Header.key} accepted`)
  await expect(message(page)).not.toContainText('next one')
  await expect.poll(() => statusOf('Header')).toBe('Done')
  await activate(undo(page))
  await expect(page.getByTestId('today-row').filter({ hasText: made.Header.key })).toBeVisible()
  await expect.poll(() => statusOf('Header')).toBe('Review')

  // Opened by its address there is no Today to go back to: it stays, done.
  await page.goto(url('Header'))
  await activate(accept(page))
  await expect(message(page)).toContainText(`${made.Header.key} accepted`)
  await expect(title(page)).toHaveText('Header')
  await expect(panel(page)).toHaveCount(0)
  await expect(title(page)).toBeFocused()
  await expect(page.getByTestId('comment-composer')).toBeVisible()
  await activate(undo(page))
  await expect(panel(page)).toBeVisible()
})

test('the parts of the screen have no accessibility problems', async ({ page }) => {
  const { url } = await setUp(page, ['Path'])
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto(url('Path'))
  await expect(accept(page)).toBeVisible()
  const problems = async (...parts: string[]) => {
    const found: string[] = []
    for (const colorScheme of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme })
      await expect(page.locator('html')).toHaveAttribute('data-theme', colorScheme)
      const axe = new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22a', 'wcag22aa'])
      for (const part of parts) axe.include(`[data-testid="${part}"]`)
      for (const v of (await axe.analyze()).violations) found.push(`${colorScheme}: ${v.id} ${v.nodes.map((n) => n.html).join(' ')}`)
    }
    return found
  }
  expect(await problems('check-line', 'check-text', 'check-bar')).toEqual([])
  await activate(sendBack(page))
  await expect(field(page)).toBeFocused()
  expect(await problems('send-back-form')).toEqual([])
})

test('a double click accepts one issue', async ({ page }) => {
  test.skip(isPhone(page), 'a phone has no double click')
  const { url, statusOf } = await setUp(page, ['Path', 'Header', 'Board'])
  // Each was open before, so the next one is there at once.
  for (const name of ['Board', 'Header', 'Path']) await page.goto(url(name))
  await accept(page).dblclick()
  await expect(title(page)).toHaveText('Header')
  await expect.poll(() => statusOf('Path')).toBe('Done')
  await expect(accept(page)).toBeVisible()
  expect(await statusOf('Header')).toBe('Review')
})

test('Send back asks what is missing, saves it as a comment and moves the issue; Undo takes back both', async ({ page }) => {
  const { url, made, statusOf, comments } = await setUp(page, ['Path', 'Header'])
  await page.goto(url('Path'))
  // The text behind it stays where it is. Playwright's own click would scroll to the button first.
  const at = (await sendBack(page).boundingBox())!
  if (isPhone(page)) await page.touchscreen.tap(at.x + 10, at.y + 10)
  else await page.mouse.click(at.x + 10, at.y + 10)
  await expect(field(page)).toBeFocused()
  // The phone's sheet hides the rest from the role tree.
  await expect(page.getByRole('heading', { level: 1, includeHidden: true })).toBeInViewport({ ratio: 1 })
  await expect(form(page)).toContainText('Saved as a comment. The issue goes back to Todo.')
  const send = form(page).getByRole('button', { name: 'Send back' })
  await expect(send).toHaveAttribute('aria-disabled', 'true')
  await field(page).fill('   \n ')
  await field(page).press('ControlOrMeta+Enter')
  await expect(send).toHaveAttribute('aria-disabled', 'true')
  expect(await comments('Path')).toBe(0)

  // Cancel keeps what was written.
  await field(page).fill('The menu closes when I scroll.')
  await activate(form(page).getByRole('button', { name: 'Cancel' }))
  await expect(form(page)).toHaveCount(0)
  await expect(sendBack(page)).toBeFocused()
  await activate(sendBack(page))
  await expect(field(page)).toHaveValue('The menu closes when I scroll.')
  await field(page).press('Escape')
  await expect(form(page)).toHaveCount(0)
  await expect(title(page)).toHaveText('Path')
  expect(await comments('Path')).toBe(0)

  // The comment is refused: the issue stays, and so does the text.
  await page.route('**/cmd/issues.AddComment', (r) => r.fulfill({ status: 503, json: { error: { code: 'unavailable', message: 'down' } } }))
  await activate(sendBack(page))
  await activate(field(page))
  await activate(send)
  await expect(form(page).getByRole('alert')).toBeVisible()
  await expect(field(page)).toHaveValue('The menu closes when I scroll.')
  expect(await statusOf('Path')).toBe('Review')
  await page.unroute('**/cmd/issues.AddComment')

  await activate(field(page))
  await activate(send)
  await expect(message(page)).toContainText(`${made.Path.key} sent back to Todo`)
  await expect(title(page)).toHaveText('Path')
  await expect(title(page)).toBeFocused()
  await expect(panel(page)).toHaveCount(0)
  await expect(page.getByTestId('comment')).toContainText('The menu closes when I scroll.')
  await expect.poll(() => statusOf('Path')).toBe('Todo')

  await activate(undo(page))
  await expect(panel(page)).toBeVisible()
  await expect(bar(page)).toBeVisible()
  await expect.poll(() => statusOf('Path')).toBe('Review')
  await expect.poll(() => comments('Path')).toBe(0)
})

test('one button moves the issue to its next status, with Undo, up to the check', async ({ page }) => {
  const { org, project, statusOf, made } = await setUp(page, [])
  made.Path = await cmd<Issue>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Path', status: 'Todo' })
  await page.goto(`/o/${org.orgId}/issue/${made.Path.key}`)
  await expect(next(page)).toHaveText('Start')
  await expect(status(page)).toHaveAccessibleName('Status: Todo, change status')
  await expect(status(page)).toHaveCount(1)
  if (isPhone(page)) {
    const [one, two, head] = await Promise.all([status(page), next(page), title(page)].map(async (l) => (await l.boundingBox())!))
    expect([one.height, two.height]).toEqual([44, 44])
    expect(two.y).toBe(one.y)
    expect(one.y + one.height).toBeLessThanOrEqual(head.y)
  }
  await activate(next(page))
  await expect(message(page)).toContainText(`${made.Path.key} moved to In progress`)
  await expect(next(page)).toHaveText('Ready to check')
  await expect(next(page)).toBeFocused()
  // Whole and apart with the longest of the usual words. In a wider font, as other systems have, the button may take a line of its own.
  for (const wide of [false, true]) {
    await page.evaluate((on) => document.documentElement.style.setProperty('--font-ui', on ? 'Verdana, "DejaVu Sans", sans-serif' : ''), wide)
    const [one, two] = await Promise.all([status(page), next(page)].map(async (l) => (await l.boundingBox())!))
    expect(two.x >= one.x + one.width || two.y >= one.y + one.height, `apart, wide font: ${wide}`).toBe(true)
    expect(two.x + two.width).toBeLessThanOrEqual(page.viewportSize()!.width)
    for (const words of [status(page).getByText('In progress', { exact: true }), next(page).getByText('Ready to check')]) {
      expect(await words.evaluate((el) => el.scrollWidth <= el.clientWidth), `whole, wide font: ${wide}`).toBe(true)
    }
  }
  await page.evaluate(() => document.documentElement.style.removeProperty('--font-ui'))
  await expect.poll(() => statusOf('Path')).toBe('In progress')
  await activate(undo(page))
  await expect(next(page)).toHaveText('Start')
  await expect.poll(() => statusOf('Path')).toBe('Todo')

  if (isPhone(page)) await activate(next(page))
  else await next(page).dblclick()
  await expect(next(page)).toHaveText('Ready to check')
  await expect.poll(() => statusOf('Path')).toBe('In progress')
  await activate(title(page))
  await activate(next(page))
  // Accept takes its place: one button goes on, not two.
  await expect(accept(page)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Accept' })).toHaveCount(1)
  await expect(next(page)).toHaveCount(0)
  // A phone has the status of an issue to check with its other attributes.
  if (!isPhone(page)) {
    await expect(status(page)).toHaveAccessibleName('Status: Review, change status')
    await expect(status(page)).toBeFocused()
  }
  await expect.poll(() => statusOf('Path')).toBe('Review')
  await activate(undo(page))
  await expect(next(page)).toHaveText('Ready to check')
  await expect.poll(() => statusOf('Path')).toBe('In progress')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})

test('a comment being written and a tick just made are still there once the issue waits', async ({ page }) => {
  const { org, url, agent, made, ticks, comments, statusOf } = await setUp(page, ['Path'])
  await agent('issue_set_status', { orgId: org.orgId, key: made.Path.key, status: 'In progress' })
  await page.goto(url('Path'))
  await activate(page.getByTestId('editor').getByRole('checkbox').nth(1))
  await activate(next(page))
  await expect(panel(page).getByText('3 of 3 done')).toBeVisible()
  await activate(panel(page).getByRole('checkbox').nth(0))
  await expect.poll(() => ticks('Path')).toEqual([false, true, true])

  await agent('issue_set_status', { orgId: org.orgId, key: made.Path.key, status: 'In progress' })
  const comment = page.getByTestId('comment-editor')
  await activate(comment)
  await page.keyboard.type('One more thing')
  await agent('issue_set_status', { orgId: org.orgId, key: made.Path.key, status: 'Review' })
  await expect(panel(page)).toBeVisible()
  await expect(comment).toContainText('One more thing')
  await expect(bar(page)).toHaveCount(0)
  await activate(page.getByTestId('comment-post'))
  await expect(accept(page)).toBeVisible()
  await expect(title(page)).toBeFocused()
  await expect.poll(() => comments('Path')).toBe(1)
  expect(await statusOf('Path')).toBe('Review')
})

test('a key held on the next step moves the issue one step', async ({ page }) => {
  test.skip(isPhone(page), 'a phone has no keys')
  const { org, url, agent, made, statusOf } = await setUp(page, ['Path'])
  await agent('issue_set_status', { orgId: org.orgId, key: made.Path.key, status: 'In progress' })
  await page.goto(url('Path'))
  await next(page).focus()
  await page.keyboard.down('Enter')
  await expect(status(page)).toBeFocused()
  // The same key, still down.
  for (let i = 0; i < 3; i++) await page.keyboard.down('Enter')
  await page.keyboard.up('Enter')
  await expect(page.getByTestId('status-menu')).toHaveCount(0)
  await expect(accept(page)).toBeVisible()
  await expect.poll(() => statusOf('Path')).toBe('Review')
})

test('a number in the status menu chooses a status; finished work has no next step', async ({ page }) => {
  test.skip(isPhone(page), 'a phone has no keys')
  const { org, project, statusOf, made } = await setUp(page, [])
  made.Path = await cmd<Issue>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Path', status: 'Todo' })
  await page.goto(`/o/${org.orgId}/issue/${made.Path.key}`)
  await expect(title(page)).toBeFocused()
  const menu = page.getByTestId('status-menu')
  await page.keyboard.press('s')
  await expect(menu.locator('kbd')).toHaveText(['1', '3', '4', '5', '6'])
  await expect(menu.getByRole('menuitemradio', { name: 'Todo' })).toBeChecked()
  // Letters still look for a name, and no other shortcut answers.
  await page.keyboard.press('r')
  await expect(menu.getByRole('menuitemradio', { name: 'Review' })).toBeFocused()
  await page.keyboard.press('Escape')
  await page.keyboard.press('s')
  await page.keyboard.press('5')
  await expect(menu).toHaveCount(0)
  await expect(message(page)).toContainText('moved to Done')
  await expect(status(page)).toHaveAccessibleName('Status: Done, change status')
  await expect(status(page)).toBeFocused()
  await expect(next(page)).toHaveCount(0)
  await expect.poll(() => statusOf('Path')).toBe('Done')

  // The same menu on a row of the list.
  await page.goto(`/o/${org.orgId}/p/FRT?group=label`)
  await page.getByTestId('status-button').first().press('Enter')
  await page.keyboard.press('2')
  await expect(message(page)).toContainText('moved to Todo')
  await expect.poll(() => statusOf('Path')).toBe('Todo')
})

test('without an Outcome or criteria it says so and shows the whole text', async ({ page }) => {
  const { url, org, project } = await setUp(page, ['Path'], [heading('Problem'), paragraph('The level is a drop-down.'), heading('Outcome')])
  await page.goto(url('Path'))
  await expect(page.getByTestId('check-missing')).toHaveText('This issue has no Outcome and no acceptance criteria. The full description is below.')
  await expect(page.getByTestId('check-text').getByRole('heading')).toHaveText(['Problem', 'Outcome'])
  await expect(page.getByText('The level is a drop-down.')).toBeVisible()
  await expect(accept(page)).toBeVisible()

  const empty = await cmd<Issue>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Nothing', status: 'Review' })
  await page.goto(`/o/${org.orgId}/issue/${empty.key}`)
  await expect(page.getByTestId('check-missing')).toHaveText('This issue has no Outcome and no acceptance criteria.')
  await activate(page.getByTestId('add-description'))
  await expect(page.getByTestId('editor')).toBeFocused()
})

/** Someone else of the organization, with this role. */
async function member(root: Page, browser: Browser, baseURL: string | undefined, orgId: string, role: string) {
  const [userId, username, password] = [uuidv7(), uniq('check').replace(' ', '-'), 'member password 1234']
  await cmd(root.request, 'org.CreateUser', { userId, username, password })
  await cmd(root.request, 'org.GrantRole', { orgId, userId, resourceKind: 'org', resourceId: orgId, role })
  const ctx = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] }, viewport: root.viewportSize() ?? undefined, hasTouch: isPhone(root), serviceWorkers: 'block' })
  const page = await ctx.newPage()
  expect((await page.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password } } })).ok()).toBe(true)
  return { ctx, page, userId }
}

test('who can only read sees the result without the buttons, and one for somebody else has its usual place', async ({ page: root, browser, baseURL }) => {
  const { url, org, project, made } = await setUp(root, ['Path', 'Header'])
  const { ctx, page, userId } = await member(root, browser, baseURL, org.orgId, 'read_only')
  await page.goto(url('Path'))
  await expect(panel(page)).toContainText('The level is now a path.')
  await expectPosition(page, '1 of 2')
  await expect(bar(page)).toHaveCount(0)
  await expect(panel(page).getByRole('checkbox').first()).toHaveAttribute('aria-disabled', 'true')
  // Nor a next step, where the issue has one.
  await cmd(root.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Board', status: 'Todo' })
  await page.goto(`/o/${org.orgId}/issue/FRT-3`)
  await expect(title(page)).toHaveText('Board')
  await openAttributes(page)
  await expect(page.getByTestId('issue-status-readonly')).toContainText('Todo')
  await expect(next(page)).toHaveCount(0)
  await ctx.close()

  await cmd(root.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'org', resourceId: org.orgId, role: 'editor' })
  await cmd(root.request, 'issues.SetAssignee', { orgId: org.orgId, issueId: made.Path.id, assigneeId: userId })
  await root.goto(url('Path'))
  await expect(accept(root)).toBeVisible()
  await expectPosition(root, '2 of 3')
  await leaveIssue(root)
  await expect(root.getByTestId('issue-row').first()).toBeVisible()
})
