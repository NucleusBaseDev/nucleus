import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, enterEdit, isolatedOrg, openAdd, openAttributes, showAs, uniq, type Doc, type DocNode } from './kb-helpers.ts'
import { KNOWN } from './a11yKnown.ts'
import { activate, chromiumOnly, expect, test } from './test.ts'

// From 600 to 1,024px the rail and the right column start hidden and open over
// the content, and what is typed stays when the window gets wider or narrower.

const TABLET = { width: 834, height: 1112 }
const WIDE = { width: 1280, height: 900 }
const PHONE = { width: 390, height: 844 }

const line = (text: string): DocNode => ({ type: 'paragraph', content: [{ type: 'text', text }] })
const heading = (text: string): DocNode => ({ type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text }] })
const LONG: Doc = {
  schemaVersion: 1,
  content: [
    heading('First part'),
    ...Array.from({ length: 30 }, (_, i) => line(`Line ${i + 1} is long enough to take more than one line of a phone, so that it wraps differently at every width.`)),
    heading('Second part'),
    heading('A part of it'),
    ...Array.from({ length: 30 }, (_, i) => line(`Line ${i + 31} is long enough to take more than one line of a phone, so that it wraps differently at every width.`)),
  ],
}
const withIds = (doc: Doc) => ({ ...doc, content: doc.content.map((n) => ({ ...n, attrs: { ...n.attrs, id: uuidv7() } })) })

test.beforeEach(({ page }) => page.setViewportSize(TABLET))

async function setUp(page: Page) {
  const org = await isolatedOrg(page.request, 'Tablet')
  const inOrg = { orgId: org.orgId }
  // A member, for root has nothing due: Today has its field only where something is.
  const [me, username, password] = [uuidv7(), uniq('tablet').replace(' ', '-'), 'member password 1234']
  await cmd(page.request, 'org.CreateUser', { userId: me, username, password })
  await cmd(page.request, 'org.GrantRole', { ...inOrg, userId: me, resourceKind: 'org', resourceId: org.orgId, role: 'admin' })
  expect((await page.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password } } })).ok()).toBe(true)
  const web = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { ...inOrg, workspaceId: org.wsId, projectId: uuidv7(), name: 'Website of the garden', keyPrefix: 'WEB' })
  const create = (title: string, extra: object = {}) => cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { ...inOrg, projectId: web.id, issueId: uuidv7(), title, ...extra })
  const issue = await create('Paint the shed before the rain of the autumn comes', { description: withIds(LONG) })
  const lawn = await create('Mow the lawn')
  await cmd(page.request, 'issues.SetAssignee', { ...inOrg, issueId: lawn.id, assigneeId: me })
  await cmd(page.request, 'issues.SetDueDate', { ...inOrg, issueId: lawn.id, dueDate: '2026-01-05' })
  const pageId = await createPage(page.request, org, { name: 'Build order of the garden', doc: LONG })
  const o = `/o/${org.orgId}`
  const w = `${o}/w/${org.wsId}`
  return {
    org, web, issue, pageId, create,
    screens: {
      Today: `${w}/today`, List: `${o}/p/WEB`, Board: `${o}/p/WEB`, Issue: `${o}/issue/${issue.key}`, Page: `${o}/page/${pageId}`,
      Search: `${o}/search?q=the`, Activity: `${w}/activity`, Settings: `/settings/general?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    },
  }
}

async function visit(page: Page, name: string, url: string) {
  await page.goto(url)
  if (name === 'Board' || name === 'List') await showAs(page, name)
  if (name === 'Issue' || name === 'Page') await expect(page.getByTestId('editor')).toBeVisible()
  else await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible()
}

const content = (page: Page) => page.locator('#content')
const PANELS = {
  rail: { name: 'Navigation', toggle: 'navigation-panel-toggle', close: 'navigation-panel-close', key: '[' },
  column: { name: 'Side panel', toggle: 'side-panel-toggle', close: 'side-panel-close', key: ']' },
} as const
type Panel = keyof typeof PANELS
const panel = (page: Page, which: Panel) => page.getByRole('dialog', { name: PANELS[which].name, exact: true })
const toggle = (page: Page, which: Panel) => page.getByTestId(PANELS[which].toggle)
const rail = (page: Page) => page.getByRole('navigation', { name: 'Workspace' })

async function openPanel(page: Page, which: Panel) {
  await activate(toggle(page, which))
  await expect(panel(page, which)).toBeVisible()
}

async function tapContent(page: Page, x: number, y: number) {
  if (test.info().project.use.hasTouch) await page.touchscreen.tap(x, y)
  else await page.mouse.click(x, y)
}

for (const which of ['rail', 'column'] as const) {
  test(`the ${which} starts hidden, opens over the content, and closes with its button, Escape or a tap outside`, async ({ page }) => {
    const { screens } = await setUp(page)
    await visit(page, 'Issue', screens.Issue)
    const width = async () => (await content(page).boundingBox())!.width
    const before = await width()
    expect(before).toBe(TABLET.width - 24)
    await expect(panel(page, which)).toHaveCount(0)
    await expect(toggle(page, which)).toHaveAttribute('aria-expanded', 'false')
    for (const how of ['button', 'Escape', 'outside', 'key'] as const) {
      await test.step(how, async () => {
        if (how === 'key') await page.keyboard.press(PANELS[which].key)
        else await openPanel(page, which)
        await expect(panel(page, which)).toHaveAttribute('aria-modal', 'true')
        expect(await width()).toBe(before)
        // The focus is on the first item, not on the button that closes it.
        await expect(panel(page, which).locator(':focus')).toHaveCount(1)
        await expect(page.getByTestId(PANELS[which].close)).not.toBeFocused()
        if (how === 'button') await activate(page.getByTestId(PANELS[which].close))
        else if (how === 'outside') await tapContent(page, which === 'rail' ? 700 : 200, 600)
        else await page.keyboard.press('Escape')
        await expect(panel(page, which)).toHaveCount(0)
        await expect(toggle(page, which)).toBeVisible()
        await expect(toggle(page, which)).toBeFocused()
        // Nothing behind it was pressed: the issue is still open.
        await expect(page).toHaveURL(new RegExp(`${screens.Issue}$`))
      })
    }
  })

  test(`the open ${which} holds the focus and has no accessibility problem`, async ({ page }) => {
    const { screens } = await setUp(page)
    await visit(page, 'Page', screens.Page)
    await openPanel(page, which)
    await page.getByTestId(PANELS[which].close).focus()
    await page.keyboard.press('Shift+Tab')
    await expect(panel(page, which).locator(':focus')).toHaveCount(1)
    await page.keyboard.press('Tab')
    await expect(page.getByTestId(PANELS[which].close)).toBeFocused()
    const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze()
    const found = violations.flatMap((v) => v.nodes.map((n) => ({ rule: v.id, element: n.target.join(' ') })))
    // What the rail has beside the content too is listed there, with its issue.
    const isKnown = ({ rule, element }: { rule: string; element: string }) => page.locator(element).evaluate((el, known) => known.some((k) => k.rule === k.at && el.matches(k.element)), KNOWN.map((k) => ({ rule: k.rule, element: k.element, at: rule })))
    const known = await Promise.all(found.map(isKnown))
    expect(found.filter((_, i) => !known[i])).toEqual([])
  })
}

test('the column reaches from the strip to the bottom of the content, also over the comment box and beside little text', async ({ page }) => {
  const { screens, create, org } = await setUp(page)
  const short = await create('Short')
  for (const url of [screens.Issue, `/o/${org.orgId}/issue/${short.key}`, screens.Page]) {
    await page.goto(url)
    await openPanel(page, 'column')
    const at = async () => {
      const [frame, strip, scroll, close, button] = await Promise.all([content(page), page.getByTestId('top-bar'), page.getByTestId('side-scroll'), page.getByTestId('side-panel-close'), toggle(page, 'column')].map(async (l) => (await l.boundingBox())!))
      return { top: Math.round(Math.abs(scroll.y - strip.y - strip.height)), bottom: Math.round(Math.abs(scroll.y + scroll.height - frame.y - frame.height)), x: Math.round(Math.abs(close.x - button.x)), y: Math.round(Math.abs(close.y - button.y)) }
    }
    // The button that closes it is where the one that opened it was.
    await expect.poll(at, url).toEqual({ top: 0, bottom: 0, x: 0, y: 0 })
    await content(page).evaluate((el) => { el.scrollTop = el.scrollHeight })
    await expect.poll(at, `${url} at its end`).toEqual({ top: 0, bottom: 0, x: 0, y: 0 })
  }
})

test('choosing in the rail closes it and opens the item', async ({ page }) => {
  const { screens } = await setUp(page)
  await visit(page, 'Issue', screens.Issue)
  await openPanel(page, 'rail')
  await activate(rail(page).getByRole('link', { name: /Website of the garden/ }))
  await expect(page.getByTestId('project')).toBeVisible()
  await expect(panel(page, 'rail')).toHaveCount(0)
  await page.goBack()
  await expect(page.getByTestId('issue-title')).toBeVisible()
  await expect(panel(page, 'rail')).toHaveCount(0)
})

test('a heading chosen in the column closes it and comes into view', async ({ page }) => {
  const { screens } = await setUp(page)
  await visit(page, 'Page', screens.Page)
  await openPanel(page, 'column')
  await activate(panel(page, 'column').getByTestId('page-outline').getByText('Second part'))
  await expect(panel(page, 'column')).toHaveCount(0)
  await expect(page.getByTestId('editor').getByRole('heading', { name: 'Second part' })).toBeInViewport()
})

test('History opens the column with the versions, and the next item starts without it', async ({ page }) => {
  const { screens } = await setUp(page)
  await visit(page, 'Page', screens.Page)
  await activate(page.getByTestId('history-toggle'))
  await expect(panel(page, 'column').getByTestId('history-panel')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(panel(page, 'column')).toHaveCount(0)
  await visit(page, 'Issue', screens.Issue)
  await expect(panel(page, 'column')).toHaveCount(0)
})

test('the wide window keeps its own choice, also after a reload', async ({ page }) => {
  const { screens } = await setUp(page)
  await page.setViewportSize(WIDE)
  await visit(page, 'Issue', screens.Issue)
  await page.keyboard.press(']')
  await expect(toggle(page, 'column')).toHaveAttribute('aria-expanded', 'false')
  await expect(rail(page)).toBeVisible()

  await page.setViewportSize(TABLET)
  await expect(rail(page)).toBeHidden()
  await openPanel(page, 'column')
  await page.reload()
  await expect(page.getByTestId('editor')).toBeVisible()
  await expect(panel(page, 'column')).toHaveCount(0)
  await openPanel(page, 'column')

  await page.setViewportSize(WIDE)
  await expect(rail(page)).toBeVisible()
  await expect(toggle(page, 'column')).toHaveAttribute('aria-expanded', 'false')
  await expect(content(page)).not.toHaveAttribute('inert')
  await page.reload()
  await expect(rail(page)).toBeVisible()
  await expect(toggle(page, 'column')).toHaveAttribute('aria-expanded', 'false')
})

test('List and Board have Sort and Group in the ⋯ menu', async ({ page }) => {
  const { screens } = await setUp(page)
  await visit(page, 'List', screens.List)
  const strip = page.getByTestId('top-bar')
  await expect(strip.getByTestId('view-switch')).toBeVisible()
  await expect(strip.getByTestId('filter-button')).toBeVisible()
  await expect(strip.getByTestId('sort-button')).toHaveCount(0)
  await activate(strip.getByTestId('view-more'))
  await activate(page.getByTestId('sort-button'))
  const choices = page.getByTestId('sort-menu')
  await activate(choices.getByRole('radio', { name: 'Priority', exact: true }))
  await activate(choices.getByRole('button', { name: 'Close' }))
  await expect(strip.getByTestId('view-more')).toBeFocused()
  await activate(strip.getByTestId('view-more'))
  await expect(page.getByTestId('sort-button')).toHaveAccessibleName(/Priority/)
})

/** What doesn't fit on the open screen: wider than the window, past the edge of the content, or over its neighbour in the strip. */
const misfits = (page: Page) => page.evaluate(() => {
  const found: string[] = []
  const box = document.querySelector('#content')!
  const named = (el: Element) => `${el.tagName.toLowerCase()} ${el.getAttribute('data-testid') ?? el.getAttribute('aria-label') ?? el.textContent?.trim().slice(0, 30)}`
  for (const el of [document.scrollingElement!, box]) if (el.scrollWidth > el.clientWidth + 1) found.push(`${named(el).slice(0, 20)} scrolls sideways by ${el.scrollWidth - el.clientWidth}`)
  const edge = box.getBoundingClientRect()
  const inScroller = (el: Element) => {
    for (let at = el.parentElement; at && at !== box; at = at.parentElement) if (/auto|scroll|hidden|clip/.test(getComputedStyle(at).overflowX)) return true
    return false
  }
  const shown = [...box.querySelectorAll('button, a[href], input, h1, h2, time, [role="switch"]')].filter((el) => el.checkVisibility({ visibilityProperty: true }) && el.getBoundingClientRect().width > 1)
  /** Its box less what an element around it cuts off, as a shortened name. */
  const seen = (el: Element) => {
    const r = el.getBoundingClientRect()
    const at = { left: r.left, top: r.top, right: r.right, bottom: r.bottom }
    for (let up = el.parentElement; up && up !== box; up = up.parentElement) {
      if (getComputedStyle(up).overflowX === 'visible') continue
      const u = up.getBoundingClientRect()
      at.left = Math.max(at.left, u.left)
      at.right = Math.min(at.right, u.right)
    }
    return at
  }
  for (const el of shown) {
    const r = el.getBoundingClientRect()
    if ((r.left < edge.left - 1 || r.right > edge.right + 1) && !inScroller(el)) found.push(`${named(el)} is past the edge`)
  }
  const inStrip = shown.filter((el) => el.closest('[data-top-bar]') && !el.matches('[data-testid$="-toggle"] *'))
  inStrip.forEach((a, i) => inStrip.slice(i + 1).forEach((b) => {
    if (a.contains(b) || b.contains(a)) return
    const [x, y] = [seen(a), seen(b)]
    if (Math.min(x.right, y.right) - Math.max(x.left, y.left) > 1 && Math.min(x.bottom, y.bottom) - Math.max(x.top, y.top) > 1) found.push(`${named(a)} over ${named(b)}`)
  }))
  return found
})

/** The controls in view that take a tap in less than 44px: drawn, or with the room around them that is theirs. */
const smallTargets = (page: Page) => page.evaluate(() => {
  const open = document.querySelector('[role="dialog"][aria-modal="true"]')
  const px = (v: string) => Number.parseFloat(v) || 0
  return [...(open ?? document).querySelectorAll('button, input:not([type="file"]), a[href], [role="switch"]')].flatMap((el) => {
    // A link in a text is as high as its line, and a field as the box drawn around it.
    if (!el.checkVisibility({ visibilityProperty: true }) || el.closest('[data-testid="editor"], [inert], [aria-hidden="true"]')) return []
    const field = el.matches('input') ? (el.parentElement!.closest('[data-focus-ring="within"]') ?? el.closest('label') ?? el) : el
    const r = field.getBoundingClientRect()
    if (r.width <= 1 || r.bottom < 0 || r.top > innerHeight) return []
    let [width, height] = [r.width, r.height]
    for (const part of ['::before', '::after']) {
      const s = getComputedStyle(el, part)
      if (s.content === 'none' || s.position !== 'absolute' || s.pointerEvents === 'none') continue
      width = Math.max(width, px(s.width))
      height = Math.max(height, px(s.height))
    }
    return height < 43.5 || width < 43.5 ? [`${el.getAttribute('data-testid') ?? el.getAttribute('aria-label') ?? el.textContent?.trim().slice(0, 30)} ${Math.round(width)} x ${Math.round(height)}`] : []
  })
})

for (const width of [600, 768, 834, 1024]) {
  test(`at ${width}px nothing is cut, overlaps or scrolls sideways, and every target is 44px`, async ({ page }) => {
    test.slow()
    const { screens } = await setUp(page)
    // Upright and on its side; a window of 1,024px is a tablet on its side as well.
    const heights = { 600: [960, 400], 768: [1024, 480], 834: [1112, 560], 1024: [1366, 768] }[width]!
    for (const [name, url] of Object.entries(screens)) {
      for (const height of heights) {
        await test.step(`${name} ${width} x ${height}`, async () => {
          await page.setViewportSize({ width, height })
          await visit(page, name, url)
          await expect.poll(() => misfits(page), name).toEqual([])
          await expect.poll(() => smallTargets(page), name).toEqual([])
        })
      }
    }
    await visit(page, 'Issue', screens.Issue)
    for (const which of ['rail', 'column'] as const) {
      await openPanel(page, which)
      await expect.poll(() => smallTargets(page), which).toEqual([])
      await page.keyboard.press('Escape')
      await expect(panel(page, which)).toHaveCount(0)
    }
  })
}

const SIZES = [WIDE, TABLET, PHONE, TABLET, WIDE]

/** The line at the top of the text, below what is pinned there. */
const topLine = (page: Page) => content(page).evaluate((box) => {
  const edge = box.getBoundingClientRect().top + (Number.parseFloat(getComputedStyle(box).scrollPaddingTop) || 0)
  return [...box.querySelectorAll('[data-testid="editor"] p')].findIndex((p) => p.getBoundingClientRect().bottom > edge)
})

for (const kind of ['Page', 'Issue'] as const) {
  test(`${kind}: the text being typed, the caret and the place stay when the window is resized`, async ({ page }) => {
    chromiumOnly(page, 'the caret is placed over the text by its protocol')
    test.slow()
    const { screens } = await setUp(page)
    await page.setViewportSize(WIDE)
    await visit(page, kind, screens[kind])
    await enterEdit(page)
    const editor = page.getByTestId('editor')
    const target = editor.getByText(/^Line 35 /)
    await target.scrollIntoViewIfNeeded()
    await activate(target)
    await page.keyboard.press('End')
    await page.keyboard.type(' one')
    const mark = await editor.evaluateHandle((el) => el)
    // Drawn before the window changes, as a person's scrolling is: in one frame the browser tells of the new width first.
    await target.evaluate((el) => {
      el.scrollIntoView({ block: 'start' })
      return new Promise<void>((drawn) => requestAnimationFrame(() => requestAnimationFrame(() => drawn())))
    })
    await expect.poll(() => topLine(page)).toBeGreaterThan(30)
    const at = await topLine(page)
    for (const size of SIZES.slice(1)) {
      await page.setViewportSize(size)
      await expect(editor).toBeFocused()
      expect(await editor.evaluate((el, was) => el === was, mark), 'the same editor').toBe(true)
      await expect.poll(async () => Math.abs((await topLine(page)) - at), `${size.width}`).toBeLessThanOrEqual(1)
      await page.keyboard.type(' more')
      await expect(target).toBeInViewport()
    }
    await expect(target).toContainText('one more more more more')
  })
}

test('what is typed in a field of the column is saved when the window gets as narrow as a phone', async ({ page }) => {
  const { org, issue, screens } = await setUp(page)
  const attributeId = uuidv7()
  await cmd(page.request, 'issues.DefineAttribute', { orgId: org.orgId, workspaceId: org.wsId, attributeId, name: 'Place', type: 'text' })
  await cmd(page.request, 'issues.SetAttribute', { orgId: org.orgId, issueId: issue.id, attribute: attributeId, value: 'Shed' })
  await visit(page, 'Issue', screens.Issue)
  await openPanel(page, 'column')
  const column = panel(page, 'column')
  const field = column.getByTestId('custom-Place')
  await field.fill('Garden')
  await page.setViewportSize(PHONE)
  await expect(panel(page, 'column')).toHaveCount(0)
  await openAttributes(page)
  await expect(page.getByRole('dialog', { name: 'Attributes' }).getByTestId('custom-Place')).toHaveValue('Garden')
  // The sheet goes with the phone's layout, and doesn't come back by itself.
  await page.setViewportSize(TABLET)
  await expect(page.getByRole('dialog', { name: 'Attributes' })).toHaveCount(0)
  await page.setViewportSize(PHONE)
  await expect(page.getByTestId('phone-add')).toBeVisible()
  await expect(page.getByRole('dialog', { name: 'Attributes' })).toHaveCount(0)
})

test('a comment that was not sent stays when the window is resized', async ({ page }) => {
  const { screens } = await setUp(page)
  await page.setViewportSize(WIDE)
  await visit(page, 'Issue', screens.Issue)
  const composer = page.getByTestId('comment-composer')
  const field = composer.getByRole('textbox')
  await activate(field)
  await page.keyboard.type('Half')
  for (const size of SIZES.slice(1)) {
    await page.setViewportSize(size)
    await expect(field).toBeFocused()
    await page.keyboard.type(' a')
  }
  await expect(field).toHaveText('Half a a a a')
})

test('a new issue that was not added stays when the window is resized, also from the phone’s sheet', async ({ page }) => {
  const { screens } = await setUp(page)
  await page.setViewportSize(WIDE)
  await visit(page, 'List', screens.List)
  const field = page.getByTestId('quick-add')
  await field.fill('Half')
  for (const size of SIZES.slice(1)) {
    await page.setViewportSize(size)
    await expect(field).toBeFocused()
    await page.keyboard.type(' a')
  }
  await expect(field).toHaveValue('Half a a a a')

  await field.fill('')
  await page.setViewportSize(PHONE)
  await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible()
  await page.keyboard.press('c')
  const sheet = page.getByTestId('quick-add-sheet')
  await expect(sheet.getByTestId('quick-add')).toBeFocused()
  await page.keyboard.type('In the sheet')
  // The project's own sheet makes way for its field.
  await page.setViewportSize(TABLET)
  await expect(sheet).toHaveCount(0)
  await expect(field).toHaveValue('In the sheet')
  await expect(field).toBeFocused()

  // The one of + is for any screen, so it stays.
  await field.fill('')
  await page.setViewportSize(PHONE)
  await activate((await openAdd(page)).getByTestId('add-issue'))
  await expect(sheet.getByTestId('quick-add')).toBeFocused()
  await page.keyboard.type('From +')
  await page.setViewportSize(TABLET)
  await expect(page.getByTestId('top-bar')).toBeAttached()
  await expect(sheet.getByTestId('quick-add')).toHaveValue('From +')
  await expect(sheet.getByTestId('quick-add')).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(sheet).toHaveCount(0)
})

test('what is typed in Today’s field and in Settings stays when the window is resized', async ({ page }) => {
  const { screens } = await setUp(page)
  for (const [name, find] of [['Today', () => page.getByRole('textbox', { name: 'New issue title, due today' })], ['Settings', () => page.getByRole('textbox', { name: 'Workspace name' })]] as const) {
    await page.setViewportSize(WIDE)
    await visit(page, name, screens[name])
    await find().fill('Half')
    for (const size of SIZES.slice(1)) {
      await page.setViewportSize(size)
      await expect(find()).toBeFocused()
      await page.keyboard.type(' a')
    }
    await expect(find()).toHaveValue('Half a a a a')
  }
})
