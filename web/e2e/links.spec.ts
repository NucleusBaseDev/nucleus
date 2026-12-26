import { activate, expect, routedTest, test, type APIRequestContext, type Page } from './test.ts'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, enterEdit, firstOrg, isolatedOrg, uniq, withIds, type Doc, type DocNode, type Org } from './kb-helpers.ts'

// Story 8 acceptance: links between pages and issues. Inline references are
// inserted with the / menu's pickers and stored as link rows inside the
// content write; pages show them on their Backlinks panel and issues on
// Linked pages; explicit links come from "Link page". Every test runs on
// desktop and phone-touch.

type Project = { id: string; keyPrefix: string; name: string; statuses: { id: string; name: string; category: string }[] }
type Issue = { id: string; key: string; title: string }

const prefix = () => 'L' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')

const createProject = (request: APIRequestContext, org: Org, name: string) =>
  cmd<Project>(request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name, keyPrefix: prefix() })

const createIssue = (request: APIRequestContext, org: Org, project: Project, title: string, description?: Doc) =>
  cmd<Issue>(request, 'issues.CreateIssue', {
    orgId: org.orgId,
    issueId: uuidv7(),
    projectId: project.id,
    title,
    ...(description ? { description: withIds(description) } : {}),
  })

const doc = (...content: DocNode[]): Doc => ({ schemaVersion: 1, content })
const para = (...content: DocNode[]): DocNode => ({ type: 'paragraph', content })
const text = (t: string): DocNode => ({ type: 'text', text: t })
const pageLink = (pageId: string, label = 'page'): DocNode => ({ type: 'pageLink', attrs: { pageId, text: label } })
const issueRef = (issueId: string, label = 'issue'): DocNode => ({ type: 'issueRef', attrs: { issueId, text: label } })

/** Resolves once the next successful write of this command comes back. */
const saved = (page: Page, name: string) => page.waitForResponse((r) => r.url().endsWith(`/api/v1/cmd/${name}`) && r.ok())

/** Edit mode, with the caret at the end of the editor's last paragraph. */
async function caretAtEnd(page: Page) {
  const editor = page.getByTestId('editor')
  await expect(editor).toBeVisible()
  if ((await editor.getAttribute('data-mode')) === 'read') await enterEdit(page)
  await editor.locator('p').last().click()
  await page.keyboard.press('End')
  return editor
}

const backlinks = (page: Page) => page.getByTestId('backlinks')

/** Runs the highlighted `/` menu item with Enter (desktop and phone-touch alike). */
async function chooseSlash(page: Page, item: RegExp) {
  await expect(page.getByTestId('slash-menu').getByRole('option', { name: item, selected: true })).toBeVisible()
  await page.keyboard.press('Enter')
}

test.describe('links and backlinks', () => {
  test('filter incoming and outgoing links independently and reset on navigation', async ({ page }) => {
    const org = await firstOrg(page.request)
    const project = await createProject(page.request, org, 'Filters')
    const target = await createPage(page.request, org, { name: uniq('Target') })
    const issue = await createIssue(page.request, org, project, 'Review', doc(para(pageLink(target))))
    const source = await createPage(page.request, org, { name: uniq('Source'), doc: doc(para(pageLink(target))) })
    await cmd(page.request, 'kb.UpdatePageContent', {
      orgId: org.orgId,
      pageId: target,
      baseContentRevision: 1,
      content: withIds(doc(para(issueRef(issue.id), text(' and '), pageLink(source)))),
    })

    await page.goto(`/o/${org.orgId}/page/${target}`)
    const panel = backlinks(page)
    const incoming = panel.getByRole('radiogroup', { name: 'Filter backlinks' })
    const outgoing = panel.getByRole('radiogroup', { name: 'Filter links out' })
    for (const group of [incoming, outgoing]) {
      await expect(group.getByRole('radio', { name: 'All 2' })).toBeChecked()
      await expect(group.getByRole('radio', { name: 'Issues 1' })).toBeVisible()
      await expect(group.getByRole('radio', { name: 'Pages 1' })).toBeVisible()
    }
    await activate(incoming.getByRole('radio', { name: 'Issues 1' }))
    await expect(panel.getByTestId('backlinks-count')).toHaveText('1')
    await expect(panel.getByTestId('backlink-issue')).toContainText(issue.key)
    await expect(panel.getByTestId('backlink-page')).toHaveCount(0)
    const out = panel.getByTestId('links-out')
    await expect(out.getByRole('link')).toHaveCount(2)
    // A missing gradient stop must not invalidate the dark card fill.
    const root = page.locator('html')
    const originalTheme = await root.getAttribute('data-theme')
    for (const theme of ['dark', 'light'] as const) {
      await root.evaluate((el, value) => el.setAttribute('data-theme', value), theme)
      for (const card of [panel.getByTestId('backlink-issue'), out.getByRole('link').first()]) {
        if (theme === 'dark') await expect(card).not.toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
        else await expect(card).toHaveCSS('background-image', /linear-gradient/)
      }
    }
    await root.evaluate((el, value) => {
      if (value === null) el.removeAttribute('data-theme')
      else el.setAttribute('data-theme', value)
    }, originalTheme)
    await activate(outgoing.getByRole('radio', { name: 'Pages 1' }))
    await expect(out.getByRole('link')).toHaveCount(1)
    await expect(panel.getByTestId('backlink-issue')).toHaveCount(1)
    await activate(out.getByRole('link'))
    await expect(page).toHaveURL(new RegExp(`/page/${source}$`))
    for (const group of [incoming, outgoing]) {
      await expect(group.getByRole('radio', { name: 'All 1' })).toBeChecked()
    }
    await activate(outgoing.getByRole('radio', { name: 'Issues 0' }))
    await expect(out.getByRole('link')).toHaveCount(0)
    await expect(panel.getByText('No matching links out.')).toBeVisible()
    await activate(outgoing.getByRole('radio', { name: 'All 1' }))
    await expect(out.getByRole('link')).toHaveCount(1)
  })

  test('a page linked from an issue description shows the issue on its Backlinks', async ({ page }) => {
    const org = await firstOrg(page.request)
    const name = uniq('Squats')
    const pageId = await createPage(page.request, org, { name })
    const p = await createProject(page.request, org, 'Life')
    const i = await createIssue(page.request, org, p, 'Leg day')

    await page.goto(`/o/${org.orgId}/issue/${i.key}`)
    await caretAtEnd(page)
    await page.keyboard.type('Do /')
    await page.keyboard.type('link to page')
    await chooseSlash(page, /Link to page/)
    const picker = page.getByTestId('page-picker')
    await expect(picker.getByRole('combobox', { name: 'Find a page' })).toBeFocused()
    await page.keyboard.type(name)
    await expect(picker.getByRole('option').first()).toContainText(name)
    const write = saved(page, 'issues.UpdateDescription')
    await page.keyboard.press('Enter')
    await expect(picker).toHaveCount(0)
    await expect(page.getByTestId('editor').getByTestId('page-chip')).toHaveText(name)
    await write

    // The issue's Linked pages shows it as an outgoing link from the description (no remove control).
    const linked = page.getByTestId('linked-page').filter({ hasText: name })
    await expect(linked).toBeVisible()
    await expect(linked.getByRole('button', { name: /Remove link/ })).toHaveCount(0)

    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    const card = backlinks(page).getByTestId('backlink-issue')
    await expect(card).toHaveCount(1)
    await expect(card).toContainText(i.key)
    await expect(card).toContainText('Leg day')
    await expect(card).toContainText('Todo')
    await expect(backlinks(page).getByTestId('backlinks-count')).toHaveText('1')

    // The card opens the issue.
    await activate(card)
    await expect(page).toHaveURL(new RegExp(`/issue/${i.key}$`))
  })

  test('page to page: B lists A on its Backlinks and A lists B under Links out', async ({ page }) => {
    const org = await firstOrg(page.request)
    const bName = uniq('Bench')
    const b = await createPage(page.request, org, { name: bName })
    const aName = uniq('Program')
    const a = await createPage(page.request, org, { name: aName })

    await page.goto(`/o/${org.orgId}/page/${a}`)
    await caretAtEnd(page)
    // `/page <name>` keeps the Link to page item and opens its picker filtered.
    await page.keyboard.type(`/page ${bName}`)
    await expect(page.getByTestId('slash-menu').getByRole('option')).toHaveText([/Link to page/])
    await chooseSlash(page, /Link to page/)
    const picker = page.getByTestId('page-picker')
    await expect(picker.getByRole('combobox')).toHaveValue(bName)
    await expect(picker.getByRole('combobox')).toBeFocused()
    await expect(picker.getByRole('option').first()).toContainText(bName)
    const write = saved(page, 'kb.UpdatePageContent')
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('editor').getByTestId('page-chip')).toHaveText(bName)
    await write
    await expect(page.getByTestId('links-out')).toContainText(bName)

    await page.goto(`/o/${org.orgId}/page/${b}`)
    await expect(backlinks(page).getByTestId('backlink-page')).toContainText(aName)
    await expect(backlinks(page).getByTestId('backlink-issue')).toHaveCount(0)
  })

  test('Link page links a page explicitly; × removes it again', async ({ page }) => {
    const org = await firstOrg(page.request)
    const name = uniq('Spec')
    const pageId = await createPage(page.request, org, { name })
    const p = await createProject(page.request, org, 'Build')
    const i = await createIssue(page.request, org, p, 'Wire the API')

    await page.goto(`/o/${org.orgId}/issue/${i.key}`)
    await activate(page.getByTestId('link-page'))
    const picker = page.getByTestId('page-picker')
    await expect(picker.getByRole('combobox')).toBeFocused()
    await page.keyboard.type(name)
    await expect(picker.getByRole('option').first()).toContainText(name)
    const write = saved(page, 'links.LinkIssuePage')
    await page.keyboard.press('Enter')
    const chip = page.getByTestId('linked-page').filter({ hasText: name })
    // Shown at once, before the server answers.
    await expect(chip).toBeVisible()
    await write

    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await expect(backlinks(page).getByTestId('backlink-issue')).toContainText(i.key)

    await page.goto(`/o/${org.orgId}/issue/${i.key}`)
    const unlink = saved(page, 'links.UnlinkIssuePage')
    await activate(page.getByTestId('linked-page').filter({ hasText: name }).getByRole('button', { name: `Remove link to ${name}` }))
    await expect(page.getByTestId('linked-page')).toHaveCount(0)
    await unlink
    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await expect(backlinks(page)).toContainText('No backlinks yet')
  })

  test('a project editor with read-only KB access cannot link or unlink pages', async ({ page, browser, baseURL }) => {
    const org = await isolatedOrg(page.request, 'Link permissions')
    const linkedName = uniq('Already linked')
    const availableName = uniq('Not linked')
    const linkedId = await createPage(page.request, org, { name: linkedName })
    await createPage(page.request, org, { name: availableName })
    const p = await createProject(page.request, org, 'Project editor')
    const issue = await createIssue(page.request, org, p, 'Review links')
    await cmd(page.request, 'links.LinkIssuePage', { orgId: org.orgId, issueId: issue.id, pageId: linkedId, linkId: uuidv7() })
    const username = uniq('editor').replace(/\s/g, '-').toLowerCase()
    const password = 'member password 1234'
    const userId = uuidv7()
    await cmd(page.request, 'org.CreateUser', { userId, username, password })
    await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'workspace', resourceId: org.wsId, role: 'read_only' })
    await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'project', resourceId: p.id, role: 'editor' })
    const context = await browser.newContext({ storageState: { cookies: [], origins: [] }, viewport: page.viewportSize() ?? undefined, baseURL })
    try {
      const other = await context.newPage()
      await other.goto('/login')
      await other.getByLabel('Username').fill(username)
      await other.getByLabel('Password', { exact: true }).fill(password)
      await other.getByRole('button', { name: 'Sign in to Nucleus' }).click()
      await expect(other).not.toHaveURL(/\/login/)
      await other.goto('/o/' + org.orgId + '/issue/' + issue.key)
      const linked = other.getByTestId('linked-page').filter({ hasText: linkedName })
      await expect(linked).toBeVisible()
      await expect(linked.getByRole('button', { name: 'Remove link to ' + linkedName })).toHaveCount(0)
      await other.getByTestId('link-page').click()
      const picker = other.getByTestId('page-picker')
      await picker.getByRole('combobox').fill(availableName)
      await expect(picker).toContainText('No pages match.')
      await expect(picker.getByRole('option')).toHaveCount(0)
    } finally {
      await context.close()
    }
  })

  routedTest('a refused explicit link is removed with the reason', async ({ page }) => {
    const org = await firstOrg(page.request)
    const name = uniq('Refused')
    await createPage(page.request, org, { name })
    const p = await createProject(page.request, org, 'Refuse')
    const i = await createIssue(page.request, org, p, 'Try it')
    await page.route('**/api/v1/cmd/links.LinkIssuePage', (route) =>
      route.fulfill({ status: 404, contentType: 'application/json', body: JSON.stringify({ code: 'not_found', message: 'page not found' }) }),
    )
    await page.goto(`/o/${org.orgId}/issue/${i.key}`)
    await activate(page.getByTestId('link-page'))
    await expect(page.getByTestId('page-picker').getByRole('combobox')).toBeFocused()
    await page.keyboard.type(name)
    await expect(page.getByTestId('page-picker').getByRole('option').first()).toContainText(name)
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('link-error')).toHaveText(`Couldn’t link ${name}. Not found or no access.`)
    await expect(page.getByTestId('linked-page')).toHaveCount(0)
  })

  test('a renamed page keeps its chips, which show the new name', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pageId = await createPage(page.request, org, { name: uniq('Squats') })
    const p = await createProject(page.request, org, 'Rename')
    const i = await createIssue(page.request, org, p, 'Workout', doc(para(text('Do '), pageLink(pageId, 'old label'))))
    const renamed = uniq('Back squats')
    await cmd(page.request, 'kb.RenamePage', { orgId: org.orgId, pageId, name: renamed })

    await page.goto(`/o/${org.orgId}/issue/${i.key}`)
    await expect(page.getByTestId('editor').getByTestId('page-chip')).toHaveText(renamed)
    await expect(page.getByTestId('linked-page')).toContainText(renamed)
    // The chip opens the page.
    await page.getByTestId('editor').getByTestId('page-chip').getByRole('link').click()
    await expect(page).toHaveURL(new RegExp(`/page/${pageId}`))
    await expect(page.getByTestId('page-title')).toHaveText(renamed)
  })

  test('a done issue: its chip turns neutral with the title struck; its backlink card keeps its place with Done', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Done')
    const pageId = await createPage(page.request, org, { name: uniq('Tracker') })
    const i = await createIssue(page.request, org, p, 'Finish it', doc(para(pageLink(pageId))))
    await cmd(page.request, 'kb.UpdatePageContent', {
      orgId: org.orgId,
      pageId,
      baseContentRevision: 1,
      content: withIds(doc(para(text('See '), issueRef(i.id, i.key)))),
    })
    await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: i.id, statusId: p.statuses.find((s) => s.category === 'done')!.id })

    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    const chip = page.getByTestId('editor').getByTestId('issue-chip')
    await expect(chip).toHaveAttribute('data-done')
    await expect(chip.getByRole('link')).toHaveAccessibleName(`${i.key} Finish it, Done`)
    expect(await chip.getByTestId('chip-title').evaluate((el) => getComputedStyle(el).textDecorationLine)).toBe('line-through')
    expect(await chip.getByTestId('chip-key').evaluate((el) => getComputedStyle(el).textDecorationLine)).toBe('none')

    const card = backlinks(page).getByTestId('backlink-issue')
    await expect(card).toHaveAttribute('data-done')
    await expect(card.getByTestId('link-pill')).toHaveText('Done')
    expect(await card.getByTestId('backlink-title').evaluate((el) => getComputedStyle(el).textDecorationLine)).toBe('line-through')
  })

  test('the issue picker lists open issues first and done ones struck last; Enter inserts the chip', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Pick')
    const word = uniq('Zebra').replace(' ', '')
    const done = await createIssue(page.request, org, p, `${word} finished`)
    const open = await createIssue(page.request, org, p, `${word} open`)
    await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: done.id, statusId: p.statuses.find((s) => s.category === 'done')!.id })
    const pageId = await createPage(page.request, org, { name: uniq('Picks') })

    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await caretAtEnd(page)
    await page.keyboard.type(`/issue ${word}`)
    await chooseSlash(page, /Link to issue/)
    const picker = page.getByTestId('issue-picker')
    await expect(picker.getByRole('combobox')).toBeFocused()
    await expect(picker.getByRole('option')).toHaveCount(2)
    await expect(picker.getByRole('option').nth(0)).toContainText(open.key)
    await expect(picker.getByRole('option').nth(1)).toContainText(done.key)
    await expect(picker.getByRole('option').nth(1)).toHaveAttribute('data-done')
    await page.keyboard.press('Enter')
    const chip = page.getByTestId('editor').getByTestId('issue-chip')
    await expect(chip).toContainText(open.key)
    await expect(chip).toContainText(`${word} open`)
  })

  test('a section link opens its page scrolled to the heading', async ({ page }) => {
    const org = await firstOrg(page.request)
    const target = uniq('Manual')
    const filler = Array.from({ length: 40 }, (_, n) => para(text(`Filler paragraph ${n + 1} with enough words to take a line.`)))
    const targetId = await createPage(page.request, org, {
      name: target,
      doc: doc(...filler, { type: 'heading', attrs: { level: 2 }, content: [text('Deep section')] }, para(text('The end.'))),
    })
    const from = await createPage(page.request, org, { name: uniq('Index') })

    await page.goto(`/o/${org.orgId}/page/${from}`)
    await caretAtEnd(page)
    await page.keyboard.type(`/page ${target}`)
    await chooseSlash(page, /Link to page/)
    const picker = page.getByTestId('page-picker')
    await expect(picker.getByRole('option').first()).toContainText(target)
    await expect(picker.getByRole('combobox')).toBeFocused()
    await page.keyboard.press('ArrowRight')
    await expect(picker.getByRole('option', { name: /Deep section/ })).toBeVisible()
    const write = saved(page, 'kb.UpdatePageContent')
    await page.keyboard.press('Enter')
    const chip = page.getByTestId('editor').getByTestId('page-chip')
    await expect(chip).toContainText(target)
    await expect(chip).toContainText('Deep section')
    await write

    await activate(chip.getByRole('link'))
    await expect(page).toHaveURL(new RegExp(`/page/${targetId}\\?heading=`))
    await expect(page.getByTestId('editor').getByRole('heading', { name: 'Deep section' })).toBeInViewport()
  })

  test('a reference to a page that does not exist shows Missing page', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pageId = await createPage(page.request, org, { name: uniq('Broken'), doc: doc(para(pageLink(uuidv7(), 'Gone'))) })
    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await expect(page.getByTestId('editor').getByTestId('page-chip')).toHaveText('Missing page')
    await expect(backlinks(page).getByTestId('links-out')).toHaveCount(0)
  })

  test('on a brand-new page the first / opens the menu', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pageId = await createPage(page.request, org, { name: uniq('Blank') })
    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await enterEdit(page)
    await page.keyboard.type('/')
    await expect(page.getByTestId('slash-menu')).toBeVisible()
  })

  test('the toolbar Issue button links the selected word to an issue', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Toolbar')
    const word = uniq('Quokka').replace(' ', '')
    const i = await createIssue(page.request, org, p, `${word} task`)
    const pageId = await createPage(page.request, org, { name: uniq('Words'), doc: doc(para(text(`fix ${word}`))) })
    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await caretAtEnd(page)
    // Selecting the word is setup for the toolbar action, so select it in
    // one browser operation instead of a keypress for every character.
    await page.getByTestId('editor').locator('p').first().evaluate((paragraph, length) => {
      const node = paragraph.firstChild!
      const range = document.createRange()
      range.setStart(node, node.textContent!.length - length)
      range.setEnd(node, node.textContent!.length)
      const selection = window.getSelection()!
      selection.removeAllRanges()
      selection.addRange(range)
    }, word.length)
    await activate(page.getByRole('toolbar', { name: 'Formatting' }).getByRole('button', { name: 'Link to issue' }))
    const picker = page.getByTestId('issue-picker')
    await expect(picker.getByRole('combobox')).toHaveValue(word)
    await expect(picker.getByRole('combobox')).toBeFocused()
    await expect(picker.getByRole('option').first()).toContainText(i.key)
    await page.keyboard.press('Enter')
    const editor = page.getByTestId('editor')
    await expect(editor.getByTestId('issue-chip')).toContainText(i.key)
    await expect(editor.locator('p').first()).not.toContainText(`fix ${word}`)
    await expect(editor.locator('p').first()).toContainText('fix')
  })

  // Firefox on Windows and Linux: End after a chip that ends its block selected
  // the chip, so the next key acted on the wrong thing.
  test('Enter on a selected chip opens its target', { tag: '@firefox' }, async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Enter')
    const i = await createIssue(page.request, org, p, 'Opened by Enter')
    const pageId = await createPage(page.request, org, { name: uniq('Chips'), doc: doc(para(text('See '), issueRef(i.id, i.key))) })
    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await expect(page.getByTestId('editor').getByTestId('issue-chip')).toContainText(i.key)
    await caretAtEnd(page)
    // ← from after the chip selects it as a node.
    await page.keyboard.press('ArrowLeft')
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(new RegExp(`/issue/${i.key}$`))
  })

  test('a second section link on the open page scrolls to its heading; a missing heading opens the page at its top', async ({ page }) => {
    const org = await firstOrg(page.request)
    const filler = (from: number) => Array.from({ length: 30 }, (_, n) => para(text(`Line ${from + n} with enough words to take a full line.`)))
    const h1 = uuidv7()
    const h2 = uuidv7()
    const pageId = await createPage(page.request, org, {
      name: uniq('Long'),
      doc: doc(
        ...filler(1),
        { type: 'heading', attrs: { id: h1, level: 2 }, content: [text('First stop')] },
        ...filler(31),
        { type: 'heading', attrs: { id: h2, level: 2 }, content: [text('Second stop')] },
        ...filler(61),
      ),
    })
    await page.goto(`/o/${org.orgId}/page/${pageId}?heading=${h1}`)
    const editor = page.getByTestId('editor')
    await expect(editor.getByRole('heading', { name: 'First stop' })).toBeInViewport()
    await page.goto(`/o/${org.orgId}/page/${pageId}?heading=${h1}`)
    // Another section of the same page, without leaving it.
    await page.evaluate((h) => {
      history.pushState({}, '', `${location.pathname}?heading=${h}`)
      dispatchEvent(new PopStateEvent('popstate'))
    }, h2)
    await expect(editor.getByRole('heading', { name: 'Second stop' })).toBeInViewport()

    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    await page.goto(`/o/${org.orgId}/page/${pageId}?heading=${uuidv7()}`)
    await expect(editor.getByText('Line 1 with')).toBeInViewport()
    expect(errors).toEqual([])
  })

  test('a section chip whose heading is gone says Missing section', async ({ page }) => {
    const org = await firstOrg(page.request)
    const target = await createPage(page.request, org, { name: uniq('Target'), doc: doc(para(text('No headings here'))) })
    const pageId = await createPage(page.request, org, {
      name: uniq('Sections'),
      doc: doc(para({ type: 'sectionLink', attrs: { pageId: target, blockId: uuidv7(), text: 'Old heading' } })),
    })
    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await expect(page.getByTestId('editor').getByTestId('page-chip')).toContainText('Missing section')
  })
})
