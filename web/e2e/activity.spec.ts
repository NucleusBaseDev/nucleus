import type { Locator } from '@playwright/test'
import { activate, expect, test, type Page } from './test.ts'
import { agentOf } from './agent-helpers.ts'
import { cmd, createPage, firstOrg, isolatedOrg, isPhone, openRail, readPage, uniq, withIds, type Doc, type Org } from './kb-helpers.ts'
import { v7 as uuidv7 } from 'uuid'

// FEN-49, FEN-50 and FEN-306: the workspace Activity feed lists changes newest
// first, one line for what someone does to an item in a row, filters them, opens
// their items and reverts through History; it also opens as a panel over the
// current page. Desktop and phone-touch.

const para = (t: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: t }] }] })

/** A page with a restore in its activity: the restore entry carries the version it wrote. */
async function restoredPage(page: Page, org: Org) {
  const name = uniq('Activity')
  const pid = await createPage(page.request, org, { name, doc: para('first') })
  const saved = await cmd<{ version: { id: string } }>(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
  const cur = await readPage(page.request, org, pid)
  await cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId: pid, baseContentRevision: cur.contentRevision, content: withIds(para('second')) })
  const now = await readPage(page.request, org, pid)
  await cmd(page.request, 'history.RestoreVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid, versionId: saved.version.id, baseRevision: now.revision })
  return { name, pid }
}

/** Turns a filter on and closes what it was chosen in: the phone's sheet, or the computer's menu, by keyboard. */
async function choose(page: Page, filter: string, name: string) {
  const button = page.getByTestId('activity-filter-button')
  const menu = page.getByTestId(`activity-filter-${filter}-menu`)
  if (isPhone(page)) {
    await activate(button)
    await activate(page.getByTestId(`activity-filter-${filter}`))
    await activate(menu.getByRole('menuitemradio', { name }))
    await activate(page.getByRole('button', { name: 'Done' }))
  } else {
    await button.press('Enter')
    await page.getByTestId(`activity-filter-${filter}`).press('ArrowRight')
    await menu.getByRole('menuitemcheckbox', { name }).press('Enter')
    await expect(menu.getByRole('menuitemcheckbox', { name })).toBeChecked()
    await page.keyboard.press('Escape')
  }
  await expect(button).toBeFocused()
}

/** An issue in a project of its own, and its statuses by name. */
async function newIssue(page: Page, org: Org) {
  const project = await cmd<{ id: string; statuses: { id: string; name: string }[] }>(page.request, 'issues.CreateProject', {
    orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Activity', keyPrefix: 'ACT',
  })
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Use the full width' })
  const move = (name: string) => cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: issue.id, statusId: project.statuses.find((s) => s.name === name)!.id })
  return { ...issue, move }
}

test('the feed lists, filters, opens and reverts', async ({ page }) => {
  // Its own organization: other tests’ entries would move the rows under a click (FEN-218).
  const org = await isolatedOrg(page.request, 'Activity feed')
  const { name, pid } = await restoredPage(page, org)

  await page.goto(`/o/${org.orgId}`)
  const nav = await openRail(page)
  await activate(nav.getByTestId('nav-activity'))
  await expect(page.getByTestId('activity-screen')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Activity', level: 1 })).toBeFocused()

  // One line for the three changes, which opens to each, oldest first.
  const mine = page.getByTestId('activity-row').filter({ hasText: name })
  await expect(mine).toHaveCount(1)
  await expect(mine).toContainText('did 3 things to')
  const show = mine.getByRole('button', { name: 'Show 3 changes' })
  await show.focus()
  await page.keyboard.press('Enter')
  await expect(show).toHaveAttribute('aria-expanded', 'true')
  const lines = mine.getByTestId('change-lines').getByRole('listitem')
  await expect(lines).toHaveText([/^created it/, /^changed the content/, /^restored a version/])

  // Nothing here is an agent's work.
  await choose(page, 'actorKind', 'Agents only')
  await expect(page).toHaveURL(/[?&]actorKind=agent/)
  await expect(mine).toHaveCount(0)
  await activate(page.getByRole('button', { name: 'Remove filter: Who, Agents only' }))
  await expect(mine).toHaveCount(1)

  // Filter by action: in the menu, or in the phone's sheet.
  await choose(page, 'action', 'Created')
  await expect(page).toHaveURL(/[?&]action=create/)
  await expect(mine).toContainText(`created ${name}`)
  await page.reload()
  await expect(mine).toContainText(`created ${name}`)
  await activate(page.getByRole('button', { name: 'Remove filter: Action, Created' }))
  await expect(page).not.toHaveURL(/action=/)
  await expect(page.getByTestId('activity-filter-button')).toBeFocused()
  await expect(mine).toContainText('did 3 things to')

  // Only the restore wrote a version, so only it offers Revert.
  await activate(show)
  await expect(mine.getByTestId('activity-revert')).toHaveCount(1)
  const revert = lines.nth(2).getByRole('link', { name: 'Revert…' })
  await expect(revert).toBeVisible()
  await expect(revert).toHaveCSS('width', test.info().project.use.hasTouch ? '44px' : '28px')
  if (!test.info().project.use.hasTouch) {
    await revert.focus()
    await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('activity-revert-tooltip')).toBeHidden()
    await expect(revert).toBeFocused()
    await mine.getByTestId('activity-open').focus()
    await revert.hover()
    await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
  }
  await activate(revert)
  await expect(page).toHaveURL(new RegExp(`/page/${pid}\\?version=`))
  await expect(page.getByTestId('history-panel')).toBeVisible()
  await expect(page.getByTestId('version-preview')).toBeVisible()
  await expect(page.locator('[data-testid="history-row"][aria-pressed="true"]')).toHaveCount(1)
  // It selects the version before the restore, so Restore undoes it.
  await activate(page.getByTestId('history-restore'))
  await expect(page.getByTestId('editor')).toContainText('second')
  await expect.poll(async () => JSON.stringify((await readPage(page.request, org, pid)).content)).toContain('second')

  // Opening an entry opens its item.
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
  await expect(mine).toContainText('did 4 things to')
  await activate(mine.getByTestId('activity-open'))
  await expect(page).toHaveURL(new RegExp(`/page/${pid}$`))
})

test('a Revert focused out of view scrolls into view and still shows its tooltip', async ({ page }) => {
  test.skip(!!test.info().project.use.hasTouch, 'tooltips need a keyboard or a mouse')
  const org = await isolatedOrg(page.request, 'Revert tip')
  await restoredPage(page, org)
  // Newer entries push the restore below the fold.
  for (let i = 0; i < 25; i++) await createPage(page.request, org, { name: uniq('Newer') })
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
  await page.getByTestId('activity-row').last().getByTestId('activity-show').press('Enter')
  await page.getByTestId('activity-row').first().getByTestId('activity-open').focus()
  const revert = page.getByTestId('activity-revert')
  await expect(revert).toHaveCount(1)
  await expect(revert).not.toBeInViewport()
  await revert.focus()
  await expect(revert).toBeInViewport()
  await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
  // It stays while Revert has focus, and Escape or leaving closes it.
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => requestAnimationFrame(r)))))
  await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('activity-revert-tooltip')).toBeHidden()
  await expect(revert).toBeFocused()
  const item = page.getByTestId('activity-row').filter({ has: revert }).getByTestId('activity-open')
  await item.focus()
  await revert.focus()
  await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
  await item.focus()
  await expect(page.getByTestId('activity-revert-tooltip')).toBeHidden()
  // Escape right after the focus closes it too, before the next frames.
  await revert.evaluate(async (el) => {
    el.focus()
    await new Promise((r) => setTimeout(r))
    el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
  })
  await expect(revert).toBeFocused()
  await expect(page.getByTestId('activity-revert-tooltip')).toBeHidden()
})

test('the feed opens as a panel over the current page', async ({ page }) => {
  const org = await firstOrg(page.request)
  const { name, pid } = await restoredPage(page, org)
  await page.goto(`/o/${org.orgId}/page/${pid}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  const nav = await openRail(page)
  await activate(nav.getByTestId('activity-panel-toggle'))
  const panel = page.getByTestId('activity-panel')
  await expect(panel).toBeVisible()
  await expect(panel.getByTestId('activity-row').filter({ hasText: name })).toContainText('did 3 things to')
  // The screen stays where it was underneath. A phone's menu opens from Today, not from a page.
  await expect(page).toHaveURL(isPhone(page) ? /\/today$/ : new RegExp(`/page/${pid}$`))
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
})

test('a live change joins its run, which stays open and in its place', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Live run')
  const issue = await newIssue(page, org)
  const agent = await agentOf(page.request)
  await agent('issue_set_status', { orgId: org.orgId, key: issue.key, status: 'In progress' })
  await agent('issue_set_priority', { orgId: org.orgId, key: issue.key, priority: 'low' })
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
  const run = page.getByTestId('activity-row').filter({ hasText: '(Claude Code)' })
  await expect(run).toHaveCount(1)
  const show = run.getByTestId('activity-show')
  await activate(show)
  const lines = run.getByTestId('change-lines').getByRole('listitem')
  await expect(lines).toHaveText([/^moved it from Todo to In progress/, /^set the priority to Low/])

  await agent('issue_set_priority', { orgId: org.orgId, key: issue.key, priority: 'high' })
  await expect(lines).toHaveCount(3)
  await expect(lines.nth(2)).toContainText('raised the priority from Low to High')

  // What others do comes above it, and the open run keeps its place once the page can scroll.
  for (let i = 0; i < 20; i++) await createPage(page.request, org, { name: uniq('Above') })
  await expect(page.getByTestId('activity-row')).toHaveCount(23)
  await expect(show).toHaveAttribute('aria-expanded', 'true')
  await run.evaluate((el) => el.scrollIntoView({ block: 'center' }))
  await show.focus()
  const before = (await run.boundingBox())!.y
  for (let i = 0; i < 3; i++) await createPage(page.request, org, { name: uniq('Later') })
  await expect(page.getByTestId('activity-row')).toHaveCount(26)
  await expect.poll(async () => Math.abs((await run.boundingBox())!.y - before)).toBeLessThanOrEqual(1)
  await expect(show).toBeFocused()

  // A comment has a line of its own.
  await agent('issue_comment_add', { orgId: org.orgId, key: issue.key, markdown: 'Looks right.' })
  await expect(page.getByTestId('activity-row').filter({ hasText: 'commented on' })).toHaveCount(1)
  await expect(lines).toHaveCount(3)
})

test('a run that goes on in the next page is one line', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Long run')
  const issue = await newIssue(page, org)
  for (let i = 0; i < 30; i++) for (const status of ['Backlog', 'Todo']) await issue.move(status)
  let held = true
  const waiting: (() => void)[] = []
  await page.route(/\/activity\?.*cursor=/, async (route) => {
    if (held) await new Promise<void>((go) => waiting.push(go))
    await route.continue()
  })
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
  const run = page.getByTestId('activity-row').filter({ hasText: issue.key })
  await expect(run).toContainText('changed the status of')
  await expect(run).toContainText('50 times')
  await run.getByTestId('activity-show').focus()
  held = false
  waiting.forEach((go) => go())
  // The creation is the first of them.
  await expect(run).toContainText('did 61 things to')
  await expect(run).toHaveCount(1)
  await expect(run.getByTestId('activity-show')).toBeFocused()
})

test('each Revert of an opened run is its own target, and the focus stays in a row that becomes a run', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Reverts')
  const agent = await agentOf(page.request)
  const pid = await createPage(page.request, org, { name: uniq('Reverts'), doc: para('first') })
  const write = async (markdown: string) => {
    const { contentRevision } = await readPage(page.request, org, pid)
    await agent('kb_update_page', { orgId: org.orgId, pageId: pid, markdown, baseContentRevision: contentRevision })
  }
  await write('second')
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
  const row = page.getByTestId('activity-row').filter({ hasText: '(Claude Code)' })
  await row.getByTestId('activity-revert').focus()
  await write('third')
  const show = row.getByTestId('activity-show')
  await expect(show).toBeFocused()

  await activate(show)
  const reverts = row.getByTestId('activity-revert')
  await expect(reverts).toHaveCount(2)
  for (const revert of await reverts.all()) {
    expect(await revert.evaluate((el) => {
      const r = el.getBoundingClientRect()
      return [r.top + 1, r.bottom - 1].every((y) => el.contains(document.elementFromPoint(r.x + r.width / 2, y)))
    })).toBe(true)
  }
})

// FEN-280: the sheet lay over the menus it opens.
test('on the phone every filter in the sheet opens its menu in front', async ({ page }) => {
  test.skip(!isPhone(page), 'the computer has one menu')
  const org = await isolatedOrg(page.request, 'Filter sheet')
  await newIssue(page, org)
  await cmd(page.request, 'kb.CreateFolder', { orgId: org.orgId, folderId: uuidv7(), parentId: org.homeId, name: 'Specs' })
  const agent = await agentOf(page.request)
  await agent('kb_create_page', { orgId: org.orgId, folderId: org.homeId, name: 'Notes', markdown: 'Text' })

  /** What a finger would touch in the middle of it is it, or inside it. */
  const inFront = (target: Locator) => expect.poll(() => target.evaluate((el) => {
    const r = el.getBoundingClientRect()
    return el.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2))
  })).toBe(true)
  /** `controls` holds the filter button and the chips: the screen has them in its header, outside the list. */
  const check = async (place: Locator, controls: Locator | Page = place) => {
    await expect(place.getByTestId('activity-row')).toHaveCount(4)
    await activate(controls.getByTestId('activity-filter-button'))
    const filters = page.getByTestId('activity-filter-sheet').locator('[aria-haspopup="menu"]')
    await expect(filters).toHaveCount(8)
    for (const filter of await filters.all()) {
      await inFront(filter)
      await activate(filter)
      const options = page.getByRole('menu').getByRole('menuitemradio')
      await expect(options.nth(1)).toBeVisible()
      for (const option of await options.all()) await inFront(option)
      await page.keyboard.press('Escape')
      await expect(page.getByRole('menu')).toHaveCount(0)
    }
    await activate(page.getByTestId('activity-filter-itemKind'))
    await activate(page.getByRole('menuitemradio', { name: 'Issues' }))
    await activate(page.getByRole('button', { name: 'Done' }))
    await expect(controls.getByTestId('activity-chip-itemKind')).toHaveText('Issues')
    await expect(place.getByTestId('activity-row')).toHaveCount(1)
  }
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
  await check(page.getByTestId('activity-screen'), page)
  // And over the panel, which is a sheet itself.
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/today`)
  const nav = await openRail(page)
  await activate(nav.getByTestId('activity-panel-toggle'))
  await check(page.getByTestId('activity-panel'))
})
