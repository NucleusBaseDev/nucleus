import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { agentOf } from './agent-helpers.ts'
import { cmd, createPage, enterEdit, isolatedOrg, isPhone, itemAction, readPage, uniq, withIds, type Doc, type DocNode, type Org } from './kb-helpers.ts'
import { activate, chromiumOnly, expect, routedTest, test } from './test.ts'

// "Copy for agent": one line for an issue, a page or a heading, that an agent can look up.

const text = (value: string): DocNode => ({ type: 'text', text: value })
const para = (value: string): DocNode => ({ type: 'paragraph', content: [text(value)] })
const heading = (level: number, name: string, id = uuidv7()): DocNode => ({ type: 'heading', attrs: { level, id }, content: [text(name)] })
const item = (name: string): DocNode => ({ type: 'taskItem', attrs: { checked: false }, content: [para(name)] })
const doc = (...content: DocNode[]): Doc => withIds({ schemaVersion: 1, content })

const copyItem = (page: Page) => page.getByRole('button', { name: 'Copy for agent', exact: true })
const copyHeadings = (page: Page) => page.getByTestId('editor').getByRole('button', { name: 'Copy this heading for an agent' })
const title = (page: Page, name: string) => page.getByTestId('editor').getByRole('heading', { name, exact: true })
const message = (page: Page) => page.getByTestId('message')
const byHand = (page: Page) => page.getByRole('dialog', { name: 'Copy for agent' })
const clipboard = (page: Page) => page.evaluate(() => navigator.clipboard.readText())
const box = async (l: Locator) => (await l.boundingBox())!

/** Gives the page only these permissions: every other one is refused. */
function permit(page: Page, permissions: string[]) {
  chromiumOnly(page, 'clipboard permissions')
  return page.context().grantPermissions(permissions)
}
const allow = (page: Page) => permit(page, ['clipboard-read', 'clipboard-write'])
const refuse = (page: Page) => permit(page, [])

/** Presses the nth heading's button: with a mouse it shows over the heading. */
async function pressHeading(page: Page, n: number) {
  if (!isPhone(page)) await page.getByTestId('editor').getByRole('heading').nth(n).hover()
  await activate(copyHeadings(page).nth(n))
}

async function openPage(page: Page, content: Doc, name = 'Build order') {
  const org = await isolatedOrg(page.request, 'Copy')
  const id = await createPage(page.request, org, { name, doc: content })
  await page.goto(`/o/${org.orgId}/page/${id}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  return { org, id }
}

async function openIssue(page: Page, name: string, markdown: string) {
  const org = await isolatedOrg(page.request, 'Copy')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Frontend', keyPrefix: 'COPY' })
  const { id } = await cmd<{ id: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, projectId: project.id, issueId: uuidv7(), title: name, markdown })
  await page.goto(`/o/${org.orgId}/issue/COPY-1`)
  await expect(page.getByTestId('editor')).toBeVisible()
  return { org, id }
}

/** What an agent reads with a tool, over MCP with a token of its own. */
const agentReads = async (page: Page, org: Org, tool: string, args: Record<string, string>) => (await agentOf(page.request))(tool, { orgId: org.orgId, ...args })

test('a page and a heading are copied as a line that an agent can open, also after a rename', async ({ page }) => {
  await allow(page)
  const [goal, scope] = [uuidv7(), uuidv7()]
  const { org, id } = await openPage(page, doc(heading(2, 'Goal', goal), para('One'), heading(3, 'Scope [v1]', scope), para('Two')))
  await activate(copyItem(page))
  await expect(message(page)).toContainText('Copied for your agent')
  await expect(message(page).getByRole('button')).toHaveAccessibleName('Dismiss')
  await expect(page.getByTestId('announcer')).toHaveText('Copied for your agent')
  expect(await clipboard(page)).toBe(`Build order (nucleus://page/${id})`)
  expect(await agentReads(page, org, 'kb_read_page', { pageId: id })).toMatchObject({ name: 'Build order' })

  await activate(message(page).getByRole('button', { name: 'Dismiss' }))
  await pressHeading(page, 1)
  await expect(message(page)).toContainText('Copied for your agent')
  const line = await clipboard(page)
  expect(line).toBe(`Build order, section "Scope [v1]" (nucleus://page/${id}#${scope})`)

  // Renamed in the app.
  await enterEdit(page)
  await activate(page.getByTestId('editor').getByText('Scope [v1]'))
  await page.keyboard.press('End')
  await page.keyboard.type(' and limits')
  await expect.poll(async () => JSON.stringify((await readPage(page.request, org, id)).content)).toContain('Scope [v1] and limits')
  const [, pageId, section] = line.match(/nucleus:\/\/page\/(.+)#(.+)\)$/)!
  expect((await agentReads(page, org, 'kb_read_section', { pageId, section })).markdown).toContain('and limits\n\nTwo')
})

test('an issue and a heading of its description are copied with the key', async ({ page }) => {
  await allow(page)
  const { org, id } = await openIssue(page, 'Use the full width', '## Goal\n\nMore room.\n\n## Scope\n\nThe board.\n')
  await activate(copyItem(page))
  await expect(message(page)).toContainText('Copied for your agent')
  const line = await clipboard(page)
  expect(line).toBe(`COPY-1: Use the full width (nucleus://issue/${id})`)
  expect(await agentReads(page, org, 'issue_get', { key: line.split(':')[0] })).toMatchObject({ issueId: id, title: 'Use the full width' })
  await activate(message(page).getByRole('button', { name: 'Dismiss' }))
  await pressHeading(page, 1)
  await expect(message(page)).toBeVisible()
  const [, section] = (await clipboard(page)).match(new RegExp(`^COPY-1: Use the full width, section "Scope" \\(nucleus://issue/${id}#(.+)\\)$`))!
  expect(await agentReads(page, org, 'issue_read_section', { key: 'COPY-1', section })).toMatchObject({ markdown: '## Scope\n\nThe board.\n' })
})

test('where the browser refuses, the line is there to copy by hand', async ({ page }) => {
  await refuse(page)
  const id = uuidv7()
  const { id: pageId } = await openPage(page, doc(heading(2, 'Goal', id), para('One')))
  const line = page.getByRole('textbox', { name: 'Line for your agent' })
  const selected = () => line.evaluate((el: HTMLTextAreaElement) => el.value.slice(el.selectionStart, el.selectionEnd))
  await activate(copyItem(page))
  await expect(byHand(page)).toBeInViewport({ ratio: 1 })
  await expect(line).toBeFocused()
  expect(await selected()).toBe(`Build order (nucleus://page/${pageId})`)
  await expect(message(page)).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(byHand(page)).toHaveCount(0)
  await expect(copyItem(page)).toBeFocused()

  await pressHeading(page, 0)
  await expect(line).toHaveValue(`Build order, section "Goal" (nucleus://page/${pageId}#${id})`)
  await activate(byHand(page).getByRole('button', { name: 'Close' }))
  await expect(copyHeadings(page).first()).toBeFocused()
})

test('the palette copies the open item', async ({ page }) => {
  test.skip(isPhone(page), 'the palette opens with a key')
  await allow(page)
  const { id } = await openPage(page, doc(para('One')))
  await page.keyboard.press('ControlOrMeta+k')
  await page.getByTestId('palette-input').fill('>copy')
  // First, before workspaces of other organizations with such a name.
  await expect(page.getByTestId('palette-command').first()).toHaveText('Copy for agent')
  await page.keyboard.press('Enter')
  await expect(message(page)).toContainText('Copied for your agent')
  expect(await clipboard(page)).toBe(`Build order (nucleus://page/${id})`)
  await page.goto('about:blank')
  const { id: issueId } = await openIssue(page, 'Paint', 'Text')
  await page.keyboard.press('ControlOrMeta+k')
  await page.getByTestId('palette-input').fill('>copy')
  await page.keyboard.press('Enter')
  await expect.poll(() => clipboard(page)).toBe(`COPY-1: Paint (nucleus://issue/${issueId})`)
  // Nothing is open.
  await page.goto(page.url().replace(/issue.*/, 'p/COPY'))
  await expect(page.getByTestId('issue-row')).toBeVisible()
  await page.keyboard.press('ControlOrMeta+k')
  await expect(page.getByTestId('palette-command')).not.toHaveCount(0)
  await expect(page.getByTestId('palette-command').filter({ hasText: 'New issue' })).toHaveCount(1)
  await page.getByTestId('palette-input').fill('>copy')
  await expect(page.getByTestId('palette-command').filter({ hasText: 'New issue' })).toHaveCount(0)
  await expect(page.getByTestId('palette-command').filter({ hasText: 'Copy for agent' })).toHaveCount(0)
})

test('by keyboard the headings are one Tab stop, and the arrow keys go between them', async ({ page }) => {
  test.skip(isPhone(page), 'a keyboard')
  await allow(page)
  const toggle: DocNode = { type: 'toggle', content: [{ type: 'toggleSummary', content: [text('More')] }, heading(2, 'Folded')] }
  const { id } = await openPage(page, doc(toggle, heading(2, 'One'), para('x'), heading(2, 'Two'), para('x'), heading(3, 'Three')))
  const on = (name: string) => expect(copyHeadings(page).and(page.locator(':focus'))).toHaveAccessibleDescription(name)
  await page.getByRole('button', { name: 'Toggle More' }).focus()
  await page.keyboard.press('Tab')
  await on('One')
  await expect(copyHeadings(page).and(page.locator(':focus'))).toHaveCSS('opacity', '1')
  await page.keyboard.press('ArrowDown')
  await on('Two')
  await page.keyboard.press('End')
  await on('Three')
  await page.keyboard.press('ArrowDown')
  await on('Three')
  await page.keyboard.press('ArrowUp')
  await on('Two')
  await page.keyboard.press('Enter')
  await expect(message(page)).toBeVisible()
  expect(await clipboard(page)).toContain(`Build order, section "Two" (nucleus://page/${id}#`)
  // Out of them with one Tab, and back to the same one.
  await page.keyboard.press('Tab')
  await expect(page.getByTestId('editor').locator(':focus')).toHaveCount(0)
  await page.keyboard.press('Shift+Tab')
  await on('Two')
  // An open toggle's headings take part, and a closed one never keeps the Tab stop.
  await page.getByRole('button', { name: 'Toggle More' }).press('Enter')
  await page.keyboard.press('Tab')
  await on('Two')
  await page.keyboard.press('Home')
  await on('Folded')
  await page.getByRole('button', { name: 'Toggle More' }).press('Enter')
  await expect(title(page, 'Folded')).toBeHidden()
  await expect(page.getByTestId('editor').locator('button[tabindex="0"]:visible')).toHaveAccessibleDescription('One')
  // From "On this page" the button of the chosen heading is next.
  await page.getByTestId('outline-list').getByRole('link', { name: 'Two' }).press('Enter')
  await expect(title(page, 'Two')).toBeFocused()
  await page.keyboard.press('Tab')
  await on('Two')
})

test('the button is no part of the text, which stays where it is', async ({ page }) => {
  await allow(page)
  const choose: DocNode = { type: 'taskList', attrs: { choice: 'any' }, content: [item('A'), item('B')] }
  const callout: DocNode = { type: 'callout', attrs: { type: 'NOTE' }, content: [heading(4, 'In a box')] }
  const { org, id } = await openPage(page, doc(heading(2, 'Goal'), para('One'), heading(3, 'Pick some'), choose, callout, heading(2, 'Long '.repeat(40).trim())))
  const before = (await readPage(page.request, org, id)).content
  const headings = page.getByTestId('editor').getByRole('heading')
  await expect(copyHeadings(page)).toHaveCount(4)
  await expect(headings.nth(0)).toHaveAccessibleName('Goal')
  await expect(headings.nth(1)).toHaveAccessibleName('Pick some 0 of 2 chosen')
  const places = () => page.getByTestId('editor').evaluate((el) => [...el.querySelectorAll('h2, h3, h4, p')].map((n) => { const b = n.getBoundingClientRect(); return [b.x, b.y, b.width, b.height].map(Math.round).join() }))
  const still = await places()
  for (const n of [0, 1, 2, 3]) {
    const button = copyHeadings(page).nth(n)
    if (!isPhone(page)) {
      await expect(button).toHaveCSS('opacity', '0')
      await headings.nth(n).hover({ position: { x: 4, y: 4 } })
    }
    await expect(button).toHaveCSS('opacity', '1')
    expect(await places()).toEqual(still)
    // Beside the words, level with their last line, and inside the screen.
    const ends = await headings.nth(n).evaluate((el) => {
      const r = document.createRange()
      r.selectNodeContents(el)
      const last = [...r.getClientRects()].at(-1)!
      const count = getComputedStyle(el, '::after')
      return { right: last.right + (el.hasAttribute('data-choice-count') ? parseFloat(count.width) + parseFloat(count.marginLeft) : 0), middle: last.y + last.height / 2 }
    })
    const b = await box(button)
    expect(b.x).toBeGreaterThanOrEqual(ends.right)
    expect(Math.abs(b.y + b.height / 2 - ends.middle)).toBeLessThanOrEqual(2)
    expect(b.x + b.width).toBeLessThanOrEqual(page.viewportSize()!.width)
    if (!isPhone(page)) expect(b.x).toBeLessThan(ends.right + 10)
  }
  expect(await page.locator('#content').evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)

  // Gone while writing, where the text stays too; nothing of it is saved.
  await enterEdit(page)
  await expect(copyHeadings(page)).toHaveCount(0)
  expect(await headings.nth(3).evaluate((el) => Math.round(el.getBoundingClientRect().height))).toBe(Number(still.at(-1)!.split(',')[3]))
  await activate(headings.nth(0))
  await page.keyboard.press('End')
  await page.keyboard.type('!')
  await expect.poll(async () => JSON.stringify((await readPage(page.request, org, id)).content)).toBe(JSON.stringify(before).replace('"Goal"', '"Goal!"'))
  await page.keyboard.press('Escape')
  await expect(copyHeadings(page)).toHaveCount(4)

  // Selected and copied, the text is the text.
  await page.getByTestId('editor').evaluate((el) => getSelection()!.selectAllChildren(el))
  expect(await page.evaluate(() => getSelection()!.toString())).not.toContain('agent')
  await page.keyboard.press('ControlOrMeta+c')
  const copied = await page.evaluate(async () => (await (await navigator.clipboard.read())[0].getType('text/html')).text())
  expect(copied).toContain('Goal')
  expect(copied).not.toMatch(/<button|Copy this heading/)
})

test('a button that appears under a resting pointer stands beside the words', async ({ page }) => {
  test.skip(isPhone(page), 'a mouse')
  await openPage(page, doc(heading(2, 'Goal'), para('One')))
  await enterEdit(page)
  await activate(title(page, 'Goal'))
  await page.keyboard.press('Escape')
  const button = copyHeadings(page).first()
  await expect(button).toHaveCSS('opacity', '1')
  const words = await title(page, 'Goal').evaluate((el) => {
    const r = document.createRange()
    r.selectNodeContents(el)
    return r.getBoundingClientRect().right
  })
  await expect.poll(async () => (await box(button)).x).toBeGreaterThanOrEqual(words)
})

routedTest('headings that the server refused have no button', async ({ page }) => {
  await openPage(page, doc(heading(2, 'Goal'), para('One')))
  await expect(copyHeadings(page)).toHaveCount(1)
  await page.route('**/api/v1/cmd/kb.UpdatePageContent', (route) => route.fulfill({ status: 422, json: { code: 'validation', message: 'no' } }))
  await enterEdit(page)
  await activate(title(page, 'Goal'))
  await page.keyboard.press('End')
  await page.keyboard.type(' two')
  await expect(page.getByTestId('save-status')).toHaveAttribute('data-state', 'error')
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('editor')).toHaveAttribute('contenteditable', 'false')
  await expect(copyHeadings(page)).toHaveCount(0)
})

test('a version preview and a comparison have no heading buttons', async ({ page }) => {
  const { org, id } = await openPage(page, doc(heading(2, 'Goal'), para('One')))
  await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: id })
  await cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId: id, content: doc(heading(2, 'Goals'), para('One')), baseContentRevision: 1 })
  await page.reload()
  await expect(copyHeadings(page)).toHaveCount(1)
  await activate(await itemAction(page, 'history-toggle'))
  await activate(page.getByTestId('history-row').last())
  const buttons = page.getByRole('button', { name: 'Copy this heading for an agent' })
  await expect(page.getByTestId('editor-diff').or(page.getByTestId('editor-readonly'))).toBeVisible()
  await expect(buttons).toHaveCount(0)
  await activate(page.getByRole('radio', { name: 'Preview' }))
  await expect(page.getByTestId('editor-readonly')).toBeVisible()
  await expect(buttons).toHaveCount(0)
})

test('on touch each heading shows its button, large enough and beside what can be tapped', async ({ page }) => {
  test.skip(!isPhone(page), 'the phone')
  await allow(page)
  await page.setViewportSize({ width: 320, height: 640 })
  const link = (name: string): DocNode => ({ type: 'paragraph', content: [{ type: 'text', text: `${name} `.repeat(30).trim(), marks: [{ type: 'link', attrs: { href: 'https://example.com/' } }] }] })
  await openPage(page, doc(link('before'), heading(2, 'A heading that is long enough for two lines'), link('after'), heading(3, 'Three'), link('after'), heading(4, 'Four'), link('after')), 'A page with quite a long name for a phone')
  for (const button of await copyHeadings(page).all()) {
    await button.scrollIntoViewIfNeeded()
    const b = await box(button)
    expect([b.width, b.height].map(Math.round)).toEqual([44, 44])
    expect(b.x + b.width).toBeLessThanOrEqual(320)
    // No letter of a link or of its heading under it.
    const covered = await page.getByTestId('editor').evaluate((el, r) => {
      const out: string[] = []
      for (const a of el.querySelectorAll('a, h2, h3, h4')) {
        const range = document.createRange()
        range.selectNodeContents(a)
        const line = 16
        for (const t of range.getClientRects()) {
          const middle = t.y + t.height / 2
          if (t.right > r.x + 1 && t.x < r.x + r.width && middle + line / 2 > r.y && middle - line / 2 < r.y + r.height) out.push(a.textContent!.slice(0, 20))
        }
      }
      return out
    }, b)
    expect(covered).toEqual([])
  }
  const own = await box(copyItem(page))
  expect([own.width, own.height].map(Math.round)).toEqual([44, 44])
  for (const other of [page.getByTestId('item-more'), page.getByTestId('side-panel-toggle')]) {
    const o = await box(other)
    expect(own.x + own.width <= o.x + 0.5 || own.y + own.height <= o.y).toBe(true)
    expect(o.x + o.width).toBeLessThanOrEqual(320)
  }
})

test('who may only read copies too', async ({ page, browser, baseURL }) => {
  const { org, id } = await openPage(page, doc(heading(2, 'Goal'), para('One')))
  const [username, password, userId] = [uniq('reader').replace(' ', '-'), 'reader password 1234', uuidv7()]
  await cmd(page.request, 'org.CreateUser', { userId, username, password })
  await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'org', resourceId: org.orgId, role: 'read_only' })
  const context = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] } })
  const reader = await context.newPage()
  await allow(reader)
  expect((await reader.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password } } })).ok()).toBe(true)
  await reader.goto(`/o/${org.orgId}/page/${id}`)
  await expect(copyHeadings(reader)).toHaveCount(1)
  await expect(reader.getByTestId('edit-toggle')).toHaveCount(0)
  await activate(copyItem(reader))
  await expect(message(reader)).toBeVisible()
  expect(await clipboard(reader)).toBe(`Build order (nucleus://page/${id})`)
  await context.close()
})

routedTest('a page the server doesn’t have yet offers nothing to copy', async ({ page }) => {
  test.skip(isPhone(page), 'one is enough')
  const org = await isolatedOrg(page.request, 'Copy')
  let release = () => {}
  const held = new Promise<void>((r) => (release = r))
  await page.route('**/api/v1/cmd/kb.CreatePage', async (route) => {
    await held
    await route.continue()
  })
  await page.goto(`/o/${org.orgId}/w/${org.wsId}`)
  await page.locator('#content').getByRole('button', { name: 'New page' }).click()
  await expect(page.getByTestId('editor')).toBeVisible()
  await expect(copyItem(page)).toHaveCount(0)
  release()
  await expect(copyItem(page)).toBeVisible()
})
