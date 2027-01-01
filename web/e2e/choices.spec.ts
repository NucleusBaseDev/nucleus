import type { Browser, Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, enterEdit, isolatedOrg, isPhone, itemAction, readPage, uniq, withIds, type Doc, type DocNode, type Org } from './kb-helpers.ts'
import { slash } from './editor-helpers.ts'
import { CHOICES_DOC } from './sample-doc.ts'
import { activate, expect, test } from './test.ts'

// Lists to choose from: what is chosen stays readable and is counted, a
// choose-one list is a radio group, and "I'm done choosing" marks them as final.

const BASE = 'Keep the page as it is, with the outline beside it'
const panel = (page: Page) => page.getByTestId('choices-panel')
const done = (page: Page) => page.getByRole('button', { name: 'I’m done choosing' })
const option = (page: Page, text: string) => page.getByTestId('editor').getByRole('radio', { name: new RegExp(`: ${text}$`) })
const box = (page: Page, text: string) => page.getByTestId('editor').getByRole('checkbox', { name: new RegExp(`: ${text}$`) })
const words = (page: Page, text: string) => page.getByTestId('editor').getByText(text, { exact: true })
const heading = (page: Page, name: RegExp) => page.getByTestId('editor').getByRole('heading', { name })

async function open(page: Page, doc: Doc = CHOICES_DOC) {
  const org = await isolatedOrg(page.request, 'Choices')
  const pageId = await createPage(page.request, org, { doc })
  await page.goto(`/o/${org.orgId}/page/${pageId}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  return { org, pageId }
}

/** The ticked items of a saved page, by their own text. */
async function savedChoices(page: Page, org: Org, pageId: string) {
  const { content } = await readPage(page.request, org, pageId)
  const out: string[] = []
  const walk = (nodes: DocNode[] = []) => {
    for (const n of nodes) {
      if (n.type === 'taskItem' && n.attrs?.checked) out.push(n.content![0].content![0].text!)
      walk(n.content)
    }
  }
  walk(content.content)
  return out
}

const mark = async (page: Page, org: Org, pageId: string) => ((await readPage(page.request, org, pageId)) as unknown as { choicesDone: { by: string; current: boolean } | null }).choicesDone

/** The contrast of an element's text with the colour behind it (WCAG). */
const contrast = (el: Locator) => el.evaluate((node) => {
  const rgb = (color: string) => {
    const g = document.createElement('canvas').getContext('2d')!
    g.fillStyle = color
    g.fillRect(0, 0, 1, 1)
    return [...g.getImageData(0, 0, 1, 1).data]
  }
  let behind: Element | null = node
  while (behind && rgb(getComputedStyle(behind).backgroundColor)[3] < 255) behind = behind.parentElement
  const light = (color: string) => rgb(color).slice(0, 3).map((v) => v / 255).map((v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
    .reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0)
  const [a, b] = [light(getComputedStyle(node).color), light(getComputedStyle(behind ?? document.body).backgroundColor)].sort((x, y) => y - x)
  return (a + 0.05) / (b + 0.05)
})

test('what is chosen reads like the rest, and only what is done is struck out', async ({ page }) => {
  await open(page)
  for (const colorScheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme })
    await expect(page.locator('html')).toHaveAttribute('data-theme', colorScheme)
    const rest = await words(page, 'Outline in a menu only').evaluate((el) => getComputedStyle(el).color)
    for (const text of [BASE, 'Lines stop at 75 characters', 'Wide blocks use all the room', 'Tables']) {
      await expect(words(page, text)).toHaveCSS('text-decoration-line', 'none')
      await expect(words(page, text)).toHaveCSS('color', rest)
      expect(await contrast(words(page, text)), `${text}, ${colorScheme}`).toBeGreaterThanOrEqual(4.5)
    }
    await expect(words(page, 'Draw the page')).toHaveCSS('text-decoration-line', 'line-through')
  }
})

test('the three kinds of list: one choice, any number with their counts, and things to do', async ({ page }) => {
  const { org, pageId } = await open(page)
  await expect(page.getByTestId('editor').getByRole('radiogroup', { name: 'Choose one' })).toHaveAccessibleDescription('1 chosen, pick one')
  await expect(heading(page, /^Choose the base 1 chosen, pick one$/)).toBeVisible()
  const any = heading(page, /^Choose what changes/)
  await expect(any).toHaveAccessibleName('Choose what changes 2 of 3 chosen')
  // The list in an item counts for itself.
  await expect(page.getByTestId('editor').getByRole('list', { name: 'Choose any' }).nth(1)).toHaveAttribute('data-choice-count', '1 of 2 chosen')
  await expect(heading(page, /^Then do$/)).toBeVisible()

  await activate(option(page, 'Outline above the text'))
  await expect(option(page, 'Outline above the text')).toBeChecked()
  await expect(option(page, BASE)).not.toBeChecked()

  await activate(box(page, 'Larger text on the phone'))
  await expect(any).toHaveAccessibleName('Choose what changes 3 of 3 chosen')
  await expect(page.getByTestId('announcer')).toHaveText('3 of 3 chosen')
  await activate(box(page, 'Tell the others'))
  await expect.poll(() => savedChoices(page, org, pageId)).toEqual([
    'Outline above the text', 'Lines stop at 75 characters', 'Wide blocks use all the room', 'Tables', 'Larger text on the phone', 'Draw the page', 'Tell the others',
  ])
})

test('the arrow keys move and choose in a choose-one list, which is one Tab stop', async ({ page }) => {
  test.skip(isPhone(page), 'a keyboard')
  const { org, pageId } = await open(page)
  await done(page).focus()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('button', { name: 'Copy this heading for an agent' }).first()).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(option(page, BASE)).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(option(page, 'Outline in a menu only')).toBeFocused()
  await expect(option(page, 'Outline in a menu only')).toBeChecked()
  await page.keyboard.press('ArrowUp')
  await page.keyboard.press('ArrowUp')
  await expect(option(page, 'Outline above the text')).toBeFocused()
  await expect(option(page, 'Outline above the text')).toBeChecked()
  await page.keyboard.press('Tab')
  await expect(box(page, 'Lines stop at 75 characters')).toBeFocused()
  await page.keyboard.press('Shift+Tab')
  await expect(option(page, 'Outline above the text')).toBeFocused()
  await expect.poll(async () => (await savedChoices(page, org, pageId))[0]).toBe('Outline above the text')
})

test('"I’m done choosing" marks the last tick too, and a later change shows until it is done again', async ({ page }) => {
  const { org, pageId } = await open(page)
  await expect(panel(page)).toContainText('Tells your agent that your choices are final.')
  // Not saved yet: the mark goes after that save.
  await activate(option(page, 'Outline in a menu only'))
  await activate(done(page))
  await expect(panel(page)).toContainText(/You finished choosing just now.*Your agent can see it\./)
  await expect(panel(page)).toBeFocused()
  await expect(done(page)).toHaveCount(0)
  await expect.poll(() => mark(page, org, pageId)).toMatchObject({ current: true })
  expect((await savedChoices(page, org, pageId))[0]).toBe('Outline in a menu only')

  // What is only to do is no choice.
  await activate(box(page, 'Tell the others'))
  await expect.poll(() => savedChoices(page, org, pageId)).toContain('Tell the others')
  await expect(panel(page)).toHaveAttribute('data-state', 'done')

  await activate(box(page, 'Lines stop at 75 characters'))
  await expect(panel(page)).toContainText('but a choice has changed since.')
  await expect.poll(() => mark(page, org, pageId)).toMatchObject({ current: false })
  await page.reload()
  await expect(panel(page)).toContainText('but a choice has changed since.')

  // The choices that were marked are back.
  await activate(box(page, 'Lines stop at 75 characters'))
  await expect(panel(page)).toHaveAttribute('data-state', 'done')
  await activate(box(page, 'Lines stop at 75 characters'))
  await activate(done(page))
  await expect(panel(page)).toHaveAttribute('data-state', 'done')
  await expect.poll(() => mark(page, org, pageId)).toMatchObject({ current: true })
})

test('a description has them too, and a mark made elsewhere shows at once', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Choices')
  const projectId = uuidv7()
  const issueId = uuidv7()
  await cmd(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId, workspaceId: org.wsId, name: 'Choices', keyPrefix: 'CHO' })
  await cmd(page.request, 'issues.CreateIssue', { orgId: org.orgId, projectId, issueId, title: 'Choose the page', description: withIds(CHOICES_DOC) })
  await page.goto(`/o/${org.orgId}/issue/CHO-1`)
  await activate(option(page, 'Outline above the text'))
  await activate(done(page))
  await expect(panel(page)).toContainText('Your agent can see it.')
  const read = async () => ((await (await page.request.get(`/api/v1/o/${org.orgId}/issue/CHO-1`)).json()) as { issue: { choicesDone: { current: boolean } | null } }).issue.choicesDone
  expect(await read()).toMatchObject({ current: true })

  await cmd(page.request, 'issues.SetChoicesDone', { orgId: org.orgId, issueId, done: false })
  await expect(panel(page)).toHaveAttribute('data-state', 'open')
  await cmd(page.request, 'issues.SetChoicesDone', { orgId: org.orgId, issueId, done: true })
  await expect(panel(page)).toHaveAttribute('data-state', 'done')
})

/** A page of someone who may only read the workspace. */
async function reader(browser: Browser, page: Page, org: Org, baseURL: string | undefined) {
  const user = { userId: uuidv7(), username: uniq('reader').replace(' ', '-'), password: 'member password 1234' }
  await cmd(page.request, 'org.CreateUser', user)
  await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId: user.userId, resourceKind: 'workspace', resourceId: org.wsId, role: 'read_only' })
  const context = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] }, viewport: page.viewportSize(), hasTouch: test.info().project.use.hasTouch })
  const signIn = await context.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username: user.username, password: user.password } } })
  expect(signIn.ok()).toBe(true)
  return { context, other: await context.newPage() }
}

test('who may only read sees the choices and the mark, and changes neither', async ({ page, browser, baseURL }) => {
  const { org, pageId } = await open(page)
  const { context, other } = await reader(browser, page, org, baseURL)
  try {
    await other.goto(`/o/${org.orgId}/page/${pageId}`)
    await expect(option(other, BASE)).toBeChecked()
    await expect(panel(other)).toHaveCount(0)
    await activate(done(page))
    await expect(panel(other)).toContainText(/finished choosing just now/)
    await expect(done(other)).toHaveCount(0)

    // Playwright won't press what says it is disabled without force.
    await option(other, 'Outline in a menu only').click({ force: true })
    await box(other, 'Tables').click({ force: true })
    await expect(option(other, BASE)).toBeChecked()
    await expect(option(other, 'Outline in a menu only')).not.toBeChecked()
    await expect(box(other, 'Tables')).toBeChecked()
    await expect(option(other, BASE)).toHaveAttribute('aria-disabled', 'true')
    await expect(panel(other)).not.toContainText('changed since')
  } finally {
    await context.close()
  }
})

test('choices made without a connection, and the mark after them, arrive once it is back', async ({ page, context }) => {
  const { org, pageId } = await open(page)
  await context.setOffline(true)
  await activate(option(page, 'Outline in a menu only'))
  await activate(done(page))
  await expect(panel(page)).toContainText('Your agent sees it once it is saved.')
  await activate(box(page, 'Lines stop at 75 characters'))
  await expect(panel(page)).toContainText('but a choice has changed since.')
  await context.setOffline(false)
  await expect.poll(() => savedChoices(page, org, pageId)).not.toContain('Lines stop at 75 characters')
  // The mark covers what was chosen when it was made, not the tick after it.
  await expect.poll(() => mark(page, org, pageId)).toMatchObject({ current: false })
  await activate(box(page, 'Lines stop at 75 characters'))
  await expect.poll(() => mark(page, org, pageId)).toMatchObject({ current: true })
  await expect(panel(page)).toHaveAttribute('data-state', 'done')
})

test('the / menu turns a check list into a choice list and back, and undo takes it back', async ({ page }) => {
  const todo: Doc = { schemaVersion: 1, content: [{ type: 'taskList', content: ['Tea', 'Coffee'].map((text) => ({ type: 'taskItem', attrs: { checked: true }, content: [{ type: 'paragraph', content: [{ type: 'text', text }] }] })) }] }
  await open(page, todo)
  await expect(panel(page)).toHaveCount(0)
  await enterEdit(page)
  await activate(words(page, 'Tea'))
  await page.keyboard.press('End')
  await page.keyboard.type(' ')
  await slash(page, 'choose one')
  await expect(page.getByTestId('editor').getByRole('radio', { checked: true })).toHaveCount(1)
  await expect(panel(page)).toBeVisible()
  await page.keyboard.type('/check list')
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('editor').getByRole('radio')).toHaveCount(0)
  await expect(page.getByTestId('editor').getByRole('checkbox')).toHaveCount(2)
  await expect(panel(page)).toHaveCount(0)
  await page.keyboard.press('ControlOrMeta+z')
  await expect(page.getByTestId('editor').getByRole('radio')).toHaveCount(2)
})

test('an older version shows its own choices, and a comparison strikes none out', async ({ page }) => {
  const { org, pageId } = await open(page)
  await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pageId })
  await activate(option(page, 'Outline in a menu only'))
  await expect.poll(async () => (await savedChoices(page, org, pageId))[0]).toBe('Outline in a menu only')
  await activate(await itemAction(page, 'history-toggle'))
  await activate(page.getByTestId('history-row').first())
  const preview = page.getByTestId('version-preview')
  const differences = preview.getByRole('region', { name: 'Version differences' })
  await expect(differences.getByText(BASE, { exact: true })).toHaveCSS('text-decoration-line', 'none')
  await expect(differences.locator('[data-choice-count]')).toHaveCount(0)
  await expect(panel(page)).toBeHidden()
  await activate(page.getByRole('radio', { name: 'Preview' }))
  const old = preview.getByTestId('editor-readonly')
  await expect(old.getByRole('radio', { name: `Chosen: ${BASE}` })).toBeChecked()
  await expect(old.getByRole('radio').first()).toHaveAttribute('aria-disabled', 'true')
  await expect(old.getByRole('heading', { name: 'Choose the base 1 chosen, pick one' })).toBeVisible()
})
