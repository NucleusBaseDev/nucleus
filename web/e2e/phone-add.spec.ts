import type { Browser, Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { closeQuickAdd, cmd, createFolder, createPage, isolatedOrg, openAdd, openRail, showAs, uniq, type Doc } from './kb-helpers.ts'
import { activate, chromiumOnly, expect, test } from './test.ts'

// The phone's + in the tab bar, its one header row, and how large the rows of its menus are.

const PHONE = { width: 390, height: 844 }
const PASSWORD = 'member password 1234'
const LONG: Doc = { schemaVersion: 1, content: Array.from({ length: 40 }, (_, i) => ({ type: 'paragraph', content: [{ type: 'text', text: `Line ${i + 1}` }] })) }

test.beforeEach(({ page }) => page.setViewportSize(PHONE))

async function setUp(page: Page) {
  const org = await isolatedOrg(page.request, 'Phone add')
  const project = (name: string, keyPrefix: string) => cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, workspaceId: org.wsId, projectId: uuidv7(), name, keyPrefix })
  const web = await project('Website', 'WEB')
  await project('Garden', 'GRD')
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, projectId: web.id, issueId: uuidv7(), title: 'Paint the shed' })
  const folderId = await createFolder(page.request, org, 'Plans')
  const pageId = await createPage(page.request, org, { name: 'Build order', folderId, doc: LONG })
  const o = `/o/${org.orgId}`
  const w = `${o}/w/${org.wsId}`
  const q = `?org=${org.orgId}&level=workspace&id=${org.wsId}`
  return {
    org, web, issue, o, w,
    screens: {
      Today: `${w}/today`, List: `${o}/p/WEB`, Board: `${o}/p/WEB?as=board`, Issue: `${o}/issue/${issue.key}`, Page: `${o}/page/${pageId}`,
      Search: `${o}/search`, Activity: `${w}/activity`, 'Settings menu': `/settings${q}`, Settings: `/settings/general${q}`,
    },
  }
}

/** Opens a screen of setUp, ready to use. */
async function visit(page: Page, name: string, url: string) {
  await page.goto(name === 'Board' ? url.replace('?as=board', '') : url)
  await expect(tabs(page)).toBeVisible()
  if (name === 'Board' || name === 'List') await showAs(page, name)
  if (name === 'Issue' || name === 'Page') await expect(page.getByTestId('editor').or(page.getByTestId('issue-title')).first()).toBeVisible()
}

const tabs = (page: Page) => page.getByRole('navigation', { name: 'Main' })
const add = (page: Page) => tabs(page).getByRole('button', { name: 'New', exact: true })
const box = async (l: Locator) => (await l.boundingBox())!

/** A member with one role, signed in on a phone of their own. */
async function member(browser: Browser, root: Page, baseURL: string | undefined, orgId: string, role: string) {
  const [username, userId] = [uniq('phone').replace(' ', '-'), uuidv7()]
  await cmd(root.request, 'org.CreateUser', { userId, username, password: PASSWORD })
  await cmd(root.request, 'org.GrantRole', { orgId, userId, resourceKind: 'org', resourceId: orgId, role })
  const context = await browser.newContext({ baseURL, viewport: PHONE, storageState: { cookies: [], origins: [] }, serviceWorkers: 'block' })
  const page = await context.newPage()
  expect((await page.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password: PASSWORD } } })).ok()).toBe(true)
  return { context, page }
}

test('+ is in the tab bar of every screen and asks for an issue or a page; closing returns to it', async ({ page }) => {
  test.slow()
  const { screens } = await setUp(page)
  for (const [name, url] of Object.entries(screens)) {
    await test.step(name, async () => {
      await visit(page, name, url)
      const sheet = await openAdd(page)
      await expect(sheet.getByRole('heading', { name: 'New' })).toBeAttached()
      await expect(sheet.getByTestId('add-issue')).toBeVisible()
      await expect(sheet.getByTestId('add-page')).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(sheet).toHaveCount(0)
      await expect(add(page)).toBeFocused()
    })
  }
})

test('New issue starts in the open project, can go to another, and says where the issue is', async ({ page }) => {
  const { screens } = await setUp(page)
  // The project last opened, from a screen that has none.
  await visit(page, 'List', screens.List)
  await visit(page, 'Activity', screens.Activity)
  await expect((await openAdd(page)).getByTestId('add-issue')).toHaveAccessibleName(/New issue.*in Website/)
  await activate(page.getByTestId('add-issue'))
  const field = page.getByTestId('quick-add')
  await expect(field).toBeFocused()
  await activate(page.getByRole('button', { name: /^Project: Website/ }))
  await activate(page.getByRole('option', { name: /Garden/ }))
  await expect(page.getByRole('button', { name: /^Project: Garden/ })).toBeVisible()
  await expect(field).toBeFocused()
  await field.fill('Mow the lawn')
  await field.press('Enter')
  await expect(field).toHaveValue('')
  await closeQuickAdd(page)
  await expect(add(page)).toBeFocused()
  await expect(page.getByTestId('message')).toContainText('“Mow the lawn” added to Garden')
  await activate(page.getByTestId('message').getByRole('button', { name: 'Open' }))
  await expect(page.getByTestId('issue-title')).toHaveText('Mow the lawn')
  await expect(page.getByTestId('issue-key')).toHaveText('GRD-1')
  // On an issue it is that issue's project.
  await expect((await openAdd(page)).getByTestId('add-issue')).toHaveAccessibleName(/in Garden/)
})

test('the text and the project of a new issue wait together, and the sheet stays on a turned phone', async ({ page }) => {
  const { screens } = await setUp(page)
  await visit(page, 'List', screens.List)
  await activate((await openAdd(page)).getByTestId('add-issue'))
  const field = page.getByTestId('quick-add-sheet').getByTestId('quick-add')
  const garden = page.getByRole('button', { name: /^Project: Garden/ })
  await activate(page.getByRole('button', { name: /^Project: Website/ }))
  // It opens without the keyboard, which would cover the projects.
  const choice = page.getByRole('dialog', { name: 'Choose project' })
  await expect(choice.getByRole('heading', { name: 'Choose project' })).toBeFocused()
  await activate(choice.getByRole('option', { name: /Garden/ }))
  await field.fill('Mow the lawn')
  await closeQuickAdd(page)
  await expect((await openAdd(page)).getByTestId('add-issue')).toHaveAccessibleName(/in Garden/)
  await activate(page.getByTestId('add-issue'))
  await expect(garden).toBeVisible()
  await expect(field).toHaveValue('Mow the lawn')
  await page.setViewportSize({ width: PHONE.height, height: PHONE.width })
  await field.press('Enter')
  await expect(page.getByTestId('message')).toContainText('“Mow the lawn” added to Garden')
  await expect(field).toHaveValue('')
  await expect(field).toBeFocused()
  await field.fill('Water it')
  await field.fill('')
  await expect(field).toBeVisible()
  await page.setViewportSize(PHONE)
  await closeQuickAdd(page)
  // With nothing typed the next one starts in the open project again.
  await expect((await openAdd(page)).getByTestId('add-issue')).toHaveAccessibleName(/in Website/)
})

test('an issue that is refused says so on another screen and leads to its row, also in a filtered list', async ({ page }) => {
  const { screens } = await setUp(page)
  await visit(page, 'List', screens.List)
  await activate(page.getByTestId('filter-button'))
  await activate(page.getByTestId('filter-menu').getByRole('checkbox', { name: 'Urgent' }))
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('issue-row')).toHaveCount(0)
  await visit(page, 'Activity', screens.Activity)
  await page.route('**/api/v1/cmd/issues.CreateIssue', (route) => route.fulfill({ status: 400, contentType: 'application/json', body: JSON.stringify({ code: 'validation', message: 'refused' }) }))
  await activate((await openAdd(page)).getByTestId('add-issue'))
  const field = page.getByTestId('quick-add')
  await field.fill('Mow the lawn')
  await field.press('Enter')
  await closeQuickAdd(page)
  const message = page.getByTestId('message')
  await expect(message).toContainText('Couldn’t add “Mow the lawn” to Website')
  await activate(message.getByRole('button', { name: 'Show' }))
  const refused = page.getByTestId('issue-row').filter({ hasText: 'Mow the lawn' })
  await expect(refused.getByRole('button', { name: 'Retry' })).toBeVisible()
  await expect(refused.getByRole('button', { name: 'Discard' })).toBeVisible()
  await page.unrouteAll({ behavior: 'wait' })
})

test('New page goes to the folder of the open page, else to Home, and opens for its name', async ({ page }) => {
  const { screens, org } = await setUp(page)
  for (const [name, place] of [['Page', 'Plans'], ['Today', 'Home']] as const) {
    await visit(page, name, screens[name])
    const sheet = await openAdd(page)
    await expect(sheet.getByTestId('add-page')).toHaveAccessibleName(new RegExp(`New page.*in ${place}`))
    await activate(sheet.getByTestId('add-page'))
    await expect(sheet).toHaveCount(0)
    await expect(page).not.toHaveURL(screens[name])
    await expect(page).toHaveURL(new RegExp(`/o/${org.orgId}/page/`))
    await expect(page.getByRole('textbox', { name: 'Page name' })).toBeFocused()
    await expect(page.getByTestId('kb-path')).toContainText(place)
  }
})

test('who may only read has no +, and the four tabs share the bar', async ({ page: root, browser, baseURL }) => {
  const { screens, org } = await setUp(root)
  const { context, page } = await member(browser, root, baseURL, org.orgId, 'read_only')
  for (const name of ['Today', 'Issue', 'Page'] as const) {
    await visit(page, name, screens[name])
    await expect(tabs(page).locator(':scope > *')).toHaveCount(4)
    await expect(page.getByTestId('phone-add')).toHaveCount(0)
  }
  const widths = await tabs(page).locator(':scope > *').evaluateAll((els) => els.map((el) => Math.round(el.getBoundingClientRect().width)))
  expect(Math.max(...widths) - Math.min(...widths)).toBeLessThanOrEqual(1)
  expect(widths.reduce((a, b) => a + b)).toBeGreaterThan(340)
  await context.close()
})

test('five items fit at 320px, and nothing covers the content, also above the home bar', async ({ page }) => {
  chromiumOnly(page, 'the room of the home bar is set over its protocol')
  test.slow()
  const { screens } = await setUp(page)
  const cdp = await page.context().newCDPSession(page)
  for (const bottom of [0, 34]) {
    await cdp.send('Emulation.setSafeAreaInsetsOverride', { insets: { bottom } })
    for (const width of [390, 320]) {
      await page.setViewportSize({ width, height: 640 })
      for (const [name, url] of Object.entries(screens)) {
        const at = `${name} at ${width}, ${bottom}px below`
        await visit(page, name, url)
        await expect(add(page)).toBeVisible()
        const items = tabs(page).locator(':scope > *')
        await expect(items).toHaveCount(5)
        let end = 0
        for (const item of await items.all()) {
          const b = await box(item)
          expect(Math.min(b.width, b.height), at).toBeGreaterThanOrEqual(44)
          expect(b.x, at).toBeGreaterThanOrEqual(end - 0.5)
          expect(b.y + b.height, at).toBeLessThanOrEqual(640 - bottom)
          end = b.x + b.width
          expect(await item.evaluate((el) => [el, ...el.querySelectorAll('*')].filter((x) => x.scrollWidth > x.clientWidth + 1 && x instanceof HTMLElement && x.clientWidth > 0).length), `${at}: a cut label`).toBe(0)
        }
        expect(end, at).toBeLessThanOrEqual(width)
        // The header, the content and the bar stand under each other, and nothing else outside the content is over it.
        const [header, main, bar] = [await box(page.getByTestId('phone-header')), await box(page.locator('#content')), await box(tabs(page))]
        expect(main.y, at).toBeGreaterThanOrEqual(header.y + header.height - 0.5)
        expect(main.y + main.height, at).toBeLessThanOrEqual(bar.y + 0.5)
        expect(await page.locator('#content').evaluate((content) => {
          const c = content.getBoundingClientRect()
          return [...document.querySelectorAll('button, a')].filter((el) => {
            const r = el.getBoundingClientRect()
            return !content.contains(el) && el.checkVisibility() && r.width > 1 && r.bottom > c.top + 1 && r.top < c.bottom - 1
          }).map((el) => el.outerHTML.slice(0, 80))
        }), at).toEqual([])
      }
    }
  }
})

test('each screen has one header row: Menu or Back, where you are, and its actions', async ({ page }) => {
  const { screens } = await setUp(page)
  const rows = {
    Today: ['Menu', 'More actions'], List: ['Menu', 'Show as board', 'Filter', 'More actions'], Board: ['Menu', 'Show as list', 'Filter', 'More actions'],
    Issue: ['Back', 'Copy for agent', 'More actions'], Page: ['Back', 'Copy for agent', 'More actions'], Search: ['Menu', 'Filter'], Activity: ['Menu', 'Filter'],
  }
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 844 })
    for (const [name, buttons] of Object.entries(rows)) {
      await visit(page, name, screens[name as keyof typeof rows])
      const header = page.getByTestId('phone-header')
      await expect(header.getByRole('button')).toHaveCount(buttons.length)
      const named = header.getByRole('button')
      for (const [i, label] of buttons.entries()) {
        await expect(named.nth(i), name).toHaveAccessibleName(label)
        const b = await box(named.nth(i))
        expect([b.width, b.height], `${name}: ${label}`).toEqual([44, 44])
      }
      expect((await box(header)).height, name).toBe(56)
      expect(await header.evaluate((el) => el.scrollWidth - el.clientWidth), name).toBe(0)
    }
  }
})

/** A keyboard the test opens and closes: the browser says so only by a smaller visual viewport. */
async function pretendKeyboard(page: Page) {
  await page.addInitScript(() => {
    const view = Object.assign(new EventTarget(), { height: innerHeight, width: innerWidth, offsetTop: 0, offsetLeft: 0, pageTop: 0, pageLeft: 0, scale: 1 })
    Object.defineProperty(window, 'visualViewport', { configurable: true, value: view })
  })
  return (taken: number) => page.evaluate((px) => {
    const view = window.visualViewport as unknown as { height: number } & EventTarget
    view.height = innerHeight - px
    view.dispatchEvent(new Event('resize'))
  }, taken)
}

test('an open keyboard takes the place of the tab bar, and the comment box stands on it', async ({ page }) => {
  const { screens } = await setUp(page)
  const keyboard = await pretendKeyboard(page)
  await visit(page, 'Issue', screens.Issue)
  const field = page.getByRole('textbox', { name: /comment/i })
  await activate(field)
  await keyboard(320)
  await expect(tabs(page)).toBeHidden()
  const end = PHONE.height - 320
  await expect.poll(async () => { const b = await box(field); return b.y > 56 && b.y + b.height <= end }).toBe(true)
  await page.keyboard.type('From the phone')
  await expect(field).toContainText('From the phone')
  await expect(page.getByTestId('phone-header')).toBeInViewport({ ratio: 1 })
  await keyboard(0)
  await expect(tabs(page)).toBeVisible()
  // A browser's own bar that comes and goes is no keyboard.
  await keyboard(80)
  await expect(tabs(page)).toBeVisible()
})

test('every row of a phone’s menus and pickers is 44px, and none reaches over another', async ({ page }) => {
  test.slow()
  const { screens, org } = await setUp(page)
  await cmd(page.request, 'org.CreateWorkspace', { orgId: org.orgId, workspaceId: uuidv7(), name: 'Studio' })
  await cmd(page.request, 'org.CreateWorkspace', { orgId: org.orgId, workspaceId: uuidv7(), name: 'Lab' })
  const rowKinds = ['menuitem', 'menuitemradio', 'menuitemcheckbox', 'option'].map((r) => `[role="${r}"]`).join(', ')
  const measure = async (what: string, place: Locator, rows = place.locator(rowKinds), least = 2) => {
    await expect(rows.nth(least - 1), what).toBeVisible()
    // It opens at a slightly smaller size.
    await expect.poll(() => place.evaluate((el) => el.getAnimations({ subtree: true }).filter((a) => a.playState === 'running' && a.effect?.getComputedTiming().iterations !== Infinity).length), what).toBe(0)
    const boxes = await rows.evaluateAll((els) => els.filter((el) => el.checkVisibility()).map((el) => {
      const r = el.getBoundingClientRect()
      // A list of its own cuts off the rows that are scrolled out of it.
      let [top, bottom] = [r.top, r.bottom]
      for (let p = el.parentElement; p; p = p.parentElement) {
        if (getComputedStyle(p).overflowY === 'visible') continue
        const cut = p.getBoundingClientRect()
        ;[top, bottom] = [Math.max(top, cut.top), Math.min(bottom, cut.bottom)]
      }
      return { name: el.textContent, top, bottom, height: Math.round(r.height) }
    }))
    for (const b of boxes) expect(b.height, `${what}: ${b.name}`).toBeGreaterThanOrEqual(44)
    const seen = boxes.filter((b) => b.bottom > b.top)
    for (const [i, b] of seen.entries()) if (i) expect(b.top, `${what}: ${b.name} over the one before`).toBeGreaterThanOrEqual(seen[i - 1].bottom - 0.5)
  }
  const close = async (place: Locator) => {
    await page.keyboard.press('Escape')
    await expect(place).toHaveCount(0)
  }
  const menu = page.getByRole('menu')
  /** Opens a menu, measures its rows and closes it. */
  const opened = async (what: string, button: Locator, place = menu) => {
    await activate(button)
    await measure(what, place)
    await close(place)
  }

  await visit(page, 'List', screens.List)
  await opened('Status of a row', page.getByTestId('issue-row').first().getByTestId('status-button'))
  await opened('View', page.getByTestId('view-more'))
  for (const kind of ['sort', 'group']) {
    await activate(page.getByTestId('view-more'))
    await activate(page.getByTestId(`${kind}-button`))
    const sheet = page.getByTestId(`${kind}-menu`)
    await measure(kind, sheet, sheet.locator('label'))
    await close(sheet)
  }
  await activate(page.getByTestId('filter-button'))
  const filters = page.getByTestId('filter-menu')
  await measure('Filter', filters, filters.getByRole('checkbox'), 8)
  await close(filters)
  await showAs(page, 'Board')
  await opened('Card', page.getByTestId('card-menu-button').first())

  await visit(page, 'Issue', screens.Issue)
  await opened('Status of an issue', page.getByTestId('issue-status'))
  await opened('Issue', page.getByTestId('item-more'))
  await activate(page.getByTestId('item-more'))
  await activate(page.getByRole('menuitem', { name: 'Attributes' }))
  const attributes = page.getByRole('dialog', { name: 'Attributes' })
  for (const [id, place] of [['issue-priority', menu], ['issue-type', menu], ['issue-assignee', page.getByTestId('assignee-picker')]] as const) {
    await activate(attributes.getByTestId(id))
    await measure(id, place.or(page.getByRole('listbox')).first(), undefined, 1)
    await page.keyboard.press('Escape')
    await expect(page.getByRole('listbox').or(menu)).toHaveCount(0)
  }
  await close(attributes)

  await visit(page, 'Page', screens.Page)
  await opened('Page', page.getByTestId('item-more'))
  await activate((await openAdd(page)).getByTestId('add-issue'))
  await activate(page.getByRole('button', { name: /^Project: / }))
  await measure('Project', page.getByRole('dialog', { name: 'Choose project' }))
  await page.keyboard.press('Escape')
  await closeQuickAdd(page)

  await visit(page, 'Search', screens.Search)
  await activate(page.getByTestId('search-filter-button'))
  await opened('Type', page.getByTestId('search-filter-kind'))
  await opened('Workspaces', page.getByTestId('search-filter-ws'), page.getByTestId('search-filter-ws-menu'))
  await close(page.getByTestId('search-filter-sheet'))

  await visit(page, 'Activity', screens.Activity)
  await activate(page.getByTestId('activity-filter-button'))
  await opened('Activity filter', page.getByTestId('activity-filter-action'))
  await close(page.getByTestId('activity-filter-sheet'))

  const rail = await openRail(page)
  await opened('Workspaces of the menu', rail.getByTestId('context-row'), page.getByTestId('workspace-menu'))
  await opened('Avatar', rail.getByTestId('avatar'), page.getByTestId('avatar-menu'))
  await rail.getByRole('treeitem', { name: 'Plans' }).press('Shift+F10')
  await measure('Folder', menu)
  await close(menu)
  await page.keyboard.press('Escape')

  await visit(page, 'Settings', screens.Settings)
  await opened('Level', page.getByTestId('settings-level-workspace'))
})
