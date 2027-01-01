import { chromiumOnly, expect, routedTest, test, type APIRequestContext, type Page, skipIn } from './test.ts'
import type { Locator } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { closeQuickAdd, cmd, createFolder, createPage, enterEdit, firstOrg, isPhone, isolatedOrg, itemAction, openQuickAdd, openRail, readPage, row, uniq, withIds, type Doc, type DocNode, type Org } from './kb-helpers.ts'

// FEN-8 to FEN-16: the content column and panel toggles, read and edit mode,
// the AI banner, heading focus, the Knowledge tree and project dropdown,
// capped name fields, the version diff and the item meta line. Desktop and
// phone-touch; widths are measured where the desktop frame applies.

type Project = { id: string; keyPrefix: string; name: string; statuses: { id: string; name: string; category: string }[] }
type Issue = { id: string; key: string; statusId: string; contentRevision: number }

const prefix = () => 'F' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')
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
const readIssue = async (request: APIRequestContext, org: Org, key: string) =>
  (await (await request.get(`/api/v1/o/${org.orgId}/issue/${key}`)).json()).issue as { title: string; description: Doc; createdAt: string; updatedAt: string; contentRevision: number }

const doc = (...content: DocNode[]): Doc => ({ schemaVersion: 1, content })
const text = (t: string): DocNode => ({ type: 'text', text: t })
const para = (t: string): DocNode => ({ type: 'paragraph', content: [text(t)] })
const task = (t: string, checked = false): DocNode => ({ type: 'taskList', content: [{ type: 'taskItem', attrs: { checked }, content: [para(t)] }] })

async function openPage(page: Page, org: Org, pageId: string) {
  await page.goto(`/o/${org.orgId}/page/${pageId}`)
  await expect(page.getByTestId('editor')).toBeVisible()
}

async function openIssue(page: Page, org: Org, key: string) {
  await page.goto(`/o/${org.orgId}/issue/${key}`)
  await expect(page.getByTestId('editor')).toBeVisible()
}

/** Paste through the system clipboard, as a user does. */
async function paste(page: Page, value: string) {
  chromiumOnly(page, 'clipboard permissions')
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.evaluate((v) => navigator.clipboard.writeText(v), value)
  await page.keyboard.press('ControlOrMeta+v')
}

/** Every request that writes one of these items' text or name. */
function writes(page: Page) {
  const sent: string[] = []
  page.on('request', (r) => {
    const m = /\/api\/v1\/cmd\/(kb\.UpdatePageContent|kb\.RenamePage|issues\.UpdateDescription|issues\.SetTitle)$/.exec(r.url())
    if (m) sent.push(m[1])
  })
  return sent
}

const box = async (l: Locator) => (await l.boundingBox())!

/** The colours a screenshot shows at these page points on one row, as [r, g, b]. */
async function pixels(page: Page, y: number, xs: number[]) {
  const shot = (await page.screenshot({ clip: { x: 0, y: Math.floor(y), width: page.viewportSize()!.width, height: 1 } })).toString('base64')
  return page.evaluate(async ({ shot, xs, width }) => {
    const img = await createImageBitmap(new Blob([Uint8Array.from(atob(shot), (c) => c.charCodeAt(0))], { type: 'image/png' }))
    const g = new OffscreenCanvas(img.width, img.height).getContext('2d')!
    g.drawImage(img, 0, 0)
    return xs.map((x) => [...g.getImageData(Math.floor((x * img.width) / width), 0, 1, 1).data.slice(0, 3)])
  }, { shot, xs, width: page.viewportSize()!.width })
}
const near = (a: number[], b: number[]) => a.every((v, i) => Math.abs(v - b[i]) <= 3)
const editorBody = (page: Page) => page.getByTestId('editor')
const toggle = (page: Page) => page.getByTestId('edit-toggle')
/** What takes the focus when edit mode ends: Edit, or on a phone the menu it is in. */
const modeButton = (page: Page) => (isPhone(page) ? page.getByTestId('item-more') : toggle(page))

// ---- FEN-8, FEN-9: the content column and the panel toggles ------------------

/** Every named block starts and ends where the first one does; returns that column. */
async function column(blocks: Record<string, Locator>) {
  const entries = Object.entries(blocks)
  const first = await box(entries[0][1])
  for (const [name, l] of entries) {
    await expect
      .poll(async () => {
        const b = await box(l)
        return [Math.round(b.x), Math.round(b.width)]
      }, { message: name })
      .toEqual([Math.round(first.x), Math.round(first.width)])
  }
  return { x: Math.round(first.x), width: Math.round(first.width) }
}

test.describe('content column and panel toggles', () => {
  test('a page’s column is 720 beside the side panel and 960 without it, left edge fixed; a wide table uses the main width', async ({ page }) => {
    if (!isPhone(page)) await page.setViewportSize({ width: 1760, height: 900 })
    const org = await firstOrg(page.request)
    const ai = await createFolder(page.request, org, uniq('Column'))
    await cmd(page.request, 'kb.SetUserAITag', { orgId: org.orgId, itemKind: 'folder', itemId: ai })
    const cell = (type: string, t: string) => ({ type, content: [text(t)] })
    const table = (n: number) => ({ type: 'table', content: [{ type: 'tableRow', content: Array.from({ length: n }, (_, i) => cell('tableHeader', `Column ${i} long heading`)) }] })
    const pid = await createPage(page.request, org, { folderId: ai, doc: doc(para('Readable prose. '.repeat(30)), table(2), table(14)) })
    await openPage(page, org, pid)
    const blocks = {
      title: page.getByTestId('page-title'),
      meta: page.getByTestId('page-meta'),
      prose: editorBody(page).locator('> p').first(),
      'narrow table': editorBody(page).getByTestId('table-block').first(),
    }
    const side = page.getByTestId('backlinks')
    await expect(side).toBeVisible()
    await expect(editorBody(page).getByTestId('table-block')).toHaveCount(2)
    // FEN-165: the AI banner is not in the column: it spans the content box, flush with its top.
    const [banner, contentBox] = [await box(page.getByTestId('ai-banner')), await box(page.locator('#content'))]
    expect(Math.round(banner.y)).toBe(Math.round(contentBox.y))
    // Edge to edge. Where the desktop box keeps a scrollbar gutter on each side (classic scrollbars),
    // the bar ends at them and the box paints its colours under them, so no gap shows either side.
    const content = page.locator('#content')
    const gutter = isPhone(page) ? 0 : await content.evaluate((el: HTMLElement) => (el.offsetWidth - el.clientWidth) / 2)
    const [left, right] = [banner.x - contentBox.x, contentBox.x + contentBox.width - banner.x - banner.width]
    expect(Math.abs(left - gutter)).toBeLessThan(1)
    expect(Math.abs(right - gutter)).toBeLessThan(1)
    expect(Math.round(banner.height)).toBe(34)
    if (gutter >= 1) {
      const y = banner.y + 24
      const xs = [contentBox.x + gutter / 2, banner.x + 2]
      // A real scrollbar may paint over the right gutter; it shows only when the box overflows.
      if (await content.evaluate((el) => el.scrollHeight <= el.clientHeight)) xs.push(contentBox.x + contentBox.width - gutter / 2, banner.x + banner.width - 2)
      const [gutterLeft, barLeft, gutterRight, barRight] = await pixels(page, y, xs)
      expect(near(gutterLeft, barLeft), `left gutter ${gutterLeft} vs bar ${barLeft}`).toBe(true)
      if (gutterRight) expect(near(gutterRight, barRight), `right gutter ${gutterRight} vs bar ${barRight}`).toBe(true)
    }

    if (isPhone(page)) {
      const shown = await column(blocks)
      // The location starts the item bar's one line and the side-panel toggle ends it, on the column's edges.
      const [t, more, path] = [await box(page.getByTestId('side-panel-toggle')), await box(page.getByTestId('item-more')), await box(page.getByTestId('kb-path'))]
      for (const b of [more, path]) expect(Math.abs(t.y + t.height / 2 - (b.y + b.height / 2))).toBeLessThan(2)
      expect(Math.round(path.x)).toBe(shown.x)
      expect(Math.round(t.x + t.width)).toBe(shown.x + shown.width)
      await page.getByRole('button', { name: 'Hide side panel' }).click()
      await expect(page.getByTestId('page-side')).toHaveAttribute('inert', '')
      expect(await column(blocks)).toEqual(shown)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
      return
    }

    const wide = editorBody(page).getByTestId('table-block').nth(1)
    for (let round = 0; round < 2; round++) {
      const shown = await column(blocks)
      expect(shown.width).toBe(720)
      const hide = page.getByRole('button', { name: 'Hide side panel' })
      await expect(hide).toHaveAttribute('aria-expanded', 'true')
      await hide.click()
      await expect(page.getByTestId('page-side')).toHaveAttribute('inert', '')
      await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(960)
      const hidden = await column(blocks)
      expect(hidden).toEqual({ x: shown.x, width: 960 })
      // The wide table takes the main width and scrolls there.
      expect((await box(wide)).width).toBeGreaterThan(960)
      expect(await wide.getByTestId('table-scroll').evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
      const show = page.getByRole('button', { name: 'Show side panel' })
      await expect(show).toHaveAttribute('aria-expanded', 'false')
      await show.click()
      await expect(side).toBeVisible()
      await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(720)
    }
    await page.getByRole('button', { name: 'Hide navigation' }).click()
    await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(960)
    await page.getByRole('button', { name: 'Hide side panel' }).click()
    await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(960)
    await page.getByRole('button', { name: 'Show navigation' }).click()
    await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(960)
    await page.getByRole('button', { name: 'Show side panel' }).click()
    await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(720)
    // Edit mode, with focus in the body, keeps the same edges.
    await page.keyboard.press('e')
    await expect(editorBody(page)).toBeFocused()
    await page.keyboard.press('ArrowRight')
    expect((await box(editorBody(page).locator('> p').first())).x).toBeCloseTo((await box(blocks.title)).x, 0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  })

  test('an issue’s column, its preview included, is 720 or 960 with one left edge', async ({ page }) => {
    if (!isPhone(page)) await page.setViewportSize({ width: 1760, height: 900 })
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Column')
    const i = await createIssue(page.request, org, p, 'A column of one width', doc(para('Readable prose. '.repeat(30))))
    await openIssue(page, org, i.key)
    const blocks = {
      title: page.getByTestId('issue-title'),
      meta: page.getByTestId('issue-meta'),
      ...(isPhone(page) ? { key: page.getByTestId('issue-keyline') } : {}),
      prose: editorBody(page).locator('> p').first(),
      links: page.getByTestId('linked-pages'),
    }
    const attributes = page.getByTestId('issue-status')
    await expect(attributes).toBeVisible()
    if (isPhone(page)) {
      const shown = await column(blocks)
      await page.getByRole('button', { name: 'Hide side panel' }).click()
      await expect(attributes).toHaveCount(0)
      expect(await column(blocks)).toEqual(shown)
      return
    }
    for (let round = 0; round < 2; round++) {
      await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(720)
      const shown = await column(blocks)
      expect(shown.width).toBe(720)
      await page.getByRole('button', { name: 'Hide side panel' }).click()
      await expect(page.getByTestId('issue-side')).toHaveAttribute('inert', '')
      await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(960)
      expect(await column(blocks)).toEqual({ x: shown.x, width: 960 })
      await page.getByRole('button', { name: 'Show side panel' }).click()
      await expect(attributes).toBeVisible()
      await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(720)
    }
    await page.keyboard.press('[')
    await expect(page.locator('nav[data-rail]')).toHaveAttribute('inert', '')
    await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(960)
    await page.keyboard.press(']')
    await expect(page.getByTestId('issue-side')).toHaveAttribute('inert', '')
    await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(960)
    await page.keyboard.press('[')
    await expect(page.locator('nav[data-rail]')).not.toHaveAttribute('inert', '')
    await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(960)
    await page.keyboard.press(']')
    await expect.poll(async () => Math.round((await box(blocks.title)).width)).toBe(720)
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'issue', itemId: i.id })
    await (await itemAction(page, 'history-toggle')).click()
    await page.getByTestId('history-row').click()
    // A comparison takes the live title's place, in the same column.
    const compared: Record<string, Locator> = { comparison: page.getByTestId('version-preview'), title: page.getByTestId('diff-title'), links: blocks.links }
    await expect(compared.comparison).toBeVisible()
    await expect.poll(async () => Math.round((await box(compared.comparison)).width)).toBe(720)
    expect((await column(compared)).width).toBe(720)
  })

  test('on the phone Edit, Done, Back and the arrows keep finger-sized targets', async ({ page }) => {
    test.skip(!isPhone(page), 'touch targets')
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Touch')
    const issue = await createIssue(page.request, org, p, 'Big enough')
    await openIssue(page, org, issue.key)
    const buttons = [page.getByTestId('issue-back'), page.getByRole('button', { name: 'Previous issue' }), page.getByRole('button', { name: 'Next issue' }), page.getByTestId('item-more')]
    for (const b of buttons) {
      const size = await box(b)
      expect(Math.min(size.width, size.height)).toBeGreaterThanOrEqual(44)
    }
    await enterEdit(page)
    await expect(toggle(page)).toHaveAccessibleName('Done')
    expect((await box(toggle(page))).height).toBeGreaterThanOrEqual(44)
  })

  test('matching icon toggles sit equally inset in one row with the buttons, right aligned', async ({ page }) => {
    test.slow()
    test.skip(isPhone(page), 'the phone frame opens the rail from its header')
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: doc(...Array.from({ length: 60 }, (_, n) => para(`Line ${n}`))) })
    await openPage(page, org, pid)
    const rail = page.getByRole('button', { name: 'Hide navigation' })
    const main = page.locator('main')
    /** Both toggles: the same size, as far from their edge as each other (a scrollbar's room on both sides), 10px down. */
    const insets = async () => {
      const [l, r, m] = [await box(page.getByTestId('navigation-panel-toggle')), await box(page.getByTestId('top-bar-side').getByTestId('side-panel-toggle')), await box(main)]
      const gutter = await main.evaluate((el) => ((el as HTMLElement).offsetWidth - el.clientWidth) / 2)
      expect(Math.round(l.x - m.x)).toBe(Math.round(m.x + m.width - r.x - r.width))
      expect(Math.round(l.x - m.x)).toBe(Math.round(12 + gutter))
      // A scrollbar that takes room takes it on both sides, so the two stay equal.
      expect(await main.evaluate((el) => getComputedStyle(el).scrollbarGutter)).toBe('stable both-edges')
      expect([l.y, r.y].map((y) => Math.round(y - m.y))).toEqual([10, 10])
      expect([l.width, l.height, r.width, r.height].map(Math.round)).toEqual([36, 36, 36, 36])
    }
    /** Every button of the row on one line, in order, packed against the pane toggle. */
    const oneRow = async (...ids: Locator[]) => {
      const boxes = await Promise.all([...ids, page.getByTestId('top-bar-side').getByTestId('side-panel-toggle')].map(box))
      const middle = boxes.at(-1)!.y + boxes.at(-1)!.height / 2
      for (const b of boxes) expect(Math.abs(b.y + b.height / 2 - middle)).toBeLessThan(2)
      for (let n = 1; n < boxes.length; n++) expect(boxes[n].x).toBeGreaterThanOrEqual(boxes[n - 1].x + boxes[n - 1].width)
      expect(boxes.at(-1)!.x - boxes.at(-2)!.x - boxes.at(-2)!.width).toBeLessThanOrEqual(20)
    }
    await page.setViewportSize({ width: 1440, height: 800 })
    await insets()
    await oneRow(toggle(page), page.getByTestId('save-version'), page.getByTestId('history-toggle'))
    await expect(page.getByTestId('top-bar-start').getByTestId('kb-path')).toBeVisible()
    // The row stays at the top while the page scrolls, with Edit in reach.
    await main.evaluate((el) => (el.scrollTop = 600))
    await expect.poll(async () => Math.round((await box(page.getByTestId('top-bar'))).y - (await box(main)).y)).toBe(0)
    await expect(toggle(page)).toBeInViewport()
    await insets()
    const p = await createProject(page.request, org, 'Corner')
    const issue = await createIssue(page.request, org, p, 'Long issue', doc(...Array.from({ length: 60 }, (_, n) => para(`Line ${n}`))))
    await openIssue(page, org, issue.key)
    await insets()
    const buttons = [page.getByTestId('issue-back'), page.getByRole('button', { name: 'Previous issue' }), page.getByRole('button', { name: 'Next issue' }), toggle(page), page.getByTestId('history-toggle')]
    await oneRow(...buttons)
    await expect(page.getByTestId('top-bar-start').getByTestId('issue-key')).toHaveText(issue.key)
    await main.evaluate((el) => (el.scrollTop = 600))
    await insets()
    // Edit, Back and the arrows are text buttons like Save version: no box, the key cap first.
    for (const b of buttons.slice(0, 4)) {
      expect(await b.evaluate((el) => [getComputedStyle(el).borderStyle, getComputedStyle(el).backgroundColor, el.firstElementChild?.tagName])).toEqual(['none', 'rgba(0, 0, 0, 0)', 'KBD'])
    }
    await expect(page.getByTestId('issue-back')).toHaveAccessibleName('Back')
    // A narrower window shortens the position and drops the key caps, still on one line.
    await page.setViewportSize({ width: 1024, height: 700 })
    await oneRow(...buttons)
    await expect(page.getByTestId('issue-position')).toHaveText('1 / 1', { useInnerText: true })
    // Narrower still, the buttons wrap between the toggles: nothing overlaps or leaves the box.
    await page.setViewportSize({ width: 640, height: 700 })
    await insets()
    const all = await Promise.all([...buttons, page.getByTestId('save-version'), page.getByTestId('navigation-panel-toggle'), page.getByTestId('top-bar-side').getByTestId('side-panel-toggle')].map(box))
    const m = await box(main)
    for (const [i, a] of all.entries()) {
      expect(a.x).toBeGreaterThanOrEqual(m.x)
      expect(a.x + a.width).toBeLessThanOrEqual(m.x + m.width)
      for (const b of all.slice(i + 1)) {
        expect(a.x + a.width <= b.x + 0.5 || b.x + b.width <= a.x + 0.5 || a.y + a.height <= b.y + 0.5 || b.y + b.height <= a.y + 0.5).toBe(true)
      }
    }
    await page.setViewportSize({ width: 1440, height: 800 })
    await rail.click()
    await expect(page.getByRole('button', { name: 'Show navigation' })).toHaveAttribute('aria-expanded', 'false')
    await expect(page.getByRole('navigation', { name: 'Workspace' })).toBeHidden()
    await insets()
    await oneRow(...buttons)
  })
})

// ---- FEN-11: headings draw no focus box ---------------------------------------

test('opening, refreshing and stepping to an issue focuses its heading without a box', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Issue heading')
  const p = await createProject(page.request, org, 'Heading')
  const i = await createIssue(page.request, org, p, 'No box here')
  const heading = page.getByTestId('issue-title')
  const outline = () => heading.evaluate((el) => getComputedStyle(el).outlineStyle)
  await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
  // From the keyboard, where focus indicators show.
  const issueLink = page.getByRole('link', { name: new RegExp(`^${i.key} `) })
  await issueLink.focus()
  await expect(issueLink).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(heading).toBeFocused()
  expect(await outline()).toBe('none')
  await page.reload()
  await expect(heading).toBeFocused()
  expect(await outline()).toBe('none')
})

// ---- FEN-10: read and edit mode -------------------------------------------------

test.describe('read and edit mode', () => {
  test('read mode takes no typing, paste, drop or slash, and offers no editing chrome', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Read')
    const body = doc(para('Fixed words'), { type: 'codeBlock', attrs: { language: '' }, content: [text('let a = 1')] }, {
      type: 'table',
      content: [{ type: 'tableRow', content: [{ type: 'tableHeader', content: [text('H')] }] }],
    })
    const pid = await createPage(page.request, org, { doc: body })
    const issue = await createIssue(page.request, org, p, 'Fixed title', body)
    const sent = writes(page)
    for (const [open, title] of [
      [() => openPage(page, org, pid), 'page-title'],
      [() => openIssue(page, org, issue.key), 'issue-title'],
    ] as const) {
      await open()
      const editor = editorBody(page)
      await expect(editor).toHaveAttribute('contenteditable', 'false')
      await expect(page.getByTestId(title).locator('textarea')).toHaveCount(0)
      await expect(page.getByRole('textbox', { name: /Page name|Issue title/ })).toHaveCount(0)
      const before = await editor.innerText()
      const heading = await page.getByTestId(title).innerText()

      await editor.locator('p').first().click()
      // No "e", "s", "t" or "p": those keys ask for edit mode or open a picker.
      await page.keyboard.type(' woo')
      await page.keyboard.press('Enter')
      await page.keyboard.press('Backspace')
      await paste(page, 'pasted text')
      await editor.locator('p').first().evaluate((el) => {
        const dt = new DataTransfer()
        dt.setData('text/plain', 'dropped text')
        const at = el.getBoundingClientRect()
        for (const type of ['dragenter', 'dragover', 'drop']) el.dispatchEvent(new DragEvent(type, { dataTransfer: dt, bubbles: true, cancelable: true, clientX: at.x + 5, clientY: at.y + 5 }))
        el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }))
      })
      await page.keyboard.type(' /')
      // A dragged file is refused rather than opened over the app.
      expect(
        await editor.locator('p').first().evaluate((el) => {
          const dt = new DataTransfer()
          dt.items.add(new File(['x'], 'x.txt', { type: 'text/plain' }))
          return ['dragover', 'drop'].map((type) => !el.dispatchEvent(new DragEvent(type, { dataTransfer: dt, bubbles: true, cancelable: true })))
        }),
      ).toEqual([true, true])
      await editor.locator('p').first().selectText()
      await expect(page.getByTestId('slash-menu')).toHaveCount(0)
      await expect(page.getByTestId('toolbar')).toHaveCount(0)
      await expect(editor.getByTestId('block-handle')).toHaveCount(0)
      await expect(editor.getByRole('combobox')).toHaveCount(0)
      await editor.locator('th').click()
      await expect(page.getByRole('button', { name: /(Row|Column) \d+ actions/ })).toHaveCount(0)
      expect(await editor.innerText()).toBe(before)
      expect(await page.getByTestId(title).innerText()).toBe(heading)
    }
    // Longer than the autosave delay.
    await page.waitForTimeout(900)
    expect(sent).toEqual([])
  })

  routedTest('read mode keeps links, chips, toggles, copy, status and ⌘S working', async ({ page, context }) => {
    chromiumOnly(page, 'clipboard permissions')
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await context.route('https://example.com/**', (r) => r.fulfill({ contentType: 'text/html', body: '<p>elsewhere</p>' }))
    const org = await firstOrg(page.request)
    const targetName = uniq('Target')
    const target = await createPage(page.request, org, { name: targetName })
    const p = await createProject(page.request, org, 'Works')
    const issue = await createIssue(
      page.request,
      org,
      p,
      'Things still work',
      doc(
        { type: 'paragraph', content: [{ type: 'text', text: 'outside', marks: [{ type: 'link', attrs: { href: 'https://example.com/a', title: '' } }] }] },
        { type: 'paragraph', content: [{ type: 'pageLink', attrs: { pageId: target, text: targetName } }] },
        { type: 'toggle', content: [{ type: 'toggleSummary', content: [text('More')] }, para('hidden body')] },
        { type: 'codeBlock', attrs: { language: 'go' }, content: [text('x := 1')] },
      ),
    )
    await openIssue(page, org, issue.key)
    const editor = editorBody(page)

    const popup = context.waitForEvent('page')
    await editor.getByRole('link', { name: 'outside' }).click()
    await (await popup).close()
    await expect(page).toHaveURL(new RegExp(`/issue/${issue.key}$`))

    await page.getByRole('button', { name: 'Toggle More' }).click()
    await expect(editor.getByText('hidden body')).toBeVisible()
    await editor.getByRole('button', { name: 'Copy' }).click()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('x := 1')

    await page.getByTestId('issue-status').click()
    await page.getByRole('menuitemradio', { name: 'In progress' }).click()
    await expect(page.getByTestId('issue-status')).toHaveAccessibleName('Status: In progress, change status')

    await page.keyboard.press('ControlOrMeta+s')
    await expect(page.getByTestId('save-status')).toHaveText('Version 1 saved')

    // A chip is a tab stop in read-only text, and Enter opens it.
    const chip = editor.getByTestId('page-chip').getByRole('link')
    await expect(chip).toHaveAttribute('tabindex', '0')
    await chip.focus()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(new RegExp(`/page/${target}`))
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'read')
  })

  test('in a narrow window the side panel moves below an item’s content, which stays readable', async ({ page }) => {
    test.skip(isPhone(page), 'the phone layout is always one column')
    await page.setViewportSize({ width: 900, height: 700 })
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Narrow')
    const issue = await createIssue(page.request, org, p, 'Read in a narrow window', doc(para('Readable prose. '.repeat(20))))
    const pid = await createPage(page.request, org, { doc: doc(para('Readable prose. '.repeat(20))) })
    for (const [open, panel] of [
      [() => openIssue(page, org, issue.key), page.getByTestId('issue-status')],
      [() => openPage(page, org, pid), page.getByTestId('backlinks')],
    ] as const) {
      await open()
      const body = await box(editorBody(page).locator('> p').first())
      expect(body.width).toBeGreaterThan(400)
      expect((await box(panel)).y).toBeGreaterThan(body.y + body.height)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    }
  })

  test('History asked for while the side panel is hidden shows the panel', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Panel')
    const issue = await createIssue(page.request, org, p, 'History behind the panel')
    const pid = await createPage(page.request, org)
    for (const open of [() => openPage(page, org, pid), () => openIssue(page, org, issue.key)]) {
      await open()
      await (await itemAction(page, 'history-toggle')).click()
      await expect(page.getByTestId('history-panel')).toBeVisible()
      await page.getByRole('button', { name: 'Hide side panel' }).click()
      const history = await itemAction(page, 'history-toggle')
      await expect(history).toHaveAttribute(isPhone(page) ? 'aria-checked' : 'aria-pressed', 'false')
      await history.click()
      await expect(page.getByTestId('history-panel')).toBeVisible()
      await expect(page.getByRole('button', { name: 'Hide side panel' })).toBeVisible()
    }
  })

  // Firefox: a click just below the last paragraph left the caret between blocks,
  // so the next key started a new paragraph.
  test('E edits; Esc closes a menu first, then saves title and body; another Esc goes back', { tag: '@firefox' }, async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Round')
    const issue = await createIssue(page.request, org, p, 'Before', doc(para('body')))
    await openIssue(page, org, issue.key)
    const editor = editorBody(page)
    if (!isPhone(page)) await expect(toggle(page)).toHaveAttribute('aria-keyshortcuts', 'E')

    await page.keyboard.press('e')
    await expect(editor).toBeFocused()
    await expect(editor).toHaveAttribute('contenteditable', 'true')
    await expect(toggle(page)).toHaveAccessibleName('Done')
    await expect(editor).toHaveText('body')
    await page.getByRole('textbox', { name: 'Issue title' }).fill('After')
    await editor.click()
    await page.keyboard.press('ControlOrMeta+End')
    await page.keyboard.type(' edited /')
    await expect(page.getByTestId('slash-menu')).toBeVisible()

    await page.keyboard.press('Escape')
    await expect(page.getByTestId('slash-menu')).toHaveCount(0)
    await expect(editor).toHaveAttribute('data-mode', 'edit')

    // A menu outside the text closes by itself too.
    await page.getByTestId('issue-status').click()
    await expect(page.getByTestId('status-menu')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('status-menu')).toHaveCount(0)
    await expect(editor).toHaveAttribute('data-mode', 'edit')

    await editor.click()
    await page.keyboard.press('ControlOrMeta+End')
    await page.keyboard.type('!')
    await page.keyboard.press('Escape')
    await expect(editor).toHaveAttribute('data-mode', 'read')
    await expect(modeButton(page)).toBeFocused()
    await expect(modeButton(page)).toHaveAccessibleName(isPhone(page) ? 'More actions' : 'Edit')
    await expect(page.getByTestId('issue-title')).toHaveText('After')
    await expect.poll(async () => (await readIssue(page.request, org, issue.key)).title).toBe('After')
    await expect.poll(async () => JSON.stringify((await readIssue(page.request, org, issue.key)).description)).toContain('body edited /!')

    await page.reload()
    await expect(editor).toContainText('body edited /!')
    await expect(editor).toHaveAttribute('data-mode', 'read')
    await expect(page.getByTestId('issue-title')).toHaveText('After')

    await page.keyboard.press('Escape')
    await expect(page).toHaveURL(new RegExp(`/p/${p.keyPrefix}$`))
  })

  test('Esc steps out of the title, a toolbar and a plain selection', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: doc(para('select me')) })
    await openPage(page, org, pid)
    const editor = editorBody(page)
    await enterEdit(page)
    const name = uniq('Escaped')
    await page.getByRole('textbox', { name: 'Page name' }).fill(name)
    await page.keyboard.press('Escape')
    await expect(modeButton(page)).toBeFocused()
    await expect(page.getByTestId('page-title')).toHaveText(name)
    await expect.poll(async () => (await readPage(page.request, org, pid)).name).toBe(name)

    await enterEdit(page)
    await editor.locator('p').click()
    await page.keyboard.press('End')
    for (let n = 0; n < 2; n++) await page.keyboard.press('Shift+ArrowLeft')
    await expect.poll(() => page.evaluate(() => String(getSelection()))).toBe('me')
    await expect(page.getByTestId('toolbar')).toBeVisible()
    // A person's pace: the editor has read the selection before Esc arrives.
    await page.waitForTimeout(100)
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('toolbar')).toHaveCount(0)
    await expect(editor).toHaveAttribute('data-mode', 'edit')
    await page.keyboard.press('Escape')
    await expect(editor).toHaveAttribute('data-mode', 'read')
    await expect(modeButton(page)).toBeFocused()
    // Esc on a page goes nowhere further.
    await page.keyboard.press('Escape')
    await expect(page).toHaveURL(new RegExp(`/page/${pid}$`))
  })

  test('Done saves; Enter on the button adds nothing; an invalid title shows its error and keeps the old one', async ({ page }) => {
    skipIn(page, 'firefox', 'text typed after ControlOrMeta+End lands in a new paragraph in Firefox (open engine difference)')
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Done')
    const issue = await createIssue(page.request, org, p, 'Keep me', doc(para('body')))
    await openIssue(page, org, issue.key)
    const editor = editorBody(page)
    await modeButton(page).focus()
    await page.keyboard.press('Enter')
    if (isPhone(page)) {
      // The menu opens on its first entry, Edit.
      await expect(toggle(page)).toBeFocused()
      await page.keyboard.press('Enter')
    }
    await expect(editor).toBeFocused()
    await expect(editor.locator('p')).toHaveCount(1)
    await page.getByRole('textbox', { name: 'Issue title' }).fill('   ')
    await editor.click()
    await expect(page.getByTestId('title-error')).toHaveText('Give it a title.')
    await page.getByRole('textbox', { name: 'Issue title' }).fill('')
    await page.keyboard.type('')
    await editor.click()
    await page.keyboard.press('ControlOrMeta+End')
    await page.keyboard.type(' more')
    await toggle(page).click()
    await expect(editor).toHaveAttribute('data-mode', 'read')
    await expect(page.getByTestId('title-error')).toHaveText('Give it a title.')
    await expect(page.getByTestId('issue-title')).toHaveText('Keep me')
    await expect.poll(async () => JSON.stringify((await readIssue(page.request, org, issue.key)).description)).toContain('body more')
    expect((await readIssue(page.request, org, issue.key)).title).toBe('Keep me')
  })

  test('⌘S saves the title being typed; J opens the next issue read-only with nothing lost', async ({ page }) => {
    test.slow()
    test.skip(isPhone(page), 'keyboard shortcuts')
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Next')
    const older = await createIssue(page.request, org, p, 'Older one')
    const newer = await createIssue(page.request, org, p, 'Newer one')
    await openIssue(page, org, newer.key)
    await page.keyboard.press('e')
    await page.getByRole('textbox', { name: 'Issue title' }).fill('Renamed by save')
    await page.keyboard.press('ControlOrMeta+s')
    await expect(page.getByTestId('save-status')).toHaveText('Version 1 saved')
    await expect(page.getByRole('textbox', { name: 'Issue title' })).toBeFocused()
    expect((await readIssue(page.request, org, newer.key)).title).toBe('Renamed by save')
    await editorBody(page).click()
    await page.keyboard.type('typed then stepped away')
    await page.getByRole('button', { name: 'Next issue' }).click()
    await expect(page).toHaveURL(new RegExp(`/issue/${older.key}$`))
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'read')
    await expect.poll(async () => JSON.stringify((await readIssue(page.request, org, newer.key)).description)).toContain('typed then stepped away')
    await page.keyboard.press('k')
    await expect(editorBody(page)).toContainText('typed then stepped away')
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'read')
  })

  test('a title typed but not left survives a reload', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    await openPage(page, org, pid)
    await enterEdit(page)
    const name = uniq('Reloaded')
    await page.getByRole('textbox', { name: 'Page name' }).fill(name)
    await page.reload()
    await expect(page.getByTestId('page-title')).toHaveText(name)
    await expect.poll(async () => (await readPage(page.request, org, pid)).name).toBe(name)
  })

  test('E types normally in an input, the editor and a menu', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Typing')
    const issue = await createIssue(page.request, org, p, 'Letters')
    await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
    await (await openQuickAdd(page)).click()
    await expect(page.getByTestId('quick-add')).toBeFocused()
    await page.keyboard.type('eee')
    await expect(page.getByTestId('quick-add')).toHaveValue('eee')

    await openIssue(page, org, issue.key)
    // A menu is open: E belongs to it.
    await page.getByTestId('issue-status').click()
    await expect(page.getByTestId('status-menu')).toBeVisible()
    await page.keyboard.press('e')
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'read')
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('status-menu')).toBeHidden()

    // The link picker's field.
    await page.getByTestId('link-page').click()
    await expect(page.getByRole('combobox', { name: 'Find a page' })).toBeFocused()
    await page.keyboard.type('e')
    await expect(page.getByRole('combobox', { name: 'Find a page' })).toHaveValue('e')
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'read')
    await page.keyboard.press('Escape')
    await expect(page.getByRole('combobox', { name: 'Find a page' })).toBeHidden()

    await enterEdit(page)
    await page.keyboard.type('e e')
    await page.getByRole('textbox', { name: 'Issue title' }).fill('')
    await page.getByRole('textbox', { name: 'Issue title' }).pressSequentially('eel')
    await expect(page.getByRole('textbox', { name: 'Issue title' })).toHaveValue('eel')
    await expect(editorBody(page)).toHaveText('e e')
  })

  test('a page just created opens in edit mode with its name selected; it reopens read-only', async ({ page }) => {
    const org = await firstOrg(page.request)
    const other = await createPage(page.request, org)
    await openPage(page, org, other)
    const rail = await openRail(page)
    await rail.getByRole('button', { name: 'New in Knowledge' }).click()
    await page.getByRole('menuitem', { name: 'New page' }).click()
    const title = page.getByRole('textbox', { name: 'Page name' })
    await expect(title).toBeFocused()
    // Selected whole, a name the server has just numbered included.
    await expect.poll(() => title.evaluate((el: HTMLTextAreaElement) => el.selectionStart === 0 && el.selectionEnd === el.value.length && el.value.length > 0)).toBe(true)
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'edit')
    const name = uniq('Fresh')
    await page.keyboard.type(name)
    await page.keyboard.press('Enter')
    await expect(editorBody(page)).toBeFocused()
    await page.keyboard.type('first words')
    await toggle(page).click()
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'read')
    const url = page.url()
    await page.reload()
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'read')
    await expect(page.getByTestId('page-title')).toHaveText(name)
    await page.goto(`/o/${org.orgId}/page/${other}`)
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'read')
    await page.goto(url)
    await expect(editorBody(page)).toContainText('first words')
  })

  routedTest('a new page whose name the server numbers keeps that name selected', async ({ page }) => {
    const org = await firstOrg(page.request)
    const other = await createPage(page.request, org)
    await openPage(page, org, other)
    const rail = await openRail(page)
    // Whatever name this tab picks is taken just before its create arrives, and the
    // refusal comes once the field holds that name.
    let picked = ''
    await page.route('**/api/v1/cmd/kb.CreatePage', async (route) => {
      if (!picked) {
        picked = (route.request().postDataJSON() as { payload: { name: string } }).payload.name
        await createPage(page.request, org, { name: picked }).catch(() => undefined)
        await new Promise((r) => setTimeout(r, 500))
      }
      await route.continue()
    })
    await rail.getByRole('button', { name: 'New in Knowledge' }).click()
    await page.getByRole('menuitem', { name: 'New page' }).click()
    const title = page.getByRole('textbox', { name: 'Page name' })
    await expect(title).toBeFocused()
    await expect.poll(() => picked).not.toBe('')
    await expect(title).not.toHaveValue(picked)
    await expect.poll(() => title.evaluate((el: HTMLTextAreaElement) => el.selectionStart === 0 && el.selectionEnd === el.value.length)).toBe(true)
    const name = uniq('Numbered')
    await page.keyboard.type(name)
    await expect(title).toHaveValue(name)
  })

  test('task check boxes tick in read mode, by pointer and keyboard, and are saved', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Ticks')
    const body = doc(task('first'), task('second'))
    const pid = await createPage(page.request, org, { doc: body })
    const issue = await createIssue(page.request, org, p, 'Tick these', body)
    const stored = async () => JSON.stringify((await readPage(page.request, org, pid)).content)
    for (const [open, read] of [
      [() => openPage(page, org, pid), stored],
      [() => openIssue(page, org, issue.key), async () => JSON.stringify((await readIssue(page.request, org, issue.key)).description)],
    ] as const) {
      await open()
      const first = page.getByRole('checkbox', { name: /first/ })
      const second = page.getByRole('checkbox', { name: /second/ })
      await expect(first).toBeEnabled()
      await first.click()
      await expect(first).toBeChecked()
      await second.focus()
      await page.keyboard.press('Space')
      await expect(second).toBeChecked()
      await expect(second).toBeFocused()
      await expect(editorBody(page)).toHaveAttribute('data-mode', 'read')
      await expect.poll(async () => (await read()).match(/"checked":true/g)?.length ?? 0).toBe(2)
      await page.reload()
      await expect(first).toBeChecked()
      await expect(second).toBeChecked()
    }
    // E works from a check box (it takes no text); Esc leaves it before going back.
    await page.getByRole('checkbox', { name: /first/ }).focus()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('checkbox', { name: /first/ })).not.toBeFocused()
    await expect(page).toHaveURL(new RegExp(`/issue/${issue.key}$`))
    await page.getByRole('checkbox', { name: /first/ }).focus()
    await page.keyboard.press('e')
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'edit')
  })

  test('a choose-one list keeps one choice in read mode, and its kind through an edit', async ({ page }) => {
    const org = await firstOrg(page.request)
    const colors: DocNode = { type: 'taskList', attrs: { choice: 'one' }, content: [...task('red', true).content!, ...task('blue').content!] }
    const pid = await createPage(page.request, org, { doc: doc(para('Pick a color'), colors) })
    const saved = async () => {
      const list = (await readPage(page.request, org, pid)).content.content.find((n) => n.type === 'taskList')!
      return { choice: list.attrs!.choice, ticks: list.content!.map((i) => i.attrs!.checked) }
    }
    await openPage(page, org, pid)
    const red = page.getByRole('checkbox', { name: /red/ })
    const blue = page.getByRole('checkbox', { name: /blue/ })
    await blue.click()
    await expect(red).not.toBeChecked()
    await expect.poll(saved).toEqual({ choice: 'one', ticks: [false, true] })
    await red.focus()
    await page.keyboard.press('Space')
    await expect(blue).not.toBeChecked()
    await expect.poll(saved).toEqual({ choice: 'one', ticks: [true, false] })
    await page.keyboard.press('e')
    await expect(editorBody(page)).toHaveAttribute('data-mode', 'edit')
    await page.getByText('Pick a color').click()
    await page.keyboard.type('!')
    await expect.poll(async () => JSON.stringify((await readPage(page.request, org, pid)).content)).toContain('!')
    expect(await saved()).toEqual({ choice: 'one', ticks: [true, false] })
  })

  routedTest('check boxes are locked in a version preview and during a restore', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: doc(task('locked')) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await openPage(page, org, pid)
    await (await itemAction(page, 'history-toggle')).click()
    await page.getByTestId('history-row').click()
    await page.getByRole('radio', { name: 'Preview' }).click()
    const preview = page.getByTestId('editor-readonly').getByRole('checkbox')
    await expect(preview).toBeDisabled()
    await preview.click({ force: true })
    await expect(preview).not.toBeChecked()
    await preview.focus()
    await page.keyboard.press('Space')
    await expect(preview).not.toBeChecked()

    let release!: () => void
    const held = new Promise<void>((r) => (release = r))
    await page.route('**/api/v1/cmd/history.RestoreVersion', async (route) => {
      await held
      await route.continue()
    })
    await page.getByTestId('preview-back').click()
    const live = editorBody(page).getByRole('checkbox')
    await expect(live).toBeEnabled()
    await page.getByTestId('history-row').click()
    await page.getByTestId('preview-restore').click()
    await page.getByTestId('preview-back').click()
    await expect(live).toBeDisabled()
    await live.click({ force: true })
    await expect(live).not.toBeChecked()
    release()
    await expect(page.getByTestId('restore-note')).toBeVisible()
    await expect(live).toBeEnabled()
  })

  test('check boxes lock while a stale notice pauses saving', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Stale')
    const pid = await createPage(page.request, org, { doc: doc(task('mine')) })
    const issue = await createIssue(page.request, org, p, 'Stale ticks', doc(task('mine')))
    for (const [open, change] of [
      [
        () => openPage(page, org, pid),
        async () => cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId: pid, baseContentRevision: (await readPage(page.request, org, pid)).contentRevision, content: withIds(doc(task('theirs'))) }),
      ],
      [
        () => openIssue(page, org, issue.key),
        async () => cmd(page.request, 'issues.UpdateDescription', { orgId: org.orgId, issueId: issue.id, baseContentRevision: issue.contentRevision, content: withIds(doc(task('theirs'))) }),
      ],
    ] as const) {
      await open()
      const box = editorBody(page).getByRole('checkbox')
      await change()
      await expect(page.getByTestId('stale-notice')).toBeVisible({ timeout: 10_000 })
      await expect(box).toBeDisabled()
      const checked = await box.isChecked()
      await box.click({ force: true })
      await box.focus()
      await page.keyboard.press('Space')
      expect(await box.isChecked()).toBe(checked)
      // Locked in edit mode too.
      await (await itemAction(page, 'edit-toggle')).click()
      await expect(box).toBeDisabled()
      await page.getByTestId('stale-notice').getByRole('button', { name: 'Reload' }).click()
      await expect(editorBody(page)).toContainText('theirs')
      await expect(editorBody(page).getByRole('checkbox')).toBeEnabled()
    }
  })

  test('an issue reopened after a change elsewhere shows it, and a tick keeps it', async ({ page }) => {
    // Exercise the stale by-key read independently of live event delivery.
    // The live-update tests cover changes arriving while an editor is open.
    await page.addInitScript(() => Object.defineProperty(globalThis, 'EventSource', { value: undefined }))
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Reopen')
    const issue = await createIssue(page.request, org, p, 'Reopened later', doc(task('mine')))
    // Past the by-key read's freshness without waiting for it.
    await page.clock.install()
    await openIssue(page, org, issue.key)
    await page.getByTestId('issue-back').click()
    const link = page.getByTestId('issue-row').filter({ hasText: 'Reopened later' }).getByRole('link')
    await expect(link).toBeVisible()
    await cmd(page.request, 'issues.UpdateDescription', {
      orgId: org.orgId,
      issueId: issue.id,
      baseContentRevision: issue.contentRevision,
      content: withIds(doc(para('added elsewhere'), task('mine'))),
    })
    await page.clock.fastForward(31_000)
    const refreshed = page.waitForResponse((r) => r.url().endsWith(`/api/v1/o/${org.orgId}/issue/${issue.key}`) && r.ok())
    await link.click()
    await refreshed
    await expect(editorBody(page)).toContainText('added elsewhere')
    await editorBody(page).getByRole('checkbox').click()
    await expect.poll(async () => JSON.stringify((await readIssue(page.request, org, issue.key)).description)).toContain('"checked":true')
    expect(JSON.stringify((await readIssue(page.request, org, issue.key)).description)).toContain('added elsewhere')
    await expect(page.getByTestId('stale-notice')).toHaveCount(0)
  })

  routedTest('a page reopened from cache shows a change made elsewhere, and in edit mode keeps unsent text', async ({ page }) => {
    // Without live events: only the reopen can bring the change.
    await page.addInitScript(() => Object.defineProperty(globalThis, 'EventSource', { value: undefined }))
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: doc(para('mine')) })
    const away = await createPage(page.request, org)
    const change = async (text: string) => cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId: pid, baseContentRevision: (await readPage(page.request, org, pid)).contentRevision, content: withIds(doc(para(text))) })
    // Client-side navigation keeps the cache; page.goto would drop it.
    const visit = (id: string) => page.evaluate((path) => { history.pushState({}, '', path); dispatchEvent(new PopStateEvent('popstate')) }, `/o/${org.orgId}/page/${id}`)

    await openPage(page, org, pid)
    await visit(away)
    await expect(editorBody(page)).not.toContainText('mine')
    await change('added elsewhere')
    await visit(pid)
    await expect(editorBody(page)).toContainText('added elsewhere')
    await expect(page.getByTestId('stale-notice')).toHaveCount(0)

    // Typing before the reopened page's read answers: refused, nothing lost.
    await visit(away)
    await expect(editorBody(page)).not.toContainText('added elsewhere')
    await change('theirs')
    let release!: () => void
    const held = new Promise<void>((r) => (release = r))
    await page.route(`**/pages/${pid}`, async (route) => {
      await held
      await route.continue()
    })
    await visit(pid)
    await enterEdit(page)
    await page.keyboard.type('typed here ')
    release()
    await expect(page.getByTestId('stale-notice')).toBeVisible({ timeout: 10_000 })
    await expect(editorBody(page)).toContainText('typed here')
    const stored = JSON.stringify((await readPage(page.request, org, pid)).content)
    expect(stored).toContain('theirs')
    expect(stored).not.toContain('typed here')
  })

  test('the AI banner shows on an AI page, inherited included, in both modes, and nowhere else', async ({ page }) => {
    const org = await firstOrg(page.request)
    const ai = await createFolder(page.request, org, uniq('Agents'))
    const inner = await createFolder(page.request, org, uniq('Inner'), ai)
    await cmd(page.request, 'kb.SetUserAITag', { orgId: org.orgId, itemKind: 'folder', itemId: ai })
    const inherited = await createPage(page.request, org, { folderId: inner })
    const own = await createPage(page.request, org)
    await cmd(page.request, 'kb.SetUserAITag', { orgId: org.orgId, itemKind: 'page', itemId: own })
    const untagged = await createPage(page.request, org)
    const nonAi = await createPage(page.request, org)
    await cmd(page.request, 'kb.SetNonAITag', { orgId: org.orgId, itemKind: 'page', itemId: nonAi })
    const banner = page.getByTestId('ai-banner')
    for (const pid of [inherited, own]) {
      await openPage(page, org, pid)
      await expect(banner).toHaveText('Only AI is expected to change this page.')
      await enterEdit(page)
      await expect(banner).toBeVisible()
      await page.keyboard.type('still editable')
      await expect.poll(async () => JSON.stringify((await readPage(page.request, org, pid)).content)).toContain('still editable')
    }
    for (const pid of [untagged, nonAi]) {
      await openPage(page, org, pid)
      await expect(page.getByTestId('page-meta')).toBeVisible()
      await expect(banner).toHaveCount(0)
      await enterEdit(page)
      await expect(banner).toHaveCount(0)
    }
  })
})

// ---- FEN-12, FEN-13, FEN-163: the Knowledge tree and the project dropdown ------

test('three levels of the Knowledge tree each align on their own column, root glyphs one step in from the header', async ({ page }) => {
  const org = await firstOrg(page.request)
  const names = { f1: uniq('L1'), f2: uniq('L2'), f3: uniq('L3'), p1: uniq('P1'), p2: uniq('P2'), p3: uniq('P3') }
  const f1 = await createFolder(page.request, org, names.f1)
  const f2 = await createFolder(page.request, org, names.f2, f1)
  const f3 = await createFolder(page.request, org, names.f3, f2)
  // p1 sits at the root beside f1; p2 beside f2; p3 beside f3.
  await createPage(page.request, org, { name: names.p1 })
  await createPage(page.request, org, { folderId: f1, name: names.p2 })
  const deepest = await createPage(page.request, org, { folderId: f2, name: names.p3 })
  await createPage(page.request, org, { folderId: f3, name: uniq('P4') })
  await openPage(page, org, deepest)
  const rail = await openRail(page)
  await expect(row(page, names.f3)).toBeVisible()
  const at = async (name: string, part: string) => Math.round((await box(row(page, name).getByTestId(part).first())).x)
  const header = Math.round((await box(page.getByRole('region', { name: 'Knowledge', exact: true }).getByRole('button', { name: /^Knowledge — / }).locator('svg'))).x)
  // FEN-163: the section's left edge lines up with the nav items' icons above it.
  expect(header, 'Knowledge chevron on the nav icon column').toBe(Math.round((await box(rail.locator('[data-nav-item] > svg').first())).x))
  const levels = [
    [names.f1, names.p1],
    [names.f2, names.p2],
    [names.f3, names.p3],
  ]
  for (const [depth, [folder, leaf]] of levels.entries()) {
    // As in the mockups: a root folder's chevron sits on the header's chevron.
    const step = header + 16 * depth
    expect(await at(folder, 'tree-chevron'), `chevron column, level ${depth + 1}`).toBe(step)
    expect(await at(leaf, 'tree-chevron'), `page chevron column, level ${depth + 1}`).toBe(step)
    expect(await at(leaf, 'tree-icon'), `glyph column, level ${depth + 1}`).toBe(await at(folder, 'tree-icon'))
  }
})

// ---- FEN-167: the rail logo opens Today ----------------------------------------

test('the rail logo is a link named Today that opens Today of the workspace', async ({ page }) => {
  const org = await firstOrg(page.request)
  const pageId = await createPage(page.request, org, { name: uniq('Logo') })
  await openPage(page, org, pageId)
  const rail = await openRail(page)
  const logo = rail.getByTestId('rail-logo')
  await expect(logo).toHaveRole('link')
  await expect(logo).toHaveAccessibleName('Today')
  await expect(logo).toHaveAttribute('href', `/o/${org.orgId}/w/${org.wsId}/today`)
  // The lockup inside it is unchanged: one vector named Nucleus.
  await expect(logo.getByRole('img', { name: 'Nucleus' })).toHaveCount(1)
  await logo.focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/o/${org.orgId}/w/${org.wsId}/today$`))
  await expect(page.getByRole('heading', { name: 'Today', exact: true })).toBeVisible()
})

test('rail Projects rows are 32px, 2px apart (FEN-176)', async ({ page }) => {
  const org = await firstOrg(page.request)
  await createProject(page.request, org, 'Gap one')
  await createProject(page.request, org, 'Gap two')
  await page.goto(`/o/${org.orgId}`)
  const rail = await openRail(page)
  const rows = rail.getByTestId('project-list').getByRole('link')
  await expect(rows.nth(1)).toBeVisible()
  const boxes = await rows.evaluateAll((links) => links.map((l) => l.getBoundingClientRect()).map((b) => ({ top: b.top, bottom: b.bottom, height: b.height })))
  expect([...new Set(boxes.map((b) => Math.round(b.height)))]).toEqual([32])
  expect([...new Set(boxes.slice(1).map((b, i) => Math.round(b.top - boxes[i].bottom)))]).toEqual([2])
})

// ---- FEN-14: capped name fields ---------------------------------------------

const NAME_COPY = 'Names can be up to 50 characters.'
const TITLE_COPY = 'Titles can be up to 50 characters.'
const FAMILY = '👨‍👩‍👧'

/** Types past the limit and pastes past it into a focused field; the field never holds more than 50. */
async function exercise(page: Page, field: Locator, error: Locator, copy: string) {
  const fifty = 'a'.repeat(50)
  await field.fill(fifty)
  await expect(error).toHaveCount(0)
  await field.press('End')
  await page.keyboard.type('b')
  await expect(field).toHaveValue(fifty)
  await expect(error).toHaveText(copy)
  await expect(page.getByRole('alert').filter({ hasText: copy })).toHaveCount(1)
  // In the middle too, the caret staying put.
  await field.evaluate((el: HTMLInputElement) => el.setSelectionRange(10, 10))
  await page.keyboard.type('c')
  await expect(field).toHaveValue(fifty)
  expect(await field.evaluate((el: HTMLInputElement) => el.selectionStart)).toBe(10)
  await page.keyboard.press('Backspace')
  await expect(error).toHaveCount(0)

  // The system clipboard permission is supported by Chromium only. Keep the
  // keyboard and save checks running in the other engines.
  if (page.context().browser()?.browserType().name() !== 'chromium') return

  // 45 so far: a family (5 code points) fits, the accented q (2) after it does not.
  await field.fill('a'.repeat(45))
  await field.press('End')
  await paste(page, `${FAMILY}q́rest`)
  await expect(field).toHaveValue(`${'a'.repeat(45)}${FAMILY}`)
  await expect(error).toHaveText(copy)
  // 46: the family no longer fits, and is not split.
  await field.fill('a'.repeat(46))
  await field.press('End')
  await paste(page, FAMILY)
  await expect(field).toHaveValue('a'.repeat(46))
  await expect(error).toHaveText(copy)
  await page.keyboard.press('Backspace')
  await expect(error).toHaveCount(0)
  // Combining marks that compose count once, as the server counts them.
  await field.fill('')
  await paste(page, 'é'.repeat(55))
  expect((await field.inputValue()).normalize('NFC')).toBe('é'.repeat(50))
  await expect(error).toHaveText(copy)
}

test.describe('name fields stop at 50', () => {
  test('page title and issue title; leaving saves the valid name', async ({ page }) => {
    skipIn(page, 'firefox', 'the caret after a refused keystroke in a capped field lands two places later in Firefox (open engine difference)')
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Limit')
    const pid = await createPage(page.request, org)
    const issue = await createIssue(page.request, org, p, 'Short')
    const error = page.getByTestId('title-error')

    await openPage(page, org, pid)
    await enterEdit(page)
    const name = page.getByRole('textbox', { name: 'Page name' })
    await exercise(page, name, error, NAME_COPY)
    const final = uniq('Leaf').padEnd(50, 'x')
    await name.fill(final)
    await editorBody(page).click()
    await expect(name).toHaveValue(final)
    await expect.poll(async () => (await readPage(page.request, org, pid)).name).toBe(final)

    await openIssue(page, org, issue.key)
    await enterEdit(page)
    const title = page.getByRole('textbox', { name: 'Issue title' })
    await exercise(page, title, error, TITLE_COPY)
    await title.fill('t'.repeat(50))
    await editorBody(page).click()
    await expect.poll(async () => (await readIssue(page.request, org, issue.key)).title).toBe('t'.repeat(50))
  })

  test('an input method composes freely and the limit applies when it commits', async ({ page, context }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    await openPage(page, org, pid)
    await enterEdit(page)
    const name = page.getByRole('textbox', { name: 'Page name' })
    await name.fill('a'.repeat(48))
    await name.press('End')
    chromiumOnly(page, 'IME composition through CDP')
    const ime = await context.newCDPSession(page)
    await ime.send('Input.imeSetComposition', { text: 'にほんご', selectionStart: 4, selectionEnd: 4 })
    await expect(name).toHaveValue(`${'a'.repeat(48)}にほんご`)
    await ime.send('Input.insertText', { text: '日本語' })
    await expect(name).toHaveValue(`${'a'.repeat(48)}日本`)
    await expect(page.getByTestId('title-error')).toHaveText(NAME_COPY)
  })

  test('quick-add and the tree’s rename field, new folder included', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Quick limit')
    await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
    const quick = await openQuickAdd(page)
    await quick.click()
    await exercise(page, quick, page.getByTestId('quick-add-error'), TITLE_COPY)
    const created = 'q'.repeat(50)
    await quick.fill(created)
    // Leaving the field keeps what was typed.
    await (isPhone(page) ? page.getByRole('heading', { name: /^New issue in/ }) : page.getByRole('heading', { level: 1 })).click()
    await expect(quick).toHaveValue(created)
    await quick.press('Enter')
    await expect(page.getByTestId('issue-row').filter({ hasText: created })).toBeVisible()
    await expect(page.getByTestId('quick-add-error')).toHaveCount(0)
    await closeQuickAdd(page)

    const rail = await openRail(page)
    await rail.getByRole('button', { name: 'New in Knowledge' }).click()
    await page.getByRole('menuitem', { name: 'New folder' }).click()
    const rename = page.getByRole('textbox', { name: /^Rename New folder/ })
    await expect(rename).toBeFocused()
    await exercise(page, rename, page.getByTestId('tree-error'), NAME_COPY)
    const folder = uniq('Capped').padEnd(50, 'f')
    await rename.fill(folder)
    // Blur keeps a valid name. (The context row opens the workspace switcher: close it.)
    await rail.getByTestId('context-row').click()
    await page.keyboard.press('Escape')
    await expect(row(page, folder)).toBeVisible()
    await expect(page.getByTestId('tree-error')).toHaveCount(0)
    await expect
      .poll(async () => JSON.stringify(await (await page.request.get(`/api/v1/o/${org.orgId}/w/${org.wsId}/tree`)).json()))
      .toContain(folder)
  })
})

// ---- FEN-15: version comparison ----------------------------------------------

const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/
const differences = (page: Page) => page.getByRole('region', { name: 'Version differences' })

async function openVersion(page: Page, index = 0) {
  await (await itemAction(page, 'history-toggle')).click()
  await page.getByTestId('history-row').nth(index).click()
}

/** Serves the version reads with their attributes changed, as when a status or folder is gone. */
async function alterVersion(page: Page, attributes: Record<string, string>) {
  await page.route(/\/versions\/[0-9a-f-]{36}$/, async (route) => {
    const response = await route.fetch()
    const body = await response.json()
    await route.fulfill({ response, json: { ...body, attributes: { ...body.attributes, ...attributes } } })
  })
}

test.describe('version comparison', () => {
  routedTest('a changed status shows names, and a deleted one Unknown status; never ids', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Names')
    const issue = await createIssue(page.request, org, p, 'First title', doc(para('text')))
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'issue', itemId: issue.id })
    const next = p.statuses.find((s) => s.name === 'In progress')!
    await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: issue.id, statusId: next.id })
    await cmd(page.request, 'issues.SetTitle', { orgId: org.orgId, issueId: issue.id, title: 'Second title' })
    await openIssue(page, org, issue.key)
    await openVersion(page)
    const diff = differences(page)
    await expect(diff.getByTestId('diff-field').filter({ hasText: 'Status' })).toHaveText(/Todo.*In progress/)
    await expect(diff.getByTestId('diff-title').locator('del')).toHaveText('First')
    await expect(diff.getByTestId('diff-title').locator('ins')).toHaveText('Second')
    // Two chips with their status marks, not controls.
    const chips = diff.getByTestId('diff-chip')
    await expect(chips).toHaveCount(2)
    await expect(chips.locator('svg')).toHaveCount(2)
    await expect(diff.getByRole('button')).toHaveCount(0)
    await expect(page.getByTestId('issue-title')).toBeHidden()
    expect(await diff.innerText()).not.toMatch(UUID)

    await alterVersion(page, { statusId: uuidv7() })
    await page.reload()
    await openVersion(page)
    await expect(diff.getByTestId('diff-field').filter({ hasText: 'Status' })).toHaveText(/Unknown status.*In progress/)
    expect(await diff.innerText()).not.toMatch(UUID)
  })

  routedTest('a moved page shows folder names, and a gone folder Unknown folder', async ({ page }) => {
    const org = await firstOrg(page.request)
    const from = uniq('From')
    const to = uniq('To')
    const a = await createFolder(page.request, org, from)
    const b = await createFolder(page.request, org, to)
    const pid = await createPage(page.request, org, { folderId: a, doc: doc(para('text')) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await cmd(page.request, 'kb.MovePage', { orgId: org.orgId, pageId: pid, folderId: b })
    await openPage(page, org, pid)
    await openVersion(page)
    const field = differences(page).getByTestId('diff-field').filter({ hasText: 'Folder' })
    await expect(field.locator('del')).toHaveText(from)
    await expect(field.locator('ins')).toHaveText(to)
    expect(await differences(page).innerText()).not.toMatch(UUID)

    await alterVersion(page, { folderId: uuidv7() })
    await page.reload()
    await openVersion(page)
    await expect(field.locator('del')).toHaveText('Unknown folder')
    expect(await differences(page).innerText()).not.toMatch(UUID)
  })

  test('the whole page with changes marked in place, a Diff/Preview switch and equal pairs', async ({ page }) => {
    const org = await firstOrg(page.request)
    const lines = Array.from({ length: 20 }, (_, n) => `line ${n}`)
    const pid = await createPage(page.request, org, { doc: doc(...lines.map(para)) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await openPage(page, org, pid)
    await openVersion(page)
    const diff = differences(page)
    const body = diff.getByTestId('editor-diff')
    // Equal sides: no marks, the page still shown.
    await expect(diff).toContainText('No differences.')
    await expect(body.locator('p')).toHaveCount(20)
    await expect(body.locator('ins, del, [data-diff-block="edited"]')).toHaveCount(0)

    // Every block gets a new id here: only the line whose text changed is marked.
    const changed = lines.map((l, n) => (n === 10 ? 'changed 10' : l))
    await cmd(page.request, 'kb.UpdatePageContent', {
      orgId: org.orgId,
      pageId: pid,
      baseContentRevision: (await readPage(page.request, org, pid)).contentRevision,
      content: withIds(doc(...changed.map(para))),
    })
    await page.reload()
    await openVersion(page)
    await expect(diff).toContainText('1 added')
    await expect(diff).toContainText('1 removed')
    await expect(body.locator('p')).toHaveCount(20)
    const [removed, added] = [body.locator('del'), body.locator('ins')]
    await expect(removed).toHaveText('line')
    await expect(added).toHaveText('changed')
    // Never color alone: a line through what went, a line under what came.
    expect(await removed.evaluate((el) => getComputedStyle(el).textDecorationLine)).toBe('line-through')
    expect(await added.evaluate((el) => getComputedStyle(el).textDecorationLine)).toBe('underline')
    await expect(body.locator('[data-diff-block="edited"]')).toHaveCount(1)
    // Not a box: the body reads on the surface.
    expect(await diff.evaluate((el) => [getComputedStyle(el).borderStyle, getComputedStyle(el).backgroundColor])).toEqual(['none', 'rgba(0, 0, 0, 0)'])

    // The switch is a radio group moved by arrows; Preview takes the diff's place.
    await page.getByRole('radio', { name: 'Diff' }).focus()
    await page.keyboard.press('ArrowRight')
    await expect(page.getByRole('radio', { name: 'Preview' })).toBeFocused()
    await expect(page.getByRole('radio', { name: 'Preview' })).toHaveAttribute('aria-checked', 'true')
    await expect(diff).toHaveCount(0)
    await expect(page.getByTestId('editor-readonly')).toContainText('line 10')
    await page.keyboard.press('ArrowLeft')
    await expect(diff).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  })

  routedTest('a version that is gone leaves the live title; chips, done tasks and code read as changed', async ({ page }) => {
    const org = await firstOrg(page.request)
    const other = [await createPage(page.request, org, { name: uniq('Old target') }), await createPage(page.request, org, { name: uniq('New target') })]
    const ids = Object.fromEntries(['p', 'tl', 'ti', 'tp', 'cb', 'ol', 'a', 'ap', 'b', 'bp'].map((k) => [k, uuidv7()]))
    const block = (id: string, node: DocNode): DocNode => ({ ...node, attrs: { ...node.attrs, id: ids[id] } })
    const item = (id: string, pid: string, t: string) => block(id, { type: 'listItem', content: [block(pid, para(t))] })
    const version = (after: boolean) =>
      doc(
        block('p', { type: 'paragraph', content: [text('See '), { type: 'pageLink', attrs: { pageId: other[after ? 1 : 0], text: 'target' } }] }),
        block('tl', { type: 'taskList', content: [block('ti', { type: 'taskItem', attrs: { checked: true }, content: [block('tp', para(after ? 'Shipped today' : 'Shipped'))] })] }),
        block('cb', { type: 'codeBlock', attrs: { language: 'go' }, content: [text(after ? 'save(ctx)' : 'save()')] }),
        block('ol', { type: 'orderedList', content: after ? [item('b', 'bp', 'Kept step')] : [item('a', 'ap', 'Dropped step'), item('b', 'bp', 'Kept step')] }),
      )
    const p = await createProject(page.request, org, 'Marks')
    const issue = await createIssue(page.request, org, p, 'Marks everywhere', version(false))
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'issue', itemId: issue.id })
    const base = (await readIssue(page.request, org, issue.key)).contentRevision
    await cmd(page.request, 'issues.UpdateDescription', { orgId: org.orgId, issueId: issue.id, baseContentRevision: base, content: version(true) })
    await openIssue(page, org, issue.key)

    const gone = /\/versions\/[0-9a-f-]{36}$/
    await page.route(gone, (r) => r.fulfill({ status: 404, json: { code: 'not_found', message: 'gone' } }))
    await openVersion(page)
    await expect(page.getByTestId('version-expired')).toBeVisible()
    await expect(page.getByTestId('issue-title')).toBeVisible()
    await page.unroute(gone)
    await page.reload()
    await openVersion(page)

    const body = differences(page).getByTestId('editor-diff')
    await expect(page.getByTestId('issue-title')).toBeHidden()
    const line = (l: Locator) => l.evaluate((el) => getComputedStyle(el).textDecorationLine)
    // Each chip is struck or underlined itself, and reads with its page's name.
    for (const [tag, decoration, name] of [['del', 'line-through', 'Old target'], ['ins', 'underline', 'New target']]) {
      const chip = body.locator(tag).getByRole('link')
      await expect(chip).toContainText(name)
      expect(await line(chip)).toBe(decoration)
    }
    // A done task is not struck: only what was removed is.
    expect(await line(body.locator('li[data-checked="true"] p'))).toBe('none')
    await expect(body.getByTestId('code-copy')).toBeHidden()
    expect(await body.locator('ol > li[data-diff-block="removed"]').evaluate((el) => getComputedStyle(el).counterIncrement)).toBe('list-item 0')
  })

  test('formatting, settings, whole blocks and hidden toggle text are all marked, in words', async ({ page }) => {
    const org = await firstOrg(page.request)
    const ids = Object.fromEntries(['p', 'h', 'tl', 'ti', 'tp', 'tg', 'ts', 'tb', 'ul', 'li', 'lp', 'gone', 'hr'].map((k) => [k, uuidv7()]))
    const block = (id: string, node: DocNode): DocNode => ({ ...node, attrs: { ...node.attrs, id: ids[id] } })
    const version = (after: boolean) =>
      doc(
        block('p', { type: 'paragraph', content: [text('Ship it to '), { type: 'text', text: 'everyone', ...(after ? { marks: [{ type: 'bold' }] } : {}) }] }),
        block('h', { type: 'heading', attrs: { level: after ? 3 : 2 }, content: [text('Rollout')] }),
        block('tl', { type: 'taskList', content: [block('ti', { type: 'taskItem', attrs: { checked: after }, content: [block('tp', para('Write the note'))] })] }),
        block('tg', { type: 'toggle', content: [block('ts', { type: 'toggleSummary', content: [text('Details')] }), block('tb', para(after ? 'new words' : 'old words'))] }),
        ...(after ? [] : [block('gone', para('No longer needed'))]),
        ...(after ? [block('hr', { type: 'horizontalRule' }), block('ul', { type: 'bulletList', content: [block('li', { type: 'listItem', content: [block('lp', para('A new item'))] })] })] : []),
      )
    const pid = await createPage(page.request, org, { doc: version(false) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId: pid, baseContentRevision: (await readPage(page.request, org, pid)).contentRevision, content: version(true) })
    await openPage(page, org, pid)
    await openVersion(page)
    const body = differences(page).getByTestId('editor-diff')

    const bold = body.locator('[data-diff-formatted]')
    await expect(bold).toContainText('everyone')
    await expect(body.locator('p').first()).toContainText('(Made bold)')
    const tip = () => bold.evaluate((el) => getComputedStyle(el, '::after').content)
    expect(await tip()).toBe('none')
    await bold.focus()
    expect(await tip()).toBe('"Made bold"')
    // Esc puts the words away and stays on the page.
    await page.keyboard.press('Escape')
    await expect(bold).not.toBeFocused()
    await expect(body).toBeVisible()
    await expect(body.locator('h3[data-diff-note="Heading level 2 to 3"]')).toBeVisible()
    await expect(body.locator('li[data-diff-note="Ticked"] input')).toBeChecked()
    // The toggle opens itself, so its change shows.
    await expect(body.locator('del').filter({ hasText: 'old' })).toBeVisible()
    await expect(body.locator('ins').filter({ hasText: /^new$/ })).toBeVisible()
    await expect(body.locator('del').filter({ hasText: 'No longer needed' })).toBeVisible()
    await expect(body.locator('[data-diff-block="added"] li ins')).toHaveText('A new item')
    const rule = body.locator('hr[data-diff-block="added"]')
    expect(await rule.evaluate((el) => [getComputedStyle(el, '::after').content, getComputedStyle(el).overflow])).toEqual(['"Added"', 'visible'])
    // Every changed block has its bar in the margin.
    expect(await body.locator('h3[data-diff-block="edited"]').evaluate((el) => getComputedStyle(el, '::before').width)).toBe('3px')
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  })

  routedTest('a version that is gone says so, as does a comparison that is gone', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: doc(para('one')) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId: pid, baseContentRevision: (await readPage(page.request, org, pid)).contentRevision, content: withIds(doc(para('two'))) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await openPage(page, org, pid)
    const gone = (url: RegExp) => page.route(url, (r) => r.fulfill({ status: 404, json: { code: 'not_found', message: 'gone' } }))
    const list = await (await page.request.get(`/api/v1/o/${org.orgId}/pages/${pid}/versions`)).json()
    const oldest = list.versions[list.versions.length - 1].id as string
    await gone(new RegExp(`/versions/${oldest}$`))
    await openVersion(page, 0)
    await page.getByRole('button', { name: /^Compare with/ }).click()
    await page.getByRole('menuitemradio', { name: 'Version 1' }).click()
    await expect(page.getByTestId('version-preview')).toContainText('This comparison version is no longer available.')
    await page.getByTestId('history-row').nth(1).click()
    await expect(page.getByTestId('version-expired')).toContainText('This version is no longer available.')
  })
})

// ---- FEN-16: created and updated -----------------------------------------------

test.describe('item meta line', () => {
  test('pages and issues show created and updated; Updated advances on a confirmed save', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Times')
    const pid = await createPage(page.request, org)
    const issue = await createIssue(page.request, org, p, 'Timed')
    for (const [open, meta] of [
      [() => openPage(page, org, pid), 'page-meta'],
      [() => openIssue(page, org, issue.key), 'issue-meta'],
    ] as const) {
      await open()
      const line = page.getByTestId(meta)
      await expect(line).toHaveText(/^Created .+ · @root · Updated .+$/)
      const times = line.locator('time')
      await expect(times).toHaveCount(2)
      const [created, updated] = await times.evaluateAll((els) => els.map((e) => e.getAttribute('datetime')!))
      // In full in the browser's locale and zone, to the minute.
      const full = await page.evaluate((iso) => new Date(iso).toLocaleString(undefined, { dateStyle: 'full', timeStyle: 'short' }), created)
      await expect(times.first()).toHaveAttribute('data-full-date', full)
      await expect(times.first()).toHaveText(/^(just now|\d+ min ago), /)
      await enterEdit(page)
      await page.keyboard.type('later')
      await expect.poll(async () => times.last().getAttribute('datetime')).not.toBe(updated)
      const after = (await times.last().getAttribute('datetime'))!
      expect(Date.parse(after)).toBeGreaterThan(Date.parse(updated))
      await expect(times.first()).toHaveAttribute('datetime', created)
    }
  })

  test('item metadata fits narrow page and issue content boxes', async ({ page }) => {
    const phone = isPhone(page)
    await page.setViewportSize({ width: phone ? 320 : 600, height: 800 })
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Narrow times')
    const pid = await createPage(page.request, org)
    const issue = await createIssue(page.request, org, p, 'Narrow issue')
    for (const [open, meta] of [
      [() => openPage(page, org, pid), 'page-meta'],
      [() => openIssue(page, org, issue.key), 'issue-meta'],
    ] as const) {
      await open()
      const line = page.getByTestId(meta)
      await expect(line.locator('time')).toHaveCount(2)
      await expect.poll(() => line.evaluate((el) => {
        const box = el.getBoundingClientRect()
        return [...el.children].every((part) => {
          const bounds = part.getBoundingClientRect()
          return bounds.left >= box.left - 1 && bounds.right <= box.right + 1
        }) && el.scrollWidth <= el.clientWidth + 1
      })).toBe(true)
    }
  })

  routedTest('a page whose create is not confirmed shows no times until it is', async ({ page }) => {
    const org = await firstOrg(page.request)
    const other = await createPage(page.request, org)
    await openPage(page, org, other)
    let release!: () => void
    const held = new Promise<void>((r) => (release = r))
    await page.route('**/api/v1/cmd/kb.CreatePage', async (route) => {
      await held
      await route.continue()
    })
    const rail = await openRail(page)
    await rail.getByRole('button', { name: 'New in Knowledge' }).click()
    await page.getByRole('menuitem', { name: 'New page' }).click()
    await expect(page.getByRole('textbox', { name: 'Page name' })).toBeFocused()
    await expect(page.getByTestId('page-meta')).toHaveCount(0)
    release()
    await expect(page.getByTestId('page-meta')).toHaveText(/^Created .+ · @root · Updated .+$/)
  })
})

// ---- paths the review found untested -----------------------------------------

/** An issue open once, left for its list, then changed elsewhere past the read's freshness. */
async function changedElsewhere(page: Page) {
  // This fixture holds the ordinary read to exercise the order of read and
  // write responses. Connected editor behavior is covered by the live tests.
  await page.addInitScript(() => Object.defineProperty(globalThis, 'EventSource', { value: undefined }))
  const org = await firstOrg(page.request)
  const p = await createProject(page.request, org, 'Elsewhere')
  const issue = await createIssue(page.request, org, p, 'Changed elsewhere', doc(task('mine')))
  await page.clock.install()
  await openIssue(page, org, issue.key)
  await page.getByTestId('issue-back').click()
  const link = page.getByTestId('issue-row').filter({ hasText: 'Changed elsewhere' }).getByRole('link')
  await expect(link).toBeVisible()
  await cmd(page.request, 'issues.UpdateDescription', {
    orgId: org.orgId,
    issueId: issue.id,
    baseContentRevision: issue.contentRevision,
    content: withIds(doc(para('added elsewhere'), task('mine'))),
  })
  await page.clock.fastForward(31_000)
  // The reopened view's read waits until released.
  let release!: () => void
  const held = new Promise<void>((r) => (release = r))
  const path = `/api/v1/o/${org.orgId}/issue/${issue.key}`
  await page.route(`**${path}`, async (route) => {
    await held
    await route.continue()
  })
  const arrives = () => {
    const answered = page.waitForResponse((r) => r.url().endsWith(path))
    release()
    return answered
  }
  return { org, issue, link, arrives }
}

test.describe('review follow-ups', () => {
  routedTest('a tick made before a newer read arrives is refused, and the newer text kept', async ({ page }) => {
    const { org, issue, link, arrives } = await changedElsewhere(page)
    await link.click()
    await editorBody(page).getByRole('checkbox').click()
    await arrives()
    await expect(page.getByTestId('stale-notice')).toBeVisible({ timeout: 10_000 })
    const stored = JSON.stringify((await readIssue(page.request, org, issue.key)).description)
    expect(stored).toContain('added elsewhere')
    expect(stored).not.toContain('"checked":true')
  })

  routedTest('in edit mode a newer read waits for Done, keeping the caret', async ({ page }) => {
    const { link, arrives } = await changedElsewhere(page)
    await link.click()
    await enterEdit(page)
    await arrives()
    await page.waitForTimeout(300)
    await expect(editorBody(page)).toBeFocused()
    await expect(editorBody(page)).not.toContainText('added elsewhere')
    await toggle(page).click()
    await expect(editorBody(page)).toContainText('added elsewhere')
  })

  test('Edit closes an open preview and takes focus, on a page and an issue', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Preview')
    const issue = await createIssue(page.request, org, p, 'Previewed', doc(para('text')))
    const pid = await createPage(page.request, org, { doc: doc(para('text')) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'issue', itemId: issue.id })
    for (const open of [() => openPage(page, org, pid), () => openIssue(page, org, issue.key)]) {
      await open()
      await openVersion(page)
      await expect(page.getByTestId('version-preview')).toBeVisible()
      await (await itemAction(page, 'edit-toggle')).click()
      await expect(page.getByTestId('version-preview')).toHaveCount(0)
      await expect(editorBody(page)).toBeFocused()
    }
  })

  test('compared with a newer version, the older one is still the removed side', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: doc(para('first text')) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await cmd(page.request, 'kb.UpdatePageContent', {
      orgId: org.orgId,
      pageId: pid,
      baseContentRevision: (await readPage(page.request, org, pid)).contentRevision,
      content: withIds(doc(para('second text'))),
    })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await openPage(page, org, pid)
    // Newest first: the second row is version 1.
    await openVersion(page, 1)
    await page.getByRole('button', { name: /Compare with/ }).click()
    await page.getByRole('menuitemradio', { name: 'Version 2' }).click()
    const diff = differences(page)
    await expect(diff).toContainText('Changes from Version 1 to Version 2')
    await expect(diff.locator('del')).toHaveText('first')
    await expect(diff.locator('ins')).toHaveText('second')
  })

  test('folders of the same name are told apart by their path', async ({ page }) => {
    const org = await firstOrg(page.request)
    const [x, y] = [uniq('X'), uniq('Y')]
    const from = await createFolder(page.request, org, 'API', await createFolder(page.request, org, x))
    const to = await createFolder(page.request, org, 'API', await createFolder(page.request, org, y))
    const pid = await createPage(page.request, org, { folderId: from, doc: doc(para('text')) })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await cmd(page.request, 'kb.MovePage', { orgId: org.orgId, pageId: pid, folderId: to })
    await openPage(page, org, pid)
    await openVersion(page)
    const field = differences(page).getByTestId('diff-field').filter({ hasText: 'Folder' })
    await expect(field.locator('del')).toHaveText(`${x} / API`)
    await expect(field.locator('ins')).toHaveText(`${y} / API`)
  })

  test('⌘S saves the page name being typed, says why an invalid one is not saved, and sends a refused one once', async ({ page }) => {
    test.skip(isPhone(page), 'keyboard shortcuts')
    const org = await firstOrg(page.request)
    const [name, taken, next] = [uniq('Mine'), uniq('Taken'), uniq('Next')]
    const pid = await createPage(page.request, org, { name })
    await createPage(page.request, org, { name: taken })
    const sent = writes(page)
    await openPage(page, org, pid)
    await enterEdit(page)
    const field = page.getByRole('textbox', { name: 'Page name' })
    await field.fill(next)
    await field.press('ControlOrMeta+s')
    await expect(page.getByTestId('save-status')).toHaveText(/Version 1 saved/)
    expect((await readPage(page.request, org, pid)).name).toBe(next)
    const versions = `/api/v1/o/${org.orgId}/pages/${pid}/versions`
    const [first] = (await (await page.request.get(versions)).json()).versions as { id: string }[]
    expect((await (await page.request.get(`${versions}/${first.id}`)).json()).attributes.name).toBe(next)

    await field.fill('bad/name')
    await field.press('ControlOrMeta+s')
    await expect(page.getByTestId('title-error')).toContainText('can’t contain')
    await expect(field).toHaveValue('bad/name')

    sent.length = 0
    await field.fill(taken)
    await field.press('ControlOrMeta+s')
    await expect(field).toHaveValue(next)
    await expect(page.getByTestId('title-error')).toBeVisible()
    await editorBody(page).click()
    await page.waitForTimeout(500)
    expect(sent.filter((c) => c === 'kb.RenamePage')).toHaveLength(1)
  })

  test('a title is saved when the tab is hidden, and when history navigation leaves the screen', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { name: uniq('Hidden') })
    await openPage(page, org, pid)
    await enterEdit(page)
    const hidden = uniq('Saved hidden')
    await page.getByRole('textbox', { name: 'Page name' }).fill(hidden)
    await page.evaluate(() => {
      Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true })
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await expect.poll(async () => (await readPage(page.request, org, pid)).name).toBe(hidden)

    const p = await createProject(page.request, org, 'Back')
    const issue = await createIssue(page.request, org, p, 'Before going back')
    await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
    await page.getByTestId('issue-row').getByRole('link').click()
    await enterEdit(page)
    await page.getByRole('textbox', { name: 'Issue title' }).fill('Typed, then back')
    await page.goBack()
    await expect.poll(async () => (await readIssue(page.request, org, issue.key)).title).toBe('Typed, then back')
  })

  test('line breaks pasted into a title become spaces', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    await openPage(page, org, pid)
    await enterEdit(page)
    const field = page.getByRole('textbox', { name: 'Page name' })
    await field.fill('')
    await field.focus()
    const tag = uniq('lines').slice(-8)
    await paste(page, `two\n${tag}`)
    await expect(field).toHaveValue(`two ${tag}`)
    await editorBody(page).click()
    await expect.poll(async () => (await readPage(page.request, org, pid)).name).toBe(`two ${tag}`)
  })

  test('typing in the tree never enters edit mode; a rename is kept when the tree goes away', async ({ page }) => {
    test.skip(isPhone(page), 'the desktop rail')
    const org = await firstOrg(page.request)
    const name = uniq('Tree')
    const pid = await createPage(page.request, org, { name })
    await openPage(page, org, pid)
    await row(page, name).focus()
    // The last letter matches no row.
    for (const key of ['z', 'q', 'e']) await page.keyboard.press(key)
    await expect(toggle(page)).toHaveAccessibleName('Edit')

    await row(page, name).focus()
    await page.keyboard.press('F2')
    const renamed = uniq('Kept')
    await page.getByRole('textbox', { name: `Rename ${name}` }).fill(renamed)
    // Narrowed to the phone frame, the rail unmounts without a blur.
    await page.setViewportSize({ width: 500, height: 800 })
    await expect.poll(async () => (await readPage(page.request, org, pid)).name).toBe(renamed)
  })

  test('the body reads as content, and as a text field only in edit mode', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: doc(para('text')) })
    await openPage(page, org, pid)
    const group = page.getByRole('group', { name: 'Page content' })
    const field = page.getByRole('textbox', { name: 'Page content' })
    await expect(group).toBeVisible()
    await expect(field).toHaveCount(0)
    await enterEdit(page)
    await expect(field).toBeVisible()
    await toggle(page).click()
    await expect(group).toBeVisible()
  })

  test('read-only links never take over the app’s tab', async ({ page, baseURL }) => {
    skipIn(page, 'webkit', 'WebKit’s own viewer for the opened JSON page reports an inline-style CSP violation that is not the app’s')
    const org = await firstOrg(page.request)
    const link = (label: string, href: string): DocNode => ({ type: 'paragraph', content: [{ type: 'text', text: label, marks: [{ type: 'link', attrs: { href, title: '' } }] }] })
    const pid = await createPage(page.request, org, { doc: doc(link('relative one', 'healthz'), link('hostless one', `//${new URL(baseURL!).host}/healthz`)) })
    await openPage(page, org, pid)
    const here = page.url()
    for (const label of ['relative one', 'hostless one']) {
      const [opened] = await Promise.all([page.context().waitForEvent('page'), editorBody(page).getByRole('link', { name: label }).click()])
      await opened.close()
      expect(page.url()).toBe(here)
    }
  })

  test('a section link lands its heading below the top row', async ({ page }) => {
    const org = await firstOrg(page.request)
    const id = uuidv7()
    const filler = Array.from({ length: 40 }, (_, n) => para(`Line ${n}`))
    const pid = await createPage(page.request, org, { doc: doc(...filler, { type: 'heading', attrs: { level: 2, id }, content: [text('The target')] }, ...filler) })
    await page.goto(`/o/${org.orgId}/page/${pid}?heading=${id}`)
    // The editor mounts once the content has loaded, and scrolls on mount. A
    // slow first load under the full parallel run fails here, not as a wrong
    // scroll (FEN-40).
    await expect(page.getByTestId('editor')).toBeVisible({ timeout: 20_000 })
    const heading = editorBody(page).getByRole('heading', { name: 'The target' })
    await expect(heading).toBeInViewport()
    const bar = page.getByTestId(isPhone(page) ? 'item-bar' : 'top-bar')
    await expect.poll(async () => {
      const [target, topRow] = await Promise.all([box(heading), box(bar)])
      return target.y - (topRow.y + topRow.height)
    }, { timeout: 15_000 }).toBeGreaterThanOrEqual(-1)
  })
})

