import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, isPhone, isTablet, isolatedOrg, uniq } from './kb-helpers.ts'
import { activate, expect, routedTest, test } from './test.ts'

// FEN-322, FEN-310: one strip at the top of every screen, with its title or path and its controls.

const LONG = 'Renovation of the old lighthouse and both its sheds'.slice(0, 50)
const box = async (l: Locator) => (await l.boundingBox())!
/** A tablet has Sort and Group in "⋯". */
const controls = (page: Page) => ['view-switch', 'filter-button', ...(isTablet(page) ? ['view-more'] : ['sort-button', 'group-button'])].map((id) => page.getByTestId(id))

async function setUp(page: Page, name = 'Frontend') {
  const org = await isolatedOrg(page.request, 'Strip')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name, keyPrefix: 'STRIP' })
  const create = (title: string, status: string) => cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, projectId: project.id, issueId: uuidv7(), title, status })
  return { org, create, url: `/o/${org.orgId}/p/STRIP` }
}

/** Hides or shows the left rail, and waits until it stands still. */
async function setRail(page: Page, shown: boolean) {
  const button = page.getByTestId('navigation-panel-toggle')
  if ((await button.getAttribute('aria-expanded')) !== String(shown)) await activate(button)
  await expect.poll(async () => Math.round((await box(page.locator('#content'))).x)).toBe(shown ? 288 : 14)
}

test('a phone has the title or the key with its actions in one row, inside the screen', async ({ page }) => {
  test.skip(!isPhone(page), 'the computer has them in the strip')
  await page.setViewportSize({ width: 320, height: 640 })
  const { create, url } = await setUp(page, LONG)
  const { key } = await create('Paint the shed', 'Todo')
  await page.goto(url)
  const inside = async (...parts: Locator[]) => {
    for (const b of await Promise.all(parts.map(box))) {
      expect(b.x).toBeGreaterThanOrEqual(0)
      expect(b.x + b.width).toBeLessThanOrEqual(320)
    }
  }
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(LONG)
  const header = page.getByTestId('phone-header')
  await inside(page.getByRole('heading', { level: 1 }), page.getByTestId('view-switch'), page.getByTestId('filter-button'), page.getByTestId('view-more'))
  expect((await box(header)).height).toBe(56)
  await activate(page.getByRole('link', { name: /Paint the shed/ }))
  await expect(page.getByTestId('issue-key')).toHaveText(key)
  await inside(page.getByTestId('item-back'), page.getByRole('button', { name: 'Copy for agent', exact: true }), page.getByTestId('item-more'))
  expect((await box(header)).height).toBe(56)
  await activate(page.getByTestId('item-back'))
  await expect(page).toHaveURL(new RegExp(`${url}$`))
})

test.describe('on the computer', () => {
  test.beforeEach(({ page }) => test.skip(isPhone(page), 'the phone has its own header (FEN-330)'))

  test('the first issue of List starts at 180px or less, whatever groups are empty', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 })
    const { create, url } = await setUp(page)
    await create('Paint the shed', 'Todo')
    await page.goto(url)
    const first = page.getByTestId('issue-row').first()
    const top = async () => Math.round((await box(first)).y)
    await expect(page.getByTestId('group-head').first()).toHaveText('Todo1')
    expect(await top(), 'after an empty group').toBeLessThanOrEqual(180)
    await create('Mow the lawn', 'Backlog')
    await page.reload()
    await expect(page.getByTestId('group-head').first()).toHaveText('Backlog1')
    expect(await top()).toBeLessThanOrEqual(180)
  })

  test('a long title is shortened and never pushes the controls away', async ({ page }) => {
    const { create, url } = await setUp(page, LONG)
    await create('Paint the shed', 'Todo')
    await page.setViewportSize({ width: 1600, height: 900 })
    await page.goto(`${url}?priority=%5B%22none%22%5D`)
    await expect(page.getByTestId('issue-row')).toBeVisible()
    const title = page.getByRole('heading', { level: 1, name: LONG })
    await expect(title).toHaveAttribute('title', LONG)
    for (const [cover, wideFont] of [[false, false], [true, false], [false, true]]) {
      // As a theme with a cover sets it (ui/contextTheme.ts).
      await page.evaluate(([on, wide]) => {
        const root = document.documentElement
        // Other systems' fonts are wider than this one's.
        for (const font of ['--font-ui', '--font-title']) root.style.setProperty(font, wide ? 'Verdana, "DejaVu Sans", sans-serif' : '')
        if (on) root.dataset.cover = 'true'
        root.style.setProperty('--theme-cover', on ? 'linear-gradient(red, blue)' : 'none')
      }, [cover, wideFont])
      for (const width of [600, 1024, 1060, 1600]) {
        for (const shown of width > 1024 ? [true, false] : [false]) {
          const at = `${width}px, rail ${shown ? 'shown' : 'hidden'}${cover ? ', cover' : ''}${wideFont ? ', wide font' : ''}`
          await page.setViewportSize({ width, height: 900 })
          if (width > 1024) await setRail(page, shown)
          else await expect(page.getByTestId('view-more')).toBeVisible()
          const main = await box(page.locator('#content'))
          const parts = [title, ...controls(page), page.getByTestId('filter-clear')]
          const boxes = await Promise.all(parts.map(box))
          for (const [i, b] of boxes.entries()) {
            expect(b.x, `${at}: part ${i}`).toBeGreaterThanOrEqual(main.x)
            expect(b.x + b.width, `${at}: part ${i}`).toBeLessThanOrEqual(main.x + main.width)
            for (const [j, o] of boxes.entries()) {
              const apart = b.x + b.width <= o.x + 0.5 || o.x + o.width <= b.x + 0.5 || b.y + b.height <= o.y + 0.5 || o.y + o.height <= b.y + 0.5
              expect(i === j || apart, `${at}: parts ${i} and ${j}`).toBe(true)
            }
          }
          // One line that says something, and what follows is below the strip.
          expect(boxes[0].height, at).toBeLessThan(40)
          expect(boxes[0].width, at).toBeGreaterThan(50)
          expect((await box(page.getByTestId('project-fields'))).y, at).toBeGreaterThanOrEqual(boxes.at(-1)!.y + boxes.at(-1)!.height)
          expect(await page.locator('#content').evaluate((el) => el.scrollWidth - el.clientWidth), at).toBe(0)
        }
      }
    }
  })

  test('the title in the strip is the screen’s heading, and takes the focus of a navigation', async ({ page, browser, baseURL }) => {
    await page.setViewportSize({ width: 1280, height: 900 })
    const { org, url } = await setUp(page)
    await page.goto(`/o/${org.orgId}/search`)
    const strip = page.getByTestId('top-bar')
    await expect(strip.getByRole('heading', { level: 1, name: 'Search' })).toBeVisible()
    await expect(page.getByTestId('search-input')).toBeFocused()
    for (const [name, path] of [['Activity', 'activity'], ['Today', 'today']]) {
      await page.getByRole('navigation', { name: 'Workspace' }).getByRole('link', { name: new RegExp(`^${name}`) }).last().press('Enter')
      await expect(page).toHaveURL(new RegExp(`/${path}$`))
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(name)
      await expect(strip.getByRole('heading', { level: 1, name })).toBeVisible()
    }
    // Signing in hands the focus to the screen that was asked for.
    const username = uniq('strip').replace(' ', '-')
    const password = 'member password 1234'
    const userId = uuidv7()
    await cmd(page.request, 'org.CreateUser', { userId, username, password })
    await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'org', resourceId: org.orgId, role: 'editor' })
    const ctx = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] }, viewport: { width: 1280, height: 900 } })
    const member = await ctx.newPage()
    await member.goto(url)
    await member.getByLabel('Username').fill(username)
    await member.getByLabel('Password', { exact: true }).fill(password)
    await activate(member.getByRole('button', { name: 'Sign in to Nucleus' }))
    await expect(member).toHaveURL(new RegExp(`${url}$`))
    await expect(member.getByTestId('top-bar').getByRole('heading', { level: 1, name: 'Frontend' })).toBeFocused()
    await ctx.close()
  })

  routedTest('nothing moves while List loads', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 })
    const { create, url } = await setUp(page)
    await create('Paint the shed', 'Backlog')
    // What the browser itself counts as a shift, inside the content box.
    await page.addInitScript(() => {
      const shifts: string[] = ((window as unknown as { shifts: string[] }).shifts = [])
      new PerformanceObserver((list) => {
        for (const entry of list.getEntries() as unknown as { sources: { node: Node | null; previousRect: DOMRect; currentRect: DOMRect }[] }[]) {
          for (const { node, previousRect: a, currentRect: b } of entry.sources) {
            const el = node instanceof Element ? node : node?.parentElement
            if (el?.closest('#content')) shifts.push(`${el.outerHTML.slice(0, 80)}: ${a.x},${a.y} to ${b.x},${b.y}`)
          }
        }
      }).observe({ type: 'layout-shift', buffered: true })
    })
    let release = () => {}
    const held = new Promise<void>((resolve) => (release = resolve))
    await page.route(/\/projects\/[^/]+\/issues(\?|$)/, async (route) => {
      await held
      await route.continue()
    })
    await page.goto(url)
    const fields = page.getByTestId('project-fields')
    const places = async () => Promise.all([page.getByRole('heading', { level: 1 }), ...controls(page), fields, page.getByTestId('quick-add-form')].map(box))
    await expect(page.getByTestId('quick-add')).toBeVisible()
    await expect(page.getByTestId('issue-row')).toHaveCount(0)
    const before = await places()
    release()
    await expect(page.getByTestId('issue-row')).toBeVisible()
    expect(await places()).toEqual(before)
    const row = before.at(-2)!
    expect((await box(page.getByTestId('group-head').first())).y).toBeCloseTo(row.y + row.height + 12, 0)
    expect(await page.evaluate(() => (window as unknown as { shifts: string[] }).shifts)).toEqual([])
  })

  test('an issue and a page have the same header: the path leads to the project, and a long one keeps its end', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 })
    const { org, create, url } = await setUp(page, LONG)
    const { key } = await create('Paint the shed', 'Todo')
    await page.goto(url)
    await activate(page.getByRole('link', { name: /Paint the shed/ }))
    const path = page.getByTestId('issue-keyline')
    await expect(path).toHaveText(`${LONG} / ${key}`)
    await expect(path).toHaveAttribute('title', `${LONG} / ${key}`)
    await expect(page.getByTestId('issue-position')).toHaveText('1 of 1')
    const whole = (l: Locator) => l.evaluate((el) => el.scrollWidth <= el.clientWidth)
    for (const width of [1280, 1024, 800]) {
      await page.setViewportSize({ width, height: 900 })
      expect(await whole(page.getByTestId('issue-key')), `${width}px`).toBe(true)
      const [p, previous, main] = [await box(path), await box(page.getByRole('button', { name: 'Previous issue' })), await box(page.locator('#content'))]
      expect(p.x + p.width <= previous.x || p.y + p.height <= previous.y, `${width}px`).toBe(true)
      const end = await box(page.getByTestId('side-panel-toggle'))
      expect(end.x + end.width).toBeLessThanOrEqual(main.x + main.width)
    }
    // DESIGN Issue view, Header: the menu comes after History (FEN-285), to the eye and for Tab.
    const inOrder = async () => {
      // Narrower, the buttons take a second line.
      await page.setViewportSize({ width: 1280, height: 900 })
      const ids = ['save-status', 'edit-toggle', 'history-toggle', 'item-more', 'side-panel-toggle']
      const lefts = await Promise.all(ids.map(async (id) => (await box(page.getByTestId(id))).x))
      expect(lefts).toEqual([...lefts].sort((a, b) => a - b))
      const tabbed = await page.getByTestId('top-bar').locator('button').evaluateAll((all) => all.map((b) => b.dataset.testid ?? ''))
      expect(tabbed.filter((id) => ids.includes(id))).toEqual(ids.slice(1))
    }
    await inOrder()
    // To the list, with the focus on the row it was opened from, as Esc does.
    await activate(path.getByRole('link', { name: LONG }))
    await expect(page).toHaveURL(new RegExp(`${url}$`))
    await expect(page.getByRole('link', { name: /Paint the shed/ })).toBeFocused()

    await page.goto(`/o/${org.orgId}/page/${await createPage(page.request, org)}`)
    await expect(page.getByTestId('kb-path')).toHaveText(`${org.name} / Home`)
    for (const id of ['edit-toggle', 'history-toggle', 'item-more', 'side-panel-toggle']) await expect(page.getByTestId('top-bar').getByTestId(id)).toBeVisible()
    await inOrder()
    await activate(page.getByTestId('item-more'))
    await activate(page.getByRole('menuitem', { name: 'Save version' }))
    await expect(page.getByTestId('save-status')).toHaveText('Version 1 saved')
  })
})
