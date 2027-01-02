import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, isPhone, isolatedOrg, openAttributes, openEmptyFields, uniq } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

// FEN-328, FEN-268: an issue shows what it has. What it lacks is one line of
// add buttons and one line of empty fields; the line under the title counts
// its sub-issues and linked pages.

const box = async (l: Locator) => (await l.boundingBox())!

async function setUp(page: Page) {
  const org = await isolatedOrg(page.request, 'Sections')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Sections', keyPrefix: 'SEC' })
  const create = (title: string, more = {}) => cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, projectId: project.id, issueId: uuidv7(), title, ...more })
  const open = async ({ key }: { key: string }) => {
    await page.goto(`/o/${org.orgId}/issue/${key}`)
    await expect(page.getByTestId('link-page')).toBeVisible()
  }
  return { org, project, create, open }
}

const line = (page: Page) => page.getByTestId('add-line')

test('with nothing linked there is one line of add buttons, 60px at most on the computer', async ({ page }) => {
  const { create, open } = await setUp(page)
  await open(await create('Paint the shed'))
  await expect(line(page).getByRole('button')).toHaveText(['Sub-issue', 'Link issue', 'Link page'])
  for (const id of ['sub-issues', 'issue-links', 'linked-pages']) await expect(page.getByTestId(id)).toHaveCount(0)
  // What it takes: how much higher the activity stands without it.
  const timeline = page.getByTestId('timeline')
  const top = (await box(timeline)).y
  await line(page).evaluate((el) => { el.style.display = 'none' })
  const taken = top - (await box(timeline)).y
  expect(taken).toBeGreaterThan(20)
  expect(taken).toBeLessThanOrEqual(isPhone(page) ? 64 : 60)
})

test('the first sub-issue opens its section where the line was, with the focus in the field', async ({ page }) => {
  const { create, open } = await setUp(page)
  await open(await create('Paint the shed'))
  const add = page.getByTestId('add-sub-issue')
  const field = page.getByTestId('sub-issue-input')
  const scrolled = () => page.locator('#content').evaluate((el) => el.scrollTop)
  await add.scrollIntoViewIfNeeded()
  const [before, place] = [await scrolled(), await box(add)]
  await activate(add)
  await expect(field).toBeFocused()
  expect(Math.abs((await box(page.getByTestId('sub-issues'))).y - place.y)).toBeLessThan(40)
  await page.keyboard.type('Sand the wood')
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('sub-issue')).toHaveText(/Sand the wood/)
  await expect(field).toBeFocused()
  await expect(field).toHaveValue('')
  expect(await scrolled()).toBe(before)
  await expect(line(page).getByRole('button')).toHaveText(['Link issue', 'Link page'])
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('sub-issues').getByTestId('add-sub-issue')).toBeFocused()
})

test('leaving the field without a sub-issue puts the line back, and what was pressed still works', async ({ page }) => {
  const { create, open } = await setUp(page)
  await open(await create('Paint the shed'))
  const add = page.getByTestId('add-sub-issue')
  await activate(add)
  await expect(page.getByTestId('sub-issue-input')).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('sub-issues')).toHaveCount(0)
  await expect(add).toBeFocused()
  await activate(add)
  await expect(page.getByTestId('sub-issue-input')).toBeFocused()
  // The section goes as the field is left: the button under the pointer may not move before the click.
  await activate(page.getByTestId('link-page'))
  await expect(page.getByRole('combobox', { name: 'Find a page' })).toBeFocused()
  await expect(page.getByTestId('sub-issues')).toHaveCount(0)
})

test('Shift+Tab from the empty field keeps the focus on the button, back in the line', async ({ page }) => {
  test.skip(isPhone(page), 'a phone has no Tab key')
  const { create, open } = await setUp(page)
  await open(await create('Paint the shed'))
  await activate(page.getByTestId('add-sub-issue'))
  await expect(page.getByTestId('sub-issue-input')).toBeFocused()
  await page.keyboard.press('Shift+Tab')
  await expect(page.getByTestId('sub-issues')).toHaveCount(0)
  await expect(line(page).getByTestId('add-sub-issue')).toBeFocused()
})

test('a page picker keeps its text when someone else links the first page', async ({ page }) => {
  const { org, create, open } = await setUp(page)
  const pageId = await createPage(page.request, org, { name: uniq('Plan') })
  const shed = await create('Paint the shed')
  await open(shed)
  await activate(page.getByTestId('link-page'))
  const field = page.getByTestId('page-picker').getByRole('combobox')
  await field.fill('Pla')
  await cmd(page.request, 'links.LinkIssuePage', { orgId: org.orgId, issueId: shed.id, pageId, linkId: uuidv7() })
  // The line under the title counts it: the link has arrived.
  await expect(page.getByTestId('issue-view')).toContainText('1 linked page')
  await expect(field).toHaveValue('Pla')
  await expect(field).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('linked-pages').getByTestId('link-page')).toBeFocused()
})

test('the first link opens its section with the focus in it, and the last one removed gives the line back', async ({ page }) => {
  const { org, create, open } = await setUp(page)
  const name = uniq('Plan')
  await createPage(page.request, org, { name })
  const shed = await create('Paint the shed')
  const fence = await create('Mend the fence')
  await open(shed)

  await activate(page.getByTestId('link-page'))
  await expect(page.getByTestId('page-picker').getByRole('combobox')).toBeFocused()
  await page.keyboard.type(name)
  await expect(page.getByTestId('page-picker').getByRole('option').first()).toContainText(name)
  await page.keyboard.press('Enter')
  const pages = page.getByTestId('linked-pages')
  await expect(pages.getByTestId('linked-page')).toHaveCount(1)
  await expect(pages.getByTestId('link-page')).toBeFocused()

  await activate(page.getByTestId('link-issue'))
  await activate(page.getByRole('menuitemradio', { name: 'Blocks' }))
  await page.getByRole('combobox', { name: 'Find an issue' }).fill(fence.key)
  await expect(page.getByRole('option', { name: new RegExp(fence.key) })).toBeVisible()
  await page.keyboard.press('Enter')
  const links = page.getByTestId('issue-links')
  await expect(links.getByTestId('issue-link')).toHaveCount(1)
  await expect(links.getByTestId('link-issue')).toBeFocused()
  await expect(line(page).getByRole('button')).toHaveText(['Sub-issue'])

  await activate(links.getByTestId('issue-link-remove'))
  await expect(links).toHaveCount(0)
  await expect(line(page).getByTestId('link-issue')).toBeFocused()
  await activate(pages.getByRole('button', { name: `Remove link to ${name}` }))
  await expect(line(page).getByRole('button')).toHaveText(['Sub-issue', 'Link issue', 'Link page'])
  await expect(line(page).getByTestId('link-page')).toBeFocused()
})

test('empty fields fold behind one line; a key opens its field, which stays once it has a value', async ({ page }) => {
  const { org, project, create, open } = await setUp(page)
  await cmd(page.request, 'issues.CreateLabel', { orgId: org.orgId, projectId: project.id, labelId: uuidv7(), name: 'Design', color: 'sky' })
  await open(await create('Paint the shed'))
  const fold = page.getByTestId('empty-fields')
  await openAttributes(page)
  await expect(fold).toHaveText('3 empty fields')
  await expect(fold).toHaveAttribute('aria-expanded', 'false')
  for (const id of ['issue-priority', 'issue-assignee', 'issue-type']) await expect(page.getByTestId(id)).toBeVisible()
  const labels = page.getByTestId('issue-labels')
  await expect(labels).toHaveCount(0)

  // On a phone the key opens the sheet with it.
  if (isPhone(page)) {
    await page.keyboard.press('Escape')
    await expect(fold).toHaveCount(0)
  }
  await page.keyboard.press('l')
  await expect(page.getByTestId('labels-picker').getByRole('combobox')).toBeFocused()
  await page.keyboard.press('Enter')
  await page.keyboard.press('Escape')
  await expect(labels).toBeFocused()
  await expect(labels).toHaveAccessibleName('Labels: Design, change labels')
  await expect(fold).toHaveText('2 empty fields')
  // Folded again, the label stays.
  await activate(fold)
  await expect(page.getByTestId('issue-due')).toHaveCount(0)
  await expect(labels).toBeVisible()
  await openEmptyFields(page)
  for (const id of ['issue-due', 'issue-parent']) await expect(page.getByTestId(id)).toBeInViewport()
  if (isPhone(page)) expect((await box(fold)).height).toBeGreaterThanOrEqual(44)
})

test('who may only read sees neither the add buttons nor the empty fields', async ({ page, browser, baseURL }) => {
  const { org, project, create } = await setUp(page)
  const issue = await create('Paint the shed')
  const username = uniq('reader').replace(' ', '-')
  const password = 'member password 1234'
  const userId = uuidv7()
  await cmd(page.request, 'org.CreateUser', { userId, username, password })
  await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'project', resourceId: project.id, role: 'read_only' })
  const ctx = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] }, viewport: page.viewportSize() })
  const reader = await ctx.newPage()
  await reader.goto(`/o/${org.orgId}/issue/${issue.key}`)
  await reader.getByLabel('Username').fill(username)
  await reader.getByLabel('Password', { exact: true }).fill(password)
  await activate(reader.getByRole('button', { name: 'Sign in to Nucleus' }))
  await expect(reader.getByTestId('issue-title')).toBeVisible()
  await openAttributes(reader)
  await expect(reader.getByTestId('issue-assignee-readonly')).toContainText('Unassigned')
  if (isPhone(reader)) await reader.keyboard.press('Escape')
  await expect(reader.getByTestId('timeline-event').first()).toBeVisible()
  for (const id of ['add-line', 'empty-fields', 'issue-labels-readonly', 'issue-due-readonly', 'issue-parent-readonly', 'sub-issues', 'issue-links', 'linked-pages']) {
    await expect(reader.getByTestId(id), id).toHaveCount(0)
  }
  await ctx.close()
})

test('the line under the title counts the sub-issues and the linked pages', async ({ page }) => {
  const { org, create, open } = await setUp(page)
  const issue = await create('Paint the shed')
  await open(issue)
  const meta = page.getByTestId('issue-meta')
  await expect(meta).toHaveText(/Updated [^·]+$/)
  await activate(page.getByTestId('add-sub-issue'))
  await page.getByTestId('sub-issue-input').fill('Sand the wood')
  await page.keyboard.press('Enter')
  await expect(meta).toHaveText(/ · 1 sub-issue$/)
  for (const name of ['Plan', 'Colors']) {
    const pageId = await createPage(page.request, org, { name: uniq(name) })
    await cmd(page.request, 'links.LinkIssuePage', { orgId: org.orgId, issueId: issue.id, pageId, linkId: uuidv7() })
  }
  await page.reload()
  await expect(meta).toHaveText(/ · 1 sub-issue · 2 linked pages$/)
})
