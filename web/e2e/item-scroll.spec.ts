import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, enterEdit, isolatedOrg, isPhone, leaveIssue, openEmptyFields, type Doc, type DocNode, type Org } from './kb-helpers.ts'
import { activate, chromiumOnly, expect, test } from './test.ts'

// FEN-294, FEN-293, FEN-292: the text and the right column scroll separately,
// and the name and the AI mark stay in the header while an item is scrolled.

const NAME = 'Build order of the first release of everything'
const line = (text: string): DocNode => ({ type: 'paragraph', content: [{ type: 'text', text }] })
const long = (n = 80, extra: DocNode[] = []): Doc => ({ schemaVersion: 1, content: [...Array.from({ length: n }, (_, i) => line(`Line ${i}`)), ...extra] })

const content = (page: Page) => page.locator('#content')
const column = (page: Page) => page.getByTestId('side-scroll')
const name = (page: Page) => page.getByTestId('item-name')
const mark = (page: Page) => page.getByTestId('ai-mark')
const top = (l: Locator) => l.evaluate((el) => Math.round(el.scrollTop))
const scrollTo = (page: Page, y: number) => content(page).evaluate((el, to) => (el.scrollTop = to), y)
const box = async (l: Locator) => (await l.boundingBox())!

type Item = { org: Org; url: string; id: string }

async function pageItem(page: Page, opts: { doc?: Doc; name?: string; backlinks?: number; ai?: boolean } = {}): Promise<Item> {
  const org = await isolatedOrg(page.request, 'Item scroll')
  const id = await createPage(page.request, org, { name: opts.name ?? NAME, doc: opts.doc ?? long() })
  for (let n = 0; n < (opts.backlinks ?? 0); n++) {
    await createPage(page.request, org, { name: `Backlink ${n}`, doc: { schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'pageLink', attrs: { pageId: id } }] }] } })
  }
  if (opts.ai) await cmd(page.request, 'kb.SetUserAITag', { orgId: org.orgId, itemKind: 'page', itemId: id })
  return { org, id, url: `/o/${org.orgId}/page/${id}` }
}

async function issueItem(page: Page, opts: { doc?: Doc; title?: string } = {}) {
  const org = await isolatedOrg(page.request, 'Item scroll')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Scrolling', keyPrefix: 'SCRL' })
  const create = (title: string, doc?: Doc) => cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', {
    orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title,
    ...(doc ? { description: { ...doc, content: doc.content.map((n) => ({ ...n, attrs: { ...n.attrs, id: uuidv7() } })) } } : {}),
  })
  const issue = await create(opts.title ?? NAME, opts.doc ?? long())
  return { org, id: issue.id, url: `/o/${org.orgId}/issue/${issue.key}`, create }
}

async function open(page: Page, url: string) {
  await page.goto(url)
  await expect(page.getByTestId('editor')).toBeVisible()
}

/** Chooses the name, at its place on the screen: it goes away at once, so Playwright's own tap would look for it again. */
async function chooseName(page: Page) {
  const b = await box(name(page))
  const middle = [b.x + b.width / 2, b.y + b.height / 2] as const
  await (test.info().project.use.hasTouch ? page.touchscreen.tap(...middle) : page.mouse.click(...middle))
}

/** Where it is once it has stopped moving: keys scroll smoothly. */
async function settled(l: Locator) {
  let last = -1
  await expect.poll(async () => {
    const before = last
    last = await top(l)
    return last === before
  }, { intervals: [150] }).toBe(true)
  return last
}

const itemOf = { page: pageItem, issue: issueItem }
const titleOf = (page: Page, kind: 'page' | 'issue') => page.getByTestId(`${kind}-title`)

for (const kind of ['page', 'issue'] as const) {
  test(`${kind}: the text and the right column scroll separately, by wheel and keys`, async ({ page }) => {
    test.skip(isPhone(page), 'one scroll on the phone')
    await page.setViewportSize({ width: 1280, height: 400 })
    const { url } = await (kind === 'page' ? pageItem(page, { backlinks: 8 }) : issueItem(page))
    await open(page, url)
    if (kind === 'page') await expect(page.getByTestId('backlink-page')).toHaveCount(8)
    // Folded, an issue's fields may fit.
    else await openEmptyFields(page)
    const [text, side] = [content(page), column(page)]
    await expect(side).toHaveAttribute('data-scrolls', 'true')
    const place = await box(side)
    const overText = async () => page.mouse.move(600, 250)
    const overSide = async () => page.mouse.move(place.x + 60, place.y + 120)

    await overSide()
    await page.mouse.wheel(0, 60)
    await expect.poll(() => top(side)).toBe(60)
    // At its end the text stays where it is.
    await page.mouse.wheel(0, 5000)
    const end = await side.evaluate((el) => el.scrollHeight - el.clientHeight)
    await expect.poll(() => top(side)).toBe(end)
    await page.mouse.wheel(0, 300)
    expect(await top(text)).toBe(0)
    await overText()
    await page.mouse.wheel(0, 300)
    await expect.poll(() => top(text)).toBe(300)
    expect(await top(side)).toBe(end)
    // The column and its line keep their place, from the strip to the bar or the edge below.
    const now = await box(side)
    expect(Math.abs(now.y - place.y)).toBeLessThan(1)
    const below = kind === 'page' ? (await box(text)).y + (await box(text)).height : (await box(page.getByTestId('comment-composer'))).y
    expect(Math.abs(now.y + now.height - below)).toBeLessThan(1.5)

    // By keys, in the part that has the focus. Both are reached with them.
    await side.focus()
    await side.evaluate((el) => (el.scrollTop = 0))
    await page.keyboard.press('PageDown')
    await expect.poll(() => top(side)).toBeGreaterThan(20)
    // A key pressed while the last one still scrolls is lost.
    await settled(side)
    await side.evaluate((el) => (el.scrollTop = 0))
    await page.keyboard.press('Space')
    await expect.poll(() => top(side)).toBeGreaterThan(20)
    expect(await top(text)).toBe(300)
    const was = await settled(side)
    await page.getByRole('link', { name: 'Skip to content' }).focus()
    await page.keyboard.press('Enter')
    await scrollTo(page, 0)
    await page.keyboard.press('PageDown')
    await expect.poll(() => top(text)).toBeGreaterThan(100)
    const before = await settled(text)
    await page.keyboard.press('Space')
    await expect.poll(() => top(text)).toBeGreaterThan(before)
    await settled(text)
    expect(await top(side)).toBe(was)
    // After a click in the text, the keys are the text's.
    await page.mouse.click(600, 250)
    await scrollTo(page, 0)
    await page.keyboard.press('PageDown')
    await expect.poll(() => top(text)).toBeGreaterThan(100)
  })

  test(`${kind}: a right column that fits doesn't scroll, and lets the wheel through`, async ({ page }) => {
    test.skip(isPhone(page), 'one scroll on the phone')
    await page.setViewportSize({ width: 1280, height: 900 })
    await open(page, (await itemOf[kind](page)).url)
    const side = column(page)
    await expect(page.getByTestId(kind === 'page' ? 'backlinks' : 'issue-status')).toBeVisible()
    await expect(side).not.toHaveAttribute('data-scrolls')
    await expect(side).not.toHaveAttribute('tabindex')
    const place = await box(side)
    await page.mouse.move(place.x + 60, place.y + 60)
    await page.mouse.wheel(0, 300)
    await expect.poll(() => top(content(page))).toBe(300)
    expect(await top(side)).toBe(0)
    expect(Math.abs((await box(side)).y - place.y)).toBeLessThan(1)
  })

  test(`${kind}: at 200% zoom there is one scroll, and the keys reach both parts`, async ({ page }) => {
    test.skip(isPhone(page), 'a zoomed computer window')
    // 1280 x 800 at 200%.
    await page.setViewportSize({ width: 640, height: 400 })
    await open(page, (await itemOf[kind](page)).url)
    const last = page.getByTestId(kind === 'page' ? 'backlinks' : 'issue-status')
    await expect(last).toBeAttached()
    await page.getByRole('link', { name: 'Skip to content' }).focus()
    await page.keyboard.press('Enter')
    await page.keyboard.press('PageDown')
    await expect.poll(() => top(content(page))).toBeGreaterThan(50)
    await settled(content(page))
    // The column opens over it, and scrolls on its own where it doesn't fit.
    await page.keyboard.press(']')
    await expect(last).toBeInViewport()
    await expect(page.getByRole('dialog', { name: 'Side panel' }).locator(':focus')).toHaveCount(1)
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('side-panel-toggle')).toBeFocused()
    await page.keyboard.press('End')
    await settled(content(page))
    expect(await content(page).evaluate((el) => el.scrollHeight - el.clientHeight - el.scrollTop)).toBeLessThan(2)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  })

  test(`${kind}: the name is in the header only while the title is scrolled away`, async ({ page }) => {
    const { url } = await itemOf[kind](page)
    await open(page, url)
    const title = titleOf(page, kind)
    await expect(name(page)).toHaveCount(0)
    const header = page.getByTestId(isPhone(page) ? 'phone-header' : 'top-bar')
    const more = page.getByTestId('item-more')
    const before = { header: await box(header), more: await box(more) }
    await scrollTo(page, 400)
    await expect(name(page)).toHaveText(NAME)
    await expect(name(page)).toBeInViewport()
    // Nothing moves for it, and it ends before the buttons.
    const after = { header: await box(header), more: await box(more) }
    expect(after.header.height).toBe(before.header.height)
    expect(after.more.x).toBe(before.more.x)
    const [shown, status] = [await box(name(page)), await box(page.getByTestId('save-status'))]
    expect(shown.width).toBeGreaterThan(30)
    expect(shown.x + shown.width).toBeLessThanOrEqual(status.x + 0.5)
    // One title to a screen reader: the name is for the eye.
    await expect(page.getByRole('heading', { level: 1 })).toHaveCount(1)
    await expect(header.getByRole('button', { name: NAME })).toHaveCount(0)
    await expect(name(page)).toHaveAttribute('aria-hidden', 'true')
    await chooseName(page)
    await expect.poll(() => top(content(page))).toBe(0)
    await expect(name(page)).toHaveCount(0)
    await expect(title).toBeInViewport()
  })

  test(`${kind}: the name in the header follows a rename, typed here or made elsewhere`, async ({ page }) => {
    const { org, id, url } = await itemOf[kind](page)
    await open(page, url)
    await scrollTo(page, 400)
    await expect(name(page)).toHaveText(NAME)
    await (kind === 'page'
      ? cmd(page.request, 'kb.RenamePage', { orgId: org.orgId, pageId: id, name: 'Renamed by someone' })
      : cmd(page.request, 'issues.SetTitle', { orgId: org.orgId, issueId: id, title: 'Renamed by someone' }))
    await expect(name(page)).toHaveText('Renamed by someone')
    await enterEdit(page)
    const field = page.getByRole('textbox', { name: kind === 'page' ? 'Page name' : 'Issue title' })
    await field.fill('Still being typed')
    await scrollTo(page, 500)
    await expect(name(page)).toHaveText('Still being typed')
    await expect(field).toBeFocused()
  })
}

test('the name appears without motion when motion is reduced', async ({ page }) => {
  const { url } = await pageItem(page)
  await open(page, url)
  await scrollTo(page, 400)
  await expect(name(page)).not.toHaveCSS('animation-name', 'none')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect(name(page)).toHaveCSS('animation-name', 'none')
  await chooseName(page)
  await expect.poll(() => top(content(page))).toBe(0)
})

test('a long name is shortened before the path loses its last step', async ({ page }) => {
  const wide = 'A name as long as they get, with fifty characters'
  for (const kind of ['page', 'issue'] as const) {
    if (!isPhone(page)) await page.setViewportSize({ width: 1024, height: 700 })
    await open(page, (await (kind === 'page' ? pageItem(page, { name: wide, ai: true }) : issueItem(page, { title: wide }))).url)
    const path = page.getByTestId(kind === 'page' ? 'kb-path' : 'issue-keyline')
    await scrollTo(page, 400)
    await expect(name(page)).toBeVisible()
    await expect.poll(() => name(page).evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
    // On the phone a page's name takes the place of its folder, and an issue's stands under its key.
    if (kind === 'issue' || !isPhone(page)) {
      const last = path.getByText(kind === 'page' ? 'Home' : 'SCRL-1', { exact: true }).last()
      await expect(last).toBeInViewport()
      expect(await last.evaluate((el) => el.scrollWidth <= el.clientWidth || getComputedStyle(el).display === 'inline')).toBe(true)
    }
    const end = isPhone(page) ? page.getByRole('button', { name: 'Copy for agent', exact: true }) : page.getByTestId('side-panel-toggle')
    await expect(end).toBeInViewport({ ratio: 1 })
    expect((await box(name(page))).x + (await box(name(page))).width).toBeLessThanOrEqual((await box(end)).x)
  }
})

test('in a narrow window the name covers neither the key nor the buttons', async ({ page }) => {
  test.skip(isPhone(page), 'a narrow computer window')
  await open(page, (await issueItem(page)).url)
  const key = page.getByTestId('issue-key')
  for (const width of [1100, 1000, 900, 800, 700, 640, 610]) {
    await page.setViewportSize({ width, height: 600 })
    await scrollTo(page, 0)
    await expect(name(page)).toHaveCount(0)
    await scrollTo(page, 400)
    await expect(name(page)).toBeAttached()
    const [k, n] = [await box(key), await box(name(page))]
    expect(n.x, `${width}: the key`).toBeGreaterThanOrEqual(k.x + k.width - 0.5)
    expect(await key.evaluate((el) => el.scrollWidth <= el.clientWidth || getComputedStyle(el).display === 'inline')).toBe(true)
    for (const button of [page.getByRole('button', { name: 'Previous issue' }), page.getByTestId('side-panel-toggle')]) {
      const b = await box(button)
      const sameLine = b.y < n.y + n.height && b.y + b.height > n.y
      if (sameLine) expect(n.x + n.width, `${width}: a button`).toBeLessThanOrEqual(b.x + 0.5)
    }
  }
})

test('Back returns to the same place in the text, and a new visit starts at the top', async ({ page }) => {
  const { org, url, id } = await pageItem(page)
  const other = await createPage(page.request, org, { name: 'The other page', doc: { schemaVersion: 1, content: [...long(40).content, { type: 'paragraph', content: [{ type: 'pageLink', attrs: { pageId: id } }] }] } })
  await open(page, `/o/${org.orgId}/page/${other}`)
  const link = page.getByTestId('editor').getByRole('link', { name: NAME })
  await link.scrollIntoViewIfNeeded()
  const left = await top(content(page))
  expect(left).toBeGreaterThan(200)
  await activate(link)
  await expect(page.getByTestId('page-title')).toHaveText(NAME)
  expect(await top(content(page))).toBe(0)
  await scrollTo(page, 700)
  await page.goBack()
  await expect(page).toHaveURL(new RegExp(other))
  await expect(page.getByTestId('page-title')).toHaveText('The other page')
  await expect.poll(() => top(content(page))).toBe(left)
  await expect(name(page)).toHaveText('The other page')
  await page.goForward()
  await expect(page).toHaveURL(new RegExp(url))
  await expect.poll(() => top(content(page))).toBe(700)
})

test('an issue opened from its parent goes back to the same place in the parent', async ({ page }) => {
  const { org, url, id, create } = await issueItem(page)
  const sub = await create('A sub-issue')
  await cmd(page.request, 'issues.SetParent', { orgId: org.orgId, issueId: sub.id, parentId: id })
  await open(page, url)
  const row = page.getByTestId('sub-issues').getByRole('link', { name: /A sub-issue/ })
  for (const back of [() => page.goBack(), () => leaveIssue(page)]) {
    await row.scrollIntoViewIfNeeded()
    const left = await top(content(page))
    expect(left).toBeGreaterThan(200)
    await activate(row)
    await expect(page.getByTestId('issue-title')).toHaveText('A sub-issue')
    await expect.poll(() => top(content(page))).toBe(0)
    await back()
    await expect(page.getByTestId('issue-title')).toHaveText(NAME)
    await expect.poll(() => top(content(page))).toBe(left)
  }
})

test('a link to a heading lands below the header', async ({ page }) => {
  const heading = uuidv7()
  const { url } = await pageItem(page, {
    backlinks: 1,
    doc: long(40, [{ type: 'heading', attrs: { level: 2, id: heading }, content: [{ type: 'text', text: 'The section' }] }, ...long(40).content]),
  })
  await open(page, `${url}?heading=${heading}`)
  const target = page.getByRole('heading', { name: 'The section' })
  const header = page.getByTestId(isPhone(page) ? 'phone-header' : 'top-bar')
  await expect.poll(async () => {
    const [h, t] = [await box(header), await box(target)]
    return t.y - h.y - h.height
  }).toBeGreaterThanOrEqual(0)
  expect((await box(target)).y - (await box(header)).y).toBeLessThan(140)
  await expect(name(page)).toBeVisible()
})

test('a page for AI shows its banner or its mark at every place, and says it once', async ({ page }) => {
  const { url } = await pageItem(page, { ai: true })
  await open(page, url)
  const banner = page.getByTestId('ai-banner')
  await expect(banner).toBeInViewport({ ratio: 1 })
  await expect(mark(page)).toHaveCount(0)
  const header = page.getByTestId(isPhone(page) ? 'phone-header' : 'top-bar')
  const height = (await box(header)).height
  for (const y of [6, 12, 16, 18, 22, 28, 34, 60, 120, 400, 99_999]) {
    await scrollTo(page, y)
    await expect.poll(async () => {
      const half = await banner.evaluate((el) => el.getBoundingClientRect().top + 17 >= document.getElementById('content')!.getBoundingClientRect().top)
      return half || (await mark(page).isVisible())
    }, `at ${y}`).toBe(true)
    expect((await box(header)).height).toBe(height)
  }
  await expect(mark(page)).toBeInViewport({ ratio: 1 })
  const size = await box(mark(page))
  expect([size.width, size.height].map(Math.round)).toEqual(test.info().project.use.hasTouch ? [44, 44] : [28, 28])
  // It is in the row, beside the name and over nothing.
  const shown = await box(name(page))
  expect(isPhone(page) ? shown.x + shown.width <= size.x + 0.5 : size.x + size.width <= shown.x).toBe(true)
  // No scroll says the tag again.
  await expect(page.getByTestId('announcer')).not.toContainText('AI')
  await expect(page.getByRole('note')).toHaveCount(1)

  await activate(mark(page))
  const note = page.getByRole('dialog', { name: 'AI tag' })
  await expect(note).toHaveText('Only AI is expected to change this page.Tagged by root')
  await expect(note).toBeInViewport({ ratio: 1 })
  await page.keyboard.press('Escape')
  await expect(note).toHaveCount(0)
  await expect(mark(page)).toBeFocused()
  await scrollTo(page, 0)
  await expect(mark(page)).toHaveCount(0)
  await expect(banner).toBeInViewport({ ratio: 1 })
  // The focus it had is not lost.
  await expect(content(page)).toBeFocused()
})

test('a page without the AI tag shows no banner and no mark', async ({ page }) => {
  await open(page, (await pageItem(page)).url)
  await scrollTo(page, 400)
  await expect(name(page)).toBeVisible()
  await expect(mark(page)).toHaveCount(0)
  await expect(page.getByTestId('ai-banner')).toHaveCount(0)
})

test('a short page for AI doesn’t scroll for its banner, also with a long right column', async ({ page }) => {
  chromiumOnly(page, 'scroll-driven animation')
  test.skip(isPhone(page), 'one scroll on the phone')
  await page.setViewportSize({ width: 1280, height: 720 })
  await open(page, (await pageItem(page, { ai: true, doc: long(1), backlinks: 12 })).url)
  await expect(page.getByTestId('backlink-page')).toHaveCount(12)
  await expect(column(page)).toHaveAttribute('data-scrolls', 'true')
  await expect.poll(() => content(page).evaluate((el) => el.scrollHeight - el.clientHeight)).toBe(0)
  await column(page).evaluate((el) => (el.scrollTop = el.scrollHeight))
  await expect(page.getByTestId('backlink-page').last()).toBeInViewport({ ratio: 1 })
})

test('the comment box stays at the bottom of an issue on the computer, over no text', async ({ page }) => {
  test.skip(isPhone(page), 'item-looks.spec.ts has the phone')
  const { url } = await issueItem(page)
  await open(page, url)
  const composer = page.getByTestId('comment-composer')
  const atBottom = async () => {
    const [c, b] = [await box(composer), await box(content(page))]
    return Math.round(b.y + b.height - c.y - c.height)
  }
  await expect.poll(atBottom).toBe(0)
  expect((await box(page.getByTestId('composer-field'))).height).toBe(test.info().project.use.hasTouch ? 44 : 40)
  await expect(page.getByTestId('comment-post')).toBeHidden()
  await scrollTo(page, 99_999)
  await expect.poll(atBottom).toBe(0)
  const last = await box(page.getByTestId('timeline-event').last())
  expect(last.y + last.height).toBeLessThanOrEqual((await box(composer)).y)
  await activate(page.getByRole('textbox', { name: 'Write a comment' }))
  await expect(page.getByTestId('comment-post')).toBeVisible()
  await expect.poll(atBottom).toBe(0)
})

test('reaching the header by keyboard keeps the place in the text', async ({ page }) => {
  test.skip(isPhone(page), 'a keyboard')
  const { url } = await pageItem(page, { ai: true })
  await open(page, url)
  await scrollTo(page, 900)
  await expect(mark(page)).toBeVisible()
  const toggle = page.getByTestId('item-actions').getByRole('button').first()
  for (const control of [mark(page), toggle]) {
    await control.focus()
    expect(await settled(content(page))).toBe(900)
    await page.keyboard.press('Shift+Tab')
    expect(await settled(content(page))).toBe(900)
    await page.keyboard.press('Tab')
    await expect(control).toBeFocused()
    expect(await settled(content(page))).toBe(900)
  }
})
