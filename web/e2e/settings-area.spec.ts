import type { Browser } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, isolatedOrg, isPhone, openSettings, uniq, type Org } from './kb-helpers.ts'
import { activate, expect, test, type Page } from './test.ts'

// FEN-311: every setting is in one area, /settings/<entry>, with a menu that
// stays beside the open screen, or comes before it on the phone.

const PASSWORD = 'settings area password'
const menu = (page: Page) => page.getByRole('navigation', { name: 'Settings menu' })
const title = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true })
const at = (org: Org, screen: string) => `/settings/${screen}?org=${org.orgId}&level=workspace&id=${org.wsId}`
const sideways = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)

/** The menu's groups, each with its entries. */
const groups = (page: Page) => menu(page).getByRole('list').evaluateAll((lists) => Object.fromEntries(lists.map((list) => [
  document.getElementById(list.getAttribute('aria-labelledby')!)!.textContent,
  [...list.querySelectorAll('a')].map((a) => a.textContent),
])))

async function member(root: Page, browser: Browser, baseURL: string, org: Org, role: 'admin' | 'editor' | 'read_only') {
  const userId = uuidv7()
  const username = uniq(role.replace('_', '-')).replace(' ', '-')
  await cmd(root.request, 'org.CreateUser', { userId, username, password: PASSWORD })
  await cmd(root.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'org', resourceId: org.orgId, role })
  const { viewport, hasTouch, isMobile } = test.info().project.use
  const ctx = await browser.newContext({ baseURL, viewport, hasTouch, isMobile, storageState: { cookies: [], origins: [] } })
  const page = await ctx.newPage()
  const signedIn = await page.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password: PASSWORD } } })
  expect(signedIn.ok()).toBe(true)
  return page
}

/** Goes to Search and from there, in the app, to the workspace's General. */
async function openFromSearch(page: Page, org: Org) {
  await page.goto(`/o/${org.orgId}/search`)
  await expect(page.getByTestId('search-screen')).toBeVisible()
  await page.keyboard.press('ControlOrMeta+k')
  await page.getByTestId('palette-input').fill('>open settings')
  await page.keyboard.press('Enter')
  // The phone starts at the menu.
  if (isPhone(page)) await activate(menu(page).getByRole('link', { name: 'General' }))
  await expect(title(page, 'General')).toBeVisible()
  await expect(page).toHaveURL(at(org, 'general'))
}

const YOU = ['Password', 'Access tokens', 'Appearance', 'Accessibility']
const WORKSPACE = ['General', 'Theme', 'Projects', 'Statuses and types', 'Members', 'Trash']

/** Opens every entry from the menu, which marks it and never changes. It starts at another one than the first: the open entry has nowhere to go. */
async function walk(page: Page, org: Org, want: Record<string, string[]>) {
  await page.goto(isPhone(page) ? `/settings?org=${org.orgId}` : at(org, 'accessibility'))
  await expect.poll(() => groups(page)).toEqual(want)
  for (const name of Object.values(want).flat()) {
    await openSettings(page, name)
    await expect(title(page, name)).toBeFocused()
    expect(await sideways(page), name).toBe(0)
    if (isPhone(page)) await expect(menu(page), name).toHaveCount(0)
    else await expect(menu(page).locator('[aria-current="page"]')).toHaveText(name)
  }
}

test('the menu shows root, an admin, an editor and a reader what each may use, and opens it', async ({ page, browser, baseURL }) => {
  const org = await isolatedOrg(page.request, 'Settings area')
  await walk(page, org, { You: YOU, Workspace: WORKSPACE, Instance: ['Organizations', 'Users', 'Backups', 'Audit log'] })
  const admin = await member(page, browser, baseURL!, org, 'admin')
  await walk(admin, org, { You: YOU, Workspace: WORKSPACE, Instance: ['Users'] })
  const editor = await member(page, browser, baseURL!, org, 'editor')
  await walk(editor, org, { You: YOU, Workspace: ['General', 'Theme', 'Projects', 'Statuses and types', 'Trash'] })
  await editor.context().close()
  const reader = await member(page, browser, baseURL!, org, 'read_only')
  await walk(reader, org, { You: YOU, Workspace: ['General', 'Theme', 'Projects', 'Statuses and types'] })
  // An address the menu doesn't show is refused by the screen itself.
  await reader.goto(at(org, 'backups'))
  await expect(reader.getByText('Only root makes backups.')).toBeVisible()
  await admin.context().close()
  await reader.context().close()
})

test('the old addresses lead to the new ones, and Back leaves them', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Old addresses')
  const start = `/o/${org.orgId}/search`
  await page.goto(start)
  const level = `org=${org.orgId}&level=workspace&id=${org.wsId}`
  for (const [old, now, name] of [
    [`/settings/level?${level}`, `/settings/general?${level}`, 'General'],
    [`/audit?org=${org.orgId}`, `/settings/audit?org=${org.orgId}`, 'Audit log'],
    [`/o/${org.orgId}/w/${org.wsId}/trash`, `/settings/trash?${level}`, 'Trash'],
    [`/settings/users?org=${org.orgId}`, `/settings/users?org=${org.orgId}`, 'Users'],
  ]) {
    await page.goto(old)
    await expect(title(page, name)).toBeVisible()
    await expect(page).toHaveURL(now)
    await page.goBack()
    await expect(page).toHaveURL(start)
  }
})

test('Back leaves Settings for where you were, however much you opened there', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Way back')
  await openFromSearch(page, org)
  await openSettings(page, 'Theme')
  await openSettings(page, 'Access tokens')
  await openSettings(page, 'General')
  await activate(page.getByTestId('settings-level-instance'))
  await expect(page.getByTestId('settings-body')).toHaveAttribute('data-level', 'instance')
  await page.goBack()
  // Opened from the menu on the phone: the menu is where you were, once.
  if (isPhone(page)) {
    await expect(title(page, 'Settings')).toBeVisible()
    await page.goBack()
  }
  await expect(page.getByTestId('search-screen')).toBeVisible()
})

test('the phone’s menu goes on with the level chosen on a screen', async ({ page }) => {
  test.skip(!isPhone(page), 'beside the screen, the menu follows the level at once')
  const org = await isolatedOrg(page.request, 'Kept level')
  const level = (name: string) => expect(page.getByTestId('settings-level')).toHaveAttribute('data-level', name)
  await openFromSearch(page, org)
  await activate(page.getByTestId('settings-level-org'))
  await activate(page.getByTestId('settings-level-org-menu').getByRole('menuitemradio', { name: org.name }))
  await level(`org:${org.orgId}`)
  // The Back of the screen, and then the browser's.
  await openSettings(page, 'Theme')
  await level(`org:${org.orgId}`)
  await activate(page.getByTestId('settings-level-instance'))
  await level('instance:')
  await page.goBack()
  await expect(title(page, 'Settings')).toBeVisible()
  await activate(menu(page).getByRole('link', { name: 'General' }))
  await level('instance:')
  // The menu is still there once, and leads out.
  await page.goBack()
  await expect(title(page, 'Settings')).toBeVisible()
  await page.goBack()
  await expect(page.getByTestId('search-screen')).toBeVisible()
  // Opened again, it is about where the user is.
  await openFromSearch(page, org)
  await level(`workspace:${org.wsId}`)
})

test('leaving with unsaved changes asks first: the menu, Back and another level', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Unsaved')
  await openFromSearch(page, org)
  const name = page.getByLabel('Workspace name')
  await name.fill('Half typed')
  const asked = page.getByRole('dialog', { name: 'Leave without saving?' })
  const stay = async () => {
    await activate(asked.getByRole('button', { name: 'Cancel' }))
    await expect(asked).toHaveCount(0)
    await expect(name).toHaveValue('Half typed')
    await expect(page).toHaveURL(at(org, 'general'))
  }
  await activate(page.getByTestId('settings-level-instance'))
  await stay()
  await activate(page.getByTestId('settings-level-org'))
  await activate(page.getByTestId('settings-level-org-menu').getByRole('menuitemradio', { name: org.name }))
  await stay()
  await activate(isPhone(page) ? page.getByTestId('settings-back') : menu(page).getByRole('link', { name: 'Password' }))
  await stay()
  await page.goBack()
  await stay()
  await page.goBack()
  await activate(asked.getByRole('button', { name: 'Discard changes' }))
  if (isPhone(page)) {
    await expect(title(page, 'Settings')).toBeVisible()
    await page.goBack()
  }
  await expect(page.getByTestId('search-screen')).toBeVisible()
  // Saved, there is nothing to ask.
  await page.goto(at(org, 'general'))
  await name.fill('Workshop')
  await activate(page.getByRole('button', { name: 'Save name' }))
  await expect(page.getByTestId('announcer')).toHaveText('Workspace name saved')
  await expect(name).toHaveValue('Workshop')
  await expect(name).toBeFocused()
  await activate(page.getByTestId('settings-level-instance'))
  await expect(page.getByTestId('settings-body')).toHaveAttribute('data-level', 'instance')
})

test('the entry stays open when the window crosses the phone width, and in between the menu goes on top', async ({ page }) => {
  // FEN-283.
  const org = await isolatedOrg(page.request, 'Widths')
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto(at(org, 'theme'))
  const x = async (of: 'menu' | 'screen') => (await (of === 'menu' ? menu(page) : title(page, 'Theme')).boundingBox())!
  await expect(title(page, 'Theme')).toBeVisible()
  expect((await x('menu')).x + (await x('menu')).width).toBeLessThan((await x('screen')).x)
  await page.setViewportSize({ width: 390, height: 800 })
  await expect(menu(page)).toHaveCount(0)
  await expect(title(page, 'Theme')).toBeVisible()
  await page.setViewportSize({ width: 760, height: 800 })
  await expect(menu(page).getByRole('link', { name: 'Theme' })).toHaveAttribute('aria-current', 'page')
  await expect(title(page, 'Theme')).toBeVisible()
  expect((await x('menu')).y + (await x('menu')).height).toBeLessThan((await x('screen')).y)
  expect(await sideways(page)).toBe(0)
  await expect(page).toHaveURL(at(org, 'theme'))
})
