import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, enterEdit, isolatedOrg, isPhone, withIds, type Doc, type DocNode } from './kb-helpers.ts'
import { expect, test } from './test.ts'

// Long text stops at about 75 characters a line; tables, code, images,
// diagrams and HTML blocks may use all the room there is.

test.skip(({ page }) => isPhone(page), 'a phone has no room to spare')

// The columns come and go at once, so nothing is measured on its way.
test.beforeEach(({ page }) => page.emulateMedia({ reducedMotion: 'reduce' }))

const text = (value: string): DocNode => ({ type: 'text', text: value })
const para = (value: string): DocNode => ({ type: 'paragraph', content: [text(value)] })
const PROSE = 'People read a page to find out what was decided, and why it was decided that way, before they start on the work it describes. '.repeat(8).trim()
const LONG_LINE = `const answer = ${Array.from({ length: 60 }, (_, n) => `part${n}`).join(' + ')}`
const SVG = (width: number) => `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="40"><rect width="${width}" height="40" fill="teal"/></svg>`

const TEXT: DocNode[] = [
  para(PROSE),
  { type: 'bulletList', content: [{ type: 'listItem', content: [para(PROSE)] }] },
  { type: 'blockquote', content: [para(PROSE)] },
  { type: 'callout', attrs: { type: 'NOTE' }, content: [para(PROSE)] },
  { type: 'toggle', content: [{ type: 'toggleSummary', content: [text(PROSE)] }, para(PROSE)] },
  { type: 'heading', attrs: { level: 2 }, content: [text('A heading')] },
]
const WIDE: DocNode[] = [
  { type: 'table', content: [{ type: 'tableRow', content: Array.from({ length: 16 }, (_, n) => ({ type: 'tableHeader', content: [text(`A long heading ${n}`)] })) }] },
  { type: 'codeBlock', attrs: { language: 'typescript' }, content: [text(LONG_LINE)] },
  { type: 'htmlBlock', content: [text('<p>A block of HTML</p>')] },
  { type: 'codeBlock', attrs: { language: 'mermaid' }, content: [text('graph LR; A-->B')] },
]
const doc = (...content: DocNode[]): Doc => ({ schemaVersion: 1, content })

const blocks = (page: Page, editor = 'editor') => page.getByTestId(editor).locator('> *')
const box = async (l: Locator) => (await l.boundingBox())!
const textWidth = async (page: Page, editor = 'editor') => Math.round((await box(blocks(page, editor).first())).width)
const room = (page: Page) => page.getByTestId('editor-content').filter({ visible: true }).first().evaluate((el) => el.clientWidth)

/** The characters in the full lines of a paragraph, and the width of an average one of them, in ems of its font. */
function lines(paragraph: Locator) {
  return paragraph.evaluate((el) => {
    const node = el.firstChild as Text
    const range = document.createRange()
    const counts: number[] = []
    let top = NaN
    for (let n = 0; n < node.length; n++) {
      range.setStart(node, n)
      range.setEnd(node, n + 1)
      const rect = range.getClientRects()[0]
      if (!rect) continue
      if (!(Math.abs(rect.top - top) < 4)) counts.push(0)
      top = rect.top
      counts[counts.length - 1]++
    }
    const style = getComputedStyle(el)
    const g = document.createElement('canvas').getContext('2d')!
    g.font = `${style.fontWeight} ${style.fontSize} ${style.fontFamily}`
    const full = counts.slice(0, -1)
    return { line: full.reduce((a, b) => a + b, 0) / full.length, em: g.measureText(node.data).width / node.length / parseFloat(style.fontSize) }
  })
}

/** An average character of the computers' own fonts, in ems. Another font, such as CI's, is counted as if it had this one. */
const USUAL = 0.44

/** Shows or hides the two side columns. */
async function columns(page: Page, shown: boolean) {
  for (const name of ['navigation', 'side panel']) {
    const toggle = page.getByRole('button', { name: `${shown ? 'Show' : 'Hide'} ${name}` })
    if (await toggle.count()) await toggle.click()
  }
  await expect(page.getByRole('button', { name: `${shown ? 'Hide' : 'Show'} side panel` })).toBeVisible()
  await expect(page.getByRole('button', { name: `${shown ? 'Hide' : 'Show'} navigation` })).toBeVisible()
}

test('a line of text has 70 to 80 characters at every window width, with the side columns and without', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Text width')
  const id = await createPage(page.request, org, { doc: doc(...TEXT) })
  for (const width of [1280, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    await page.goto(`/o/${org.orgId}/page/${id}`)
    await expect(blocks(page).first()).toBeVisible()
    for (const shown of [true, false]) {
      await columns(page, shown)
      const { line, em } = await lines(blocks(page).first())
      const usual = (line * em) / USUAL
      expect(usual, `${width}, ${line} characters of ${em} em`).toBeGreaterThanOrEqual(70)
      expect(usual, `${width}, ${line} characters of ${em} em`).toBeLessThanOrEqual(80)
      // Every kind of text starts and ends with it.
      const first = await box(blocks(page).first())
      for (const block of (await blocks(page).all()).slice(1, 6)) {
        const b = await box(block)
        expect([b.x, Math.round(b.width)]).toEqual([first.x, 580])
      }
    }
    await columns(page, true)
  }
})

test('the text follows the text size of a theme', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  const org = await isolatedOrg(page.request, 'Text width')
  const id = await createPage(page.request, org, { doc: doc(...TEXT) })
  await page.goto(`/o/${org.orgId}/page/${id}`)
  await expect(blocks(page).first()).toBeVisible()
  expect(await textWidth(page)).toBe(580)
  const before = await lines(blocks(page).first())
  await page.locator('html').evaluate((el) => el.style.setProperty('--text-prose', '18px'))
  await expect.poll(() => textWidth(page)).toBe(653)
  expect(Math.abs((await lines(blocks(page).first())).line - before.line)).toBeLessThan(3)
})

test('wide blocks use all the room, from the same left edge, and small ones keep to the text', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  const org = await isolatedOrg(page.request, 'Text width')
  const image = (width: number): DocNode => ({ type: 'image', attrs: { src: `https://images.example/${width}.svg`, alt: `${width} wide`, title: '' } })
  await page.route('https://images.example/**', (route) => {
    const width = Number(/(\d+)\.svg/.exec(route.request().url())![1])
    return route.fulfill({ contentType: 'image/svg+xml', body: SVG(width) })
  })
  const small: DocNode[] = [
    { type: 'table', content: [{ type: 'tableRow', content: [{ type: 'tableHeader', content: [text('One')] }] }] },
    { type: 'codeBlock', attrs: { language: 'typescript' }, content: [text('let a = 1')] },
  ]
  const id = await createPage(page.request, org, { doc: doc(para(PROSE), ...WIDE, image(3000), ...small, image(200)) })
  await page.goto(`/o/${org.orgId}/page/${id}`)
  await expect(page.getByTestId('image-block')).toHaveCount(2)
  for (const shown of [true, false]) {
    await columns(page, shown)
    const all = await blocks(page).all()
    const left = (await box(all[0])).x
    for (const [n, block] of all.entries()) {
      await block.scrollIntoViewIfNeeded()
      const wide = n >= 1 && n <= WIDE.length + 1
      await expect.poll(async () => Math.round((await box(block)).width - (wide ? await room(page) : 580)), `block ${n}`).toBe(0)
      expect((await box(block)).x).toBe(left)
    }
    expect(await room(page)).toBeGreaterThan(650)
    // The image itself: as large as it is, or as the room.
    expect(Math.round((await box(page.getByRole('button', { name: '200 wide' }))).width)).toBe(200)
    expect(Math.round((await box(page.getByRole('button', { name: '3000 wide' }))).width)).toBe(await room(page))
  }
})

test('reading, editing, a version and a comparison have the same width, on a page and on an issue', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  const org = await isolatedOrg(page.request, 'Text width')
  const content = withIds(doc(para(PROSE), ...WIDE.slice(0, 2)))
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Width', keyPrefix: 'WID' })
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Width', description: content })
  const pageId = await createPage(page.request, org, { doc: content })
  for (const [itemKind, itemId, url] of [['page', pageId, `page/${pageId}`], ['issue', issue.id, `issue/${issue.key}`]] as const) {
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind, itemId })
    await page.goto(`/o/${org.orgId}/${url}`)
    const same = async (editor: string) => {
      await expect(blocks(page, editor).first()).toBeVisible()
      expect(await textWidth(page, editor), `${itemKind}: ${editor}`).toBe(580)
      for (const n of [1, 2]) await expect.poll(async () => Math.round((await box(blocks(page, editor).nth(n))).width), `${itemKind}: ${editor}, ${n}`).toBe(await room(page))
      expect(await room(page)).toBeGreaterThan(650)
    }
    await same('editor')
    await enterEdit(page)
    await same('editor')
    await page.getByTestId('edit-toggle').click()
    await page.getByTestId('history-toggle').click()
    await page.getByTestId('history-row').first().click()
    await same('editor-diff')
    await page.getByRole('radio', { name: 'Preview' }).click()
    await same('editor-readonly')
  }
})
