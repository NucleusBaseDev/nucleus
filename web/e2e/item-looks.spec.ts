import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, enterEdit, isPhone, isolatedOrg, itemAction, withIds, type Doc } from './kb-helpers.ts'
import { activate, chromiumOnly, expect, routedTest, test } from './test.ts'

// FEN-263 to FEN-265, FEN-267, FEN-269: how an issue and a page look, on the phone first.

const PHONE = { width: 390, height: 844 }
const paragraphs = (n: number): Doc => ({
  schemaVersion: 1,
  content: Array.from({ length: n }, (_, i) => ({ type: 'paragraph', content: [{ type: 'text', text: `Line ${i}` }] })),
})
const box = async (l: Locator) => (await l.boundingBox())!
const content = (page: Page) => page.locator('#content')

/** Issues of a project of their own workspace. */
async function setUp(page: Page, descriptions: (Doc | undefined)[]) {
  const org = await isolatedOrg(page.request, 'Item looks')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Looks', keyPrefix: 'LOOK' })
  const urls: string[] = []
  for (const [n, description] of descriptions.entries()) {
    const { key } = await cmd<{ key: string }>(page.request, 'issues.CreateIssue', {
      orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: `Issue ${n}`, ...(description ? { description: withIds(description) } : {}),
    })
    urls.push(`/o/${org.orgId}/issue/${key}`)
  }
  return { org, urls }
}

async function open(page: Page, url: string) {
  await page.goto(url)
  await expect(page.getByTestId('editor')).toBeVisible()
}

const copyItem = (page: Page) => page.getByRole('button', { name: 'Copy for agent', exact: true })

/** These share one line inside the screen, in this order, none over another. */
async function oneLine(page: Page, parts: Locator[]) {
  const boxes = await Promise.all(parts.map(box))
  const middle = boxes[0].y + boxes[0].height / 2
  for (const [i, b] of boxes.entries()) {
    expect(Math.abs(b.y + b.height / 2 - middle), `part ${i}`).toBeLessThan(2)
    if (i) expect(b.x, `part ${i}`).toBeGreaterThanOrEqual(boxes[i - 1].x + boxes[i - 1].width - 0.5)
  }
  expect(boxes.at(-1)!.x + boxes.at(-1)!.width).toBeLessThanOrEqual(page.viewportSize()!.width)
  expect((await box(page.getByTestId('phone-header'))).height).toBeLessThanOrEqual(56)
}

for (const width of [390, 320]) {
  test(`phone, ${width} wide: an issue has one line over its status, key and title`, async ({ page }) => {
    await page.setViewportSize({ ...PHONE, width })
    const { urls } = await setUp(page, [paragraphs(40), undefined])
    await open(page, urls[0])
    const back = [page.getByTestId('item-back'), page.getByTestId('issue-key')]
    const end = [copyItem(page), page.getByTestId('item-more')]
    await oneLine(page, [...back, page.getByTestId('save-status'), ...end])
    // Under it the status with the next step, one row of two buttons, then the title, with nothing else between.
    const [bar, status, title] = [await box(page.getByTestId('phone-header')), await box(page.getByTestId('status-step')), await box(page.getByTestId('issue-title'))]
    expect(status.y).toBeGreaterThanOrEqual(bar.y + bar.height)
    expect(status.y - (bar.y + bar.height)).toBeLessThan(24)
    expect(status.height).toBeCloseTo(44, 0)
    expect(title.y).toBeGreaterThanOrEqual(status.y + status.height)
    expect(title.y - (status.y + status.height)).toBeLessThan(24)
    // The line stays while the issue scrolls, with the title under the key, and Done is on it while editing.
    await content(page).evaluate((el) => (el.scrollTop = 400))
    const [key, name] = [page.getByTestId('issue-key'), page.getByTestId('phone-header').locator('[data-item-name]')]
    await expect(name).toBeVisible()
    // Its touch area reaches over the key; its text is the line at the end of it.
    expect((await box(name)).y + (await box(name)).height).toBeGreaterThanOrEqual((await box(key)).y + (await box(key)).height + 16)
    expect(await box(page.getByTestId('phone-header'))).toEqual(bar)
    await enterEdit(page)
    await oneLine(page, [back[0], page.getByTestId('save-status'), end[0], page.getByRole('button', { name: 'Done' }), end[1]])
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  })

  test(`phone, ${width} wide: a page has one line with its path`, async ({ page }) => {
    await page.setViewportSize({ ...PHONE, width })
    const { org } = await setUp(page, [])
    await open(page, `/o/${org.orgId}/page/${await createPage(page.request, org)}`)
    const end = [copyItem(page), page.getByTestId('item-more')]
    const start = [page.getByTestId('item-back'), page.getByTestId('kb-path'), page.getByTestId('save-status')]
    await oneLine(page, [...start, ...end])
    await enterEdit(page)
    await oneLine(page, [...start, end[0], page.getByRole('button', { name: 'Done' }), end[1]])
  })
}

routedTest('phone: saving is a dot, and trouble says what it is under the line', async ({ page }) => {
  chromiumOnly(page, 'route abort of keepalive requests')
  await page.setViewportSize(PHONE)
  const { org, urls } = await setUp(page, [undefined])
  const pid = await createPage(page.request, org)
  for (const [url, write] of [[urls[0], 'issues.UpdateDescription'], [`/o/${org.orgId}/page/${pid}`, 'kb.UpdatePageContent']]) {
    await open(page, url)
    const status = page.getByTestId('save-status')
    await expect(status).toHaveText(/^Saved/)
    expect((await box(status)).width).toBeLessThan(24)
    await page.route(`**/api/v1/cmd/${write}`, (r) => r.abort())
    await enterEdit(page)
    await page.keyboard.type('no network')
    await expect(status).toHaveText('Offline — will retry', { timeout: 10_000 })
    await expect(page.getByTestId('announcer')).toHaveText('Offline — will retry')
    const words = await box(status.getByText('Offline — will retry'))
    expect(words.width).toBeGreaterThan(80)
    expect(words.y).toBeGreaterThanOrEqual((await box(page.getByTestId('item-more'))).y + 40)
    await page.unroute(`**/api/v1/cmd/${write}`)
    await expect(status).toHaveText(/^Saved/, { timeout: 20_000 })
    // A saved version is news: its words show for a moment.
    await activate(await itemAction(page, 'save-version'))
    expect((await box(status.getByText('Version 1 saved'))).width).toBeGreaterThan(80)
  }
})

test('phone: History from the menu brings its panel into view', async ({ page }) => {
  await page.setViewportSize(PHONE)
  const { org, urls } = await setUp(page, [paragraphs(40)])
  for (const url of [urls[0], `/o/${org.orgId}/page/${await createPage(page.request, org, { doc: paragraphs(40) })}`]) {
    await open(page, url)
    await activate(await itemAction(page, 'history-toggle'))
    await expect(page.getByTestId('history-close')).toBeInViewport()
  }
})

test('phone: the comment box is at the bottom from the start, one line until it is used', async ({ page }) => {
  await page.setViewportSize(PHONE)
  const { urls } = await setUp(page, [undefined, paragraphs(60)])
  const composer = page.getByTestId('comment-composer')
  const tabs = page.getByRole('navigation', { name: 'Main' })
  const atBottom = async () => {
    await expect.poll(async () => {
      const [c, t] = [await box(composer), await box(tabs)]
      return Math.abs(Math.round(c.y + c.height - t.y))
    }).toBe(0)
  }
  for (const url of urls) {
    await open(page, url)
    await atBottom()
    expect((await box(composer)).height).toBeLessThanOrEqual(64)
    await expect(page.getByTestId('comment-post')).toBeHidden()
    // At the end of the issue nothing is left behind it.
    const last = page.getByTestId('timeline-event').last()
    await expect(last).toBeAttached()
    await content(page).evaluate((el) => (el.scrollTop = el.scrollHeight))
    await atBottom()
    expect((await box(last)).y + (await box(last)).height).toBeLessThanOrEqual((await box(composer)).y)
  }
  // A target is scrolled to above it, not behind it.
  // Focus scrolls only once, so try again while the content above is still arriving.
  await expect(async () => {
    await content(page).evaluate((el) => {
      ;(document.activeElement as HTMLElement | null)?.blur()
      el.scrollTop = 0
    })
    await page.getByTestId('add-sub-issue').focus()
    const target = await box(page.getByTestId('add-sub-issue'))
    expect(target.y + target.height).toBeLessThanOrEqual((await box(composer)).y)
  }).toPass()

  // Writing keeps the issue where it is, and the box grows upwards to about ten lines.
  await content(page).evaluate((el) => (el.scrollTop = 200))
  // At its place on the screen: Playwright's own tap scrolls the page to what it taps first.
  const field = await box(page.getByTestId('composer-field'))
  const middle = [field.x + field.width / 2, field.y + field.height / 2] as const
  await (test.info().project.use.hasTouch ? page.touchscreen.tap(...middle) : page.mouse.click(...middle))
  await expect(page.getByRole('textbox', { name: 'Write a comment' })).toBeFocused()
  await expect(page.getByTestId('comment-post')).toBeVisible()
  for (let i = 0; i < 14; i++) {
    await page.keyboard.type('More')
    await page.keyboard.press('Enter')
  }
  expect(await content(page).evaluate((el) => el.scrollTop)).toBe(200)
  await atBottom()
  const grown = await box(composer)
  expect(grown.height).toBeGreaterThan(200)
  expect(grown.height).toBeLessThan(300)
})

test('phone: the comment box leaves the text being edited alone', async ({ page }) => {
  await page.setViewportSize(PHONE)
  const { urls } = await setUp(page, [paragraphs(60)])
  await open(page, urls[0])
  await enterEdit(page)
  await expect(page.getByTestId('comment-composer')).not.toBeInViewport()
  await activate(page.getByRole('button', { name: 'Done' }))
  await expect(page.getByTestId('comment-composer')).toBeInViewport()
})

test('an empty description is one line that invites to write it, by tap or keyboard', async ({ page }) => {
  const { urls } = await setUp(page, [undefined, undefined, paragraphs(1)])
  const invite = page.getByRole('button', { name: 'Add a description' })
  const editor = page.getByTestId('editor')
  await open(page, urls[2])
  await expect(invite).toHaveCount(0)
  await open(page, urls[0])
  expect((await box(page.getByTestId('add-line'))).y - (await box(invite)).y).toBeLessThan(90)
  expect((await box(invite)).height).toBeGreaterThanOrEqual(44)
  await activate(invite)
  await expect(editor).toBeFocused()
  await page.keyboard.type('Now it has one')
  await activate(page.getByRole('button', { name: 'Done' }))
  await expect(editor).toHaveText('Now it has one')
  await expect(invite).toHaveCount(0)
  await open(page, urls[1])
  await invite.focus()
  await page.keyboard.press('Enter')
  await expect(editor).toBeFocused()
  await expect(editor.locator('p')).toHaveCount(1)
  await page.keyboard.press('Escape')
  await expect(invite).toBeVisible()
})

test('Sub-issue, Link issue and Link page look like light links', async ({ page }) => {
  const { urls } = await setUp(page, [undefined])
  await open(page, urls[0])
  for (const id of ['add-sub-issue', 'link-issue', 'link-page']) {
    const button = page.getByTestId(id)
    await expect(button).toHaveCSS('box-shadow', 'none')
    await expect(button).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
    // The accent, as the other text links.
    const [color, accent] = await button.evaluate((el) => {
      const probe = document.body.appendChild(document.createElement('i'))
      probe.style.color = 'var(--accent-text)'
      const accent = getComputedStyle(probe).color
      probe.remove()
      return [getComputedStyle(el).color, accent]
    })
    expect(color).toBe(accent)
    if (isPhone(page)) expect((await box(button)).height).toBeGreaterThanOrEqual(44)
  }
})

test('phone: the pickers open over the pinned comment box', async ({ page }) => {
  await page.setViewportSize(PHONE)
  const { urls } = await setUp(page, [undefined])
  await open(page, urls[0])
  for (const id of ['link-issue', 'link-page']) {
    await activate(page.getByTestId(id))
    // A link to an issue asks for its relation first.
    if (id === 'link-issue') await activate(page.getByRole('menuitemradio').first())
    // The picker's panel, the box around its focused field, stacks above the comment box.
    await expect.poll(() => page.getByTestId('comment-composer').evaluate((composer) => {
      for (let el = document.activeElement; el && el !== document.body; el = el.parentElement) {
        if (getComputedStyle(el).position === 'absolute') return Number(getComputedStyle(el).zIndex) - Number(getComputedStyle(composer).zIndex)
      }
      return null
    }), id).toBeGreaterThan(0)
    await page.keyboard.press('Escape')
  }
})

test('every line of a long title has the same colors, while it is edited too', async ({ page }) => {
  const { org, urls } = await setUp(page, [undefined])
  const name = 'Replace the kitchen gutter before winter arrives'
  const pageId = await createPage(page.request, org, { name })
  /** The gradient is one line tall and repeats: each line gets the whole of it. */
  const repeats = (title: Locator) => title.evaluate((el) => {
    const s = getComputedStyle(el)
    return { size: s.backgroundSize, repeat: s.backgroundRepeat, clip: s.backgroundClip, color: s.color, line: s.lineHeight }
  })
  const check = async (title: Locator) => {
    const { size, repeat, clip, color, line } = await repeats(title)
    expect({ repeat, clip, color }).toEqual({ repeat: 'repeat-y', clip: 'text', color: 'rgba(0, 0, 0, 0)' })
    expect(size).toMatch(/^100% [\d.]+px$/)
    expect(Math.abs(parseFloat(size.slice(5)) - parseFloat(line))).toBeLessThan(0.1)
  }
  await open(page, urls[0])
  await check(page.getByTestId('issue-title'))
  await open(page, `/o/${org.orgId}/page/${pageId}`)
  await check(page.getByTestId('page-title').getByText(name))
  await enterEdit(page)
  const field = page.getByRole('textbox', { name: 'Page name' })
  await field.focus()
  await check(field)
})
