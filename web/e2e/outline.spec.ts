import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, enterEdit, isolatedOrg, isPhone, readPage, withIds, type Doc, type DocNode, type Org } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

// "On this page": a page's headings, in its right column and in its "⋯" menu.

const text = (value: string): DocNode => ({ type: 'text', text: value })
const para = (value: string): DocNode => ({ type: 'paragraph', content: [text(value)] })
const lines = (n: number) => Array.from({ length: n }, (_, i) => para(`Line ${i}`))
const heading = (level: number, name: string, id = uuidv7()): DocNode => ({ type: 'heading', attrs: { level, id }, content: [text(name)] })
const doc = (...content: DocNode[]): Doc => withIds({ schemaVersion: 1, content })

const IDS = { first: uuidv7(), part: uuidv7(), second: uuidv7(), last: uuidv7() }
/** Two sections longer than the window, and a last one of a line. */
const PLAN = () => doc(
  para('Before any heading'),
  heading(2, 'First', IDS.first), ...lines(30),
  heading(3, 'A part', IDS.part), ...lines(30),
  heading(2, 'Second', IDS.second), ...lines(30),
  heading(2, 'Last', IDS.last), para('The end'),
)

const content = (page: Page) => page.locator('#content')
const column = (page: Page) => page.getByTestId('page-outline')
const list = (page: Page) => page.getByTestId('outline-list')
const marked = (page: Page) => list(page).locator('[aria-current="location"]')
const entry = (page: Page, name: string) => list(page).getByRole('link', { name, exact: true })
const inText = (page: Page, name: string) => page.getByTestId('editor').getByRole('heading', { name, exact: true, includeHidden: true })
const header = (page: Page) => page.getByTestId(isPhone(page) ? 'phone-header' : 'top-bar')
const box = async (l: Locator) => (await l.boundingBox())!
const scrollTo = (page: Page, y: number) => content(page).evaluate((el, to) => (el.scrollTop = to), y)
const scrolled = (page: Page) => content(page).evaluate((el) => Math.round(el.scrollTop))

async function open(page: Page, content = PLAN(), search = '') {
  const org = await isolatedOrg(page.request, 'Outline')
  const id = await createPage(page.request, org, { name: 'The plan', doc: content })
  await page.goto(`/o/${org.orgId}/page/${id}${search}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  return { org, id }
}

/** The list, opened from the menu where the right column doesn't have it. */
async function openList(page: Page) {
  await activate(page.getByTestId('item-more'))
  await activate(page.getByTestId('outline-open'))
  await expect(page.getByRole('dialog', { name: 'On this page' })).toBeVisible()
}

/** Just below the header, not under it. */
async function expectLanded(page: Page, name: string) {
  await expect.poll(async () => {
    const [h, t] = [await box(header(page)), await box(inText(page, name))]
    const below = t.y - h.y - h.height
    return below >= 0 && below < 60
  }, `${name} is below the header`).toBe(true)
}

async function saveElsewhere(page: Page, org: Org, pageId: string, next: Doc) {
  await cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId, content: next, baseContentRevision: (await readPage(page.request, org, pageId)).contentRevision })
}

test.describe('in the right column', () => {
  test.skip(({ page }) => isPhone(page), 'the phone has it in the menu')

  test('it lists the headings by level above the backlinks, from three on', async ({ page }) => {
    const { org } = await open(page)
    await expect(column(page).getByRole('heading', { name: 'On this page' })).toBeVisible()
    await expect(list(page).getByRole('link')).toHaveText(['First', 'A part', 'Second', 'Last'])
    await expect(entry(page, 'First')).toHaveAttribute('data-depth', '0')
    await expect(entry(page, 'A part')).toHaveAttribute('data-depth', '1')
    // To a screen reader, a list in the item of the heading above.
    await expect(list(page).getByRole('listitem').filter({ hasText: 'First' }).getByRole('list').getByRole('link')).toHaveText(['A part'])
    expect((await box(column(page))).y).toBeLessThan((await box(page.getByTestId('backlinks'))).y)
    // It is there once: not in the menu too.
    await activate(page.getByTestId('item-more'))
    await expect(page.getByRole('menuitem').first()).toBeVisible()
    await expect(page.getByTestId('outline-open')).toHaveCount(0)

    const short = await createPage(page.request, org, { doc: doc(heading(2, 'One'), heading(2, 'Two')) })
    await page.goto(`/o/${org.orgId}/page/${short}`)
    await expect(page.getByTestId('backlinks')).toBeVisible()
    await expect(inText(page, 'Two')).toBeVisible()
    await expect(column(page)).toHaveCount(0)
  })

  test('the marked heading follows the scrolling down and up, to a short last section', async ({ page }) => {
    await open(page)
    await expect(marked(page)).toHaveText('First')
    const end = await content(page).evaluate((el) => el.scrollHeight - el.clientHeight)
    /** What is marked on the way, each once. */
    const pass = async (places: number[]) => {
      const seen: string[] = []
      for (const y of places) {
        await scrollTo(page, y)
        await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
        const now = (await marked(page).textContent())!
        if (seen.at(-1) !== now) seen.push(now)
      }
      return seen
    }
    const down = [...Array.from({ length: Math.ceil(end / 50) }, (_, n) => n * 50), end]
    expect(await pass(down)).toEqual(['First', 'A part', 'Second', 'Last'])
    expect(await pass(down.toReversed())).toEqual(['Last', 'Second', 'A part', 'First'])
    await expect(marked(page)).toHaveCount(1)
  })

  test('a chosen heading lands below the header, is marked and is in the address; Back returns', async ({ page }) => {
    const { id } = await open(page)
    await scrollTo(page, 120)
    await entry(page, 'Second').click()
    await expectLanded(page, 'Second')
    await expect(marked(page)).toHaveText('Second')
    await expect(page).toHaveURL(new RegExp(`/page/${id}\\?heading=${IDS.second}$`))
    // Chosen again after scrolling on, with the address as it is.
    await scrollTo(page, 0)
    await expect(marked(page)).toHaveText('First')
    await entry(page, 'Second').click()
    await expectLanded(page, 'Second')
    // The last section is too short to get to the top: it is the marked one all the same.
    await entry(page, 'Last').click()
    await expect(inText(page, 'Last')).toBeInViewport()
    await expect(marked(page)).toHaveText('Last')
    await page.goBack()
    await expect(page).toHaveURL(new RegExp(IDS.second))
    await page.goBack()
    await expect(page).not.toHaveURL(/heading=/)
    await expect.poll(() => scrolled(page)).toBe(120)
    // The address opens the page there.
    await page.goto(`${page.url()}?heading=${IDS.second}`)
    await expectLanded(page, 'Second')
    await expect(marked(page)).toHaveText('Second')
  })

  test('it follows typing at once, before it is saved', async ({ page }) => {
    await open(page, doc(heading(2, 'One'), heading(2, 'Two'), para('Body')))
    await expect(column(page)).toHaveCount(0)
    await enterEdit(page)
    await page.route('**/api/v1/cmd/kb.UpdatePageContent', () => {})
    await page.getByTestId('editor').getByText('Body').click()
    await page.keyboard.press('End')
    await page.keyboard.press('Enter')
    await page.keyboard.type('## Three')
    await expect(list(page).getByRole('link')).toHaveText(['One', 'Two', 'Three'])
    await page.keyboard.type(' and more')
    await expect(entry(page, 'Three and more')).toBeVisible()
  })

  test('it follows a change made by someone else as soon as the page shows it', async ({ page }) => {
    const { org, id } = await open(page)
    await expect(list(page).getByRole('link')).toHaveCount(4)
    await saveElsewhere(page, org, id, doc(heading(2, 'Renamed'), para('x'), heading(2, 'Kept'), heading(3, 'Under it')))
    // An open page offers the change; until it is taken, text and outline stay as they are together.
    await page.getByTestId('stale-notice').getByRole('button', { name: 'Reload' }).click()
    await expect(inText(page, 'Renamed')).toBeVisible()
    await expect(list(page).getByRole('link')).toHaveText(['Renamed', 'Kept', 'Under it'])
  })

  test('taking someone else’s change doesn’t go back to the chosen heading after scrolling on', async ({ page }) => {
    const { org, id } = await open(page)
    await entry(page, 'Second').click()
    await expectLanded(page, 'Second')
    await scrollTo(page, 200)
    await expect(marked(page)).toHaveText('First')
    await saveElsewhere(page, org, id, doc(...PLAN().content, para('Added elsewhere')))
    const reload = page.getByTestId('stale-notice').getByRole('button', { name: 'Reload' })
    await expect(reload).toBeVisible()
    await reload.click()
    await expect(page.getByTestId('editor').getByText('Added elsewhere')).toBeVisible()
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
    await expect(marked(page)).toHaveText('First')
    await expect(inText(page, 'Second')).not.toBeInViewport()
  })

  test('a chosen heading stays the marked one when something above it grows', async ({ page }) => {
    await open(page, doc(heading(2, 'Start'), ...lines(60), heading(2, 'Short one'), para('x'), heading(2, 'Short two'), para('x'), heading(2, 'Short three'), para('x')))
    await entry(page, 'Short one').click()
    await expect(marked(page)).toHaveText('Short one')
    const before = await scrolled(page)
    // As an image does that arrives late.
    await page.getByTestId('page-meta').evaluate((el) => (el.style.paddingBottom = '300px'))
    await expect.poll(() => scrolled(page)).toBeGreaterThan(before + 200)
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
    await expect(marked(page)).toHaveText('Short one')
  })

  test('a long outline scrolls on its own and keeps the marked heading in view', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 600 })
    await open(page, doc(...Array.from({ length: 40 }, (_, n) => [heading(2, `Section ${n}`), ...lines(8)]).flat()))
    await expect(list(page)).toHaveAttribute('data-scrolls', 'true')
    await expect(page.getByTestId('backlinks')).toBeInViewport()
    const inView = async () => {
      const [l, m] = [await box(list(page)), await box(marked(page))]
      return m.y >= l.y - 0.5 && m.y + m.height <= l.y + l.height + 0.5
    }
    const end = await content(page).evaluate((el) => el.scrollHeight - el.clientHeight)
    for (const part of [0.3, 0.7, 1, 0.5, 0]) {
      const before = await marked(page).textContent()
      await scrollTo(page, end * part)
      if (part > 0) await expect(marked(page)).not.toHaveText(before!)
      else await expect(marked(page)).toHaveText('Section 0')
      await expect.poll(inView, `at ${part}`).toBe(true)
    }
    // Its own scrolling moves neither the text nor the column around it.
    const l = await box(list(page))
    await page.mouse.move(l.x + 40, l.y + 40)
    await page.mouse.wheel(0, 200)
    await expect.poll(() => list(page).evaluate((el) => el.scrollTop)).toBe(200)
    await page.mouse.wheel(0, 9000)
    await page.mouse.wheel(0, 300)
    expect([await scrolled(page), await page.getByTestId('side-scroll').evaluate((el) => el.scrollTop)]).toEqual([0, 0])
  })

  test('by keyboard, Enter goes to the heading, and the keys go on from there', async ({ page }) => {
    await open(page)
    await entry(page, 'A part').focus()
    await page.keyboard.press('Tab')
    await expect(entry(page, 'Second')).toBeFocused()
    await page.keyboard.press('Enter')
    await expectLanded(page, 'Second')
    await expect(inText(page, 'Second')).toBeFocused()
    await page.getByTestId('editor').click()
    await expect(inText(page, 'Second')).not.toHaveAttribute('tabindex')
    // While editing, the caret goes there.
    await enterEdit(page)
    await entry(page, 'A part').click()
    await expectLanded(page, 'A part')
    await expect(page.getByTestId('editor')).toBeFocused()
    await page.keyboard.type('Now ')
    await expect(entry(page, 'Now A part')).toBeVisible()
  })

  test('with the column hidden, showing History or below the text, the list opens from the menu', async ({ page }) => {
    await open(page)
    await expect(column(page)).toBeVisible()
    await page.getByRole('button', { name: 'Hide side panel' }).click()
    await expect(column(page)).toHaveCount(0)
    await openList(page)
    await expect(marked(page)).toHaveText('First')
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('item-more')).toBeFocused()
    await page.getByRole('button', { name: 'Show side panel' }).click()
    await page.getByTestId('history-toggle').click()
    await openList(page)
    await page.keyboard.press('Escape')
    await page.getByTestId('history-toggle').click()
    await expect(column(page)).toBeVisible()
    // A tablet.
    await page.setViewportSize({ width: 820, height: 1100 })
    await expect(column(page)).toHaveCount(0)
    await openList(page)
    await entry(page, 'Second').click()
    await expectLanded(page, 'Second')
  })
})

test('a heading in a closed toggle opens it first, from the list and from its address', async ({ page }) => {
  const [inner, outer] = [uuidv7(), uuidv7()]
  const toggle = (name: string, ...body: DocNode[]): DocNode => ({ type: 'toggle', content: [{ type: 'toggleSummary', content: [text(name)] }, ...body] })
  const folded = doc(heading(2, 'Top'), ...lines(30), toggle('Outside', heading(3, 'Folded', outer), toggle('Inside', ...lines(3), heading(4, 'Deep', inner))), ...lines(40), heading(2, 'End'))
  const { org, id } = await open(page, folded)
  await expect(inText(page, 'Deep')).toBeHidden()
  if (isPhone(page)) await openList(page)
  await activate(entry(page, 'Deep'))
  await expect(inText(page, 'Deep')).toBeVisible()
  await expectLanded(page, 'Deep')
  await expect(page.getByRole('button', { name: 'Toggle Outside' })).toHaveAttribute('aria-expanded', 'true')
  // Closed by hand, it opens again.
  await activate(page.getByRole('button', { name: 'Toggle Inside' }))
  await expect(inText(page, 'Deep')).toBeHidden()
  if (isPhone(page)) await openList(page)
  await activate(entry(page, 'Deep'))
  await expect(inText(page, 'Deep')).toBeVisible()
  await page.goto('about:blank')
  await page.goto(`/o/${org.orgId}/page/${id}?heading=${outer}`)
  await expect(inText(page, 'Folded')).toBeVisible()
  await expectLanded(page, 'Folded')
})

test('on the phone the list is a sheet from the ⋯ menu', async ({ page }) => {
  test.skip(!isPhone(page), 'the phone')
  await open(page)
  await expect(column(page)).toHaveCount(0)
  await scrollTo(page, 900)
  await openList(page)
  const sheet = page.getByTestId('outline-dialog')
  await expect(sheet).toBeInViewport({ ratio: 1 })
  expect(Math.round((await box(sheet)).y + (await box(sheet)).height)).toBe(page.viewportSize()!.height)
  for (const link of await list(page).getByRole('link').all()) expect((await box(link)).height).toBeGreaterThanOrEqual(44)
  await expect(marked(page)).toHaveCount(1)
  await activate(entry(page, 'Second'))
  await expect(sheet).toHaveCount(0)
  await expectLanded(page, 'Second')
  await expect(page).toHaveURL(new RegExp(`heading=${IDS.second}`))
  await expect(inText(page, 'Second')).toBeFocused()
  await openList(page)
  await expect(marked(page)).toHaveText('Second')
  await activate(sheet.getByRole('button', { name: 'Close' }))
  await expect(page.getByTestId('item-more')).toBeFocused()
})
