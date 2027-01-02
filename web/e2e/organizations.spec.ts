import type { Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { cmd, isPhone, openRail } from './kb-helpers.ts'
import { activate } from './test.ts'

// FEN-295: the avatar menu switches organizations, and each opens at the
// workspace used last there. Each test has a server of its own, because the
// list shows every organization of the user.

const PASSWORD = 'organizations password'
type Place = { orgId: string; name: string; workspaces: Record<string, string> }

async function signInRoot(page: Page, base: string) {
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
}

/** An organization with its first workspace, which has its name, and more. */
async function organization(page: Page, base: string, name: string, ...more: string[]): Promise<Place> {
  const orgId = uuidv7()
  const made = await cmd<{ workspaces: { id: string; name: string }[] }>(page.request, 'org.CreateOrg', { orgId, name }, base)
  const workspaces: Record<string, string> = { [name]: made.workspaces[0].id }
  for (const w of more) {
    workspaces[w] = uuidv7()
    await cmd(page.request, 'org.CreateWorkspace', { orgId, workspaceId: workspaces[w], name: w }, base)
  }
  return { orgId, name, workspaces }
}

async function member(root: Page, browser: Browser, base: string, username: string, grants: { orgId: string; resourceKind: string; resourceId: string; role: string }[]) {
  const userId = uuidv7()
  await cmd(root.request, 'org.CreateUser', { userId, username, password: PASSWORD }, base)
  for (const g of grants) await cmd(root.request, 'org.GrantRole', { ...g, userId }, base)
  const { viewport, hasTouch, isMobile } = test.info().project.use
  const ctx = await browser.newContext({ baseURL: base, viewport, hasTouch, isMobile, storageState: { cookies: [], origins: [] } })
  const page = await ctx.newPage()
  const signedIn = await page.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password: PASSWORD } } })
  expect(signedIn.ok()).toBe(true)
  return { page, userId }
}

async function openAvatarMenu(page: Page) {
  await activate((await openRail(page)).getByTestId('avatar'))
  const menu = page.getByTestId('avatar-menu')
  await expect(menu).toBeVisible()
  return menu
}
const today = (place: Place, workspace: string) => new RegExp(`/o/${place.orgId}/w/${place.workspaces[workspace]}/today$`)
const heading = (page: Page) => page.getByRole('heading', { level: 1, name: 'Today', exact: true })

async function inWorkspace(page: Page, org: string, workspace: string) {
  const rail = await openRail(page)
  await expect(rail.getByTestId('context-org')).toHaveText(org)
  await expect(rail.getByTestId('workspace-name')).toHaveText(workspace)
}

test('with two organizations the avatar menu lists them and opens each at the workspace used last there', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  await signInRoot(page, base)
  const studio = await organization(page, base, 'Studio', 'Research')
  const client = await organization(page, base, 'Client Work', 'Website')
  await page.goto(`${base}/o/${studio.orgId}/w/${studio.workspaces.Research}/activity`)
  await inWorkspace(page, 'Studio', 'Research')

  let menu = await openAvatarMenu(page)
  await expect(menu.getByRole('menuitem')).toHaveText(['SStudio', 'CClient Work', 'New organization', 'Sign out'])
  const list = menu.getByRole('group', { name: 'Organizations' })
  await expect(list.getByRole('menuitem', { name: 'Studio' })).toHaveAttribute('aria-current', 'true')
  await expect(list.getByRole('menuitem', { name: 'Client Work' })).not.toHaveAttribute('aria-current')

  // Never opened here: its first workspace.
  await activate(list.getByRole('menuitem', { name: 'Client Work' }))
  await expect(page).toHaveURL(new RegExp(`/o/${client.orgId}$`))
  await expect(heading(page)).toBeFocused()
  await inWorkspace(page, 'Client Work', 'Client Work')

  // By keyboard, back to where the first one was left.
  const avatar = (await openRail(page)).getByTestId('avatar')
  await avatar.focus()
  await page.keyboard.press('Enter')
  await expect(menu.getByRole('menuitem', { name: 'Studio' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(today(studio, 'Research'))
  await expect(heading(page)).toBeFocused()
  await inWorkspace(page, 'Studio', 'Research')

  // The one in use is no mistake: it opens its workspace, and once more changes nothing.
  await page.goto(`${base}/o/${studio.orgId}/w/${studio.workspaces.Research}/activity`)
  for (let i = 0; i < 2; i++) {
    menu = await openAvatarMenu(page)
    await activate(menu.getByRole('menuitem', { name: 'Studio' }))
    await expect(menu).toHaveCount(0)
    await expect(page).toHaveURL(today(studio, 'Research'))
  }
  await page.goBack()
  await expect(page).toHaveURL(/\/activity$/)

  // A workspace that is gone meanwhile: the first one you can see. Back doesn't return to it.
  await page.goto(`${base}/o/${client.orgId}/w/${client.workspaces.Website}/today`)
  await inWorkspace(page, 'Client Work', 'Website')
  await page.goto(`${base}/o/${studio.orgId}/w/${studio.workspaces.Research}/today`)
  await inWorkspace(page, 'Studio', 'Research')
  await cmd(page.request, 'history.TrashItem', { orgId: client.orgId, itemKind: 'workspace', itemId: client.workspaces.Website }, base)
  menu = await openAvatarMenu(page)
  await activate(menu.getByRole('menuitem', { name: 'Client Work' }))
  await expect(page).toHaveURL(today(client, 'Client Work'))
  await expect(heading(page)).toBeFocused()
  await page.goBack()
  await expect(page).toHaveURL(today(studio, 'Research'))
})

test('with one organization there is no list, and New organization only for those who may', async ({ page, browser, freshRoot }) => {
  const base = freshRoot.baseURL
  await signInRoot(page, base)
  const studio = await organization(page, base, 'Studio')
  await organization(page, base, 'Client Work')
  const grant = { orgId: studio.orgId, resourceKind: 'workspace', resourceId: studio.workspaces.Studio, role: 'editor' }
  const { page: one, userId } = await member(page, browser, base, 'arjun', [grant])
  await one.goto(`/o/${studio.orgId}`)
  let menu = await openAvatarMenu(one)
  await expect(menu.getByRole('menuitem')).toHaveText(['Sign out'])
  await expect(menu.getByRole('separator')).toHaveCount(1)
  await expect(menu).not.toContainText(/Organizations|Client Work/)

  await cmd(page.request, 'org.SetOrgCreator', { userId, allowed: true }, base)
  await one.reload()
  menu = await openAvatarMenu(one)
  await expect(menu.getByRole('menuitem')).toHaveText(['New organization', 'Sign out'])
  await expect(menu).not.toContainText(/Organizations|Client Work/)
  await activate(menu.getByRole('menuitem', { name: 'New organization' }))
  await expect(one).toHaveURL(/\/new-org$/)
  await one.context().close()
})

test('someone who reads only a knowledge base in one organization switches there and back', async ({ page, browser, freshRoot }) => {
  const base = freshRoot.baseURL
  await signInRoot(page, base)
  const studio = await organization(page, base, 'Studio')
  const client = await organization(page, base, 'Client Work', 'Website')
  const at = { orgId: client.orgId, level: 'workspace', scopeId: client.workspaces.Website }
  await cmd(page.request, 'settings.Set', { ...at, key: 'kb_enabled', value: true }, base)
  const detail = await (await page.request.get(`${base}/api/v1/orgs/${client.orgId}`)).json() as { workspaces: { id: string; kbId: string }[] }
  const kbId = detail.workspaces.find((w) => w.id === client.workspaces.Website)!.kbId
  const { page: reader } = await member(page, browser, base, 'reader', [
    { orgId: studio.orgId, resourceKind: 'org', resourceId: studio.orgId, role: 'editor' },
    { orgId: client.orgId, resourceKind: 'kb', resourceId: kbId, role: 'read_only' },
  ])
  await reader.goto(`/o/${studio.orgId}`)
  await activate((await openAvatarMenu(reader)).getByRole('menuitem', { name: 'Client Work' }))
  await expect(heading(reader)).toBeFocused()
  await inWorkspace(reader, 'Client Work', 'Website')
  await activate((await openAvatarMenu(reader)).getByRole('menuitem', { name: 'Studio' }))
  await expect(reader).toHaveURL(today(studio, 'Studio'))
  await reader.context().close()
})

test('from Settings it opens Today, and what isn’t saved is asked about', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  await signInRoot(page, base)
  const studio = await organization(page, base, 'Studio', 'Research')
  const client = await organization(page, base, 'Client Work')
  await page.goto(`${base}/o/${studio.orgId}/w/${studio.workspaces.Research}/today`)
  await inWorkspace(page, 'Studio', 'Research')
  const about = `?org=${studio.orgId}&level=workspace&id=${studio.workspaces.Research}`
  // On the phone a screen of Settings has only Back, which asks too (settings-area.spec.ts); the avatar is on the menu before it.
  if (!isPhone(page)) {
    const general = `/settings/general${about}`
    await page.goto(base + general)
    const name = page.getByLabel('Workspace name')
    await name.fill('Half typed')

    await activate((await openAvatarMenu(page)).getByRole('menuitem', { name: 'Client Work' }))
    const asked = page.getByRole('dialog', { name: 'Leave without saving?' })
    await activate(asked.getByRole('button', { name: 'Cancel' }))
    await expect(asked).toHaveCount(0)
    await expect(page).toHaveURL(base + general)
    await expect(name).toHaveValue('Half typed')
    // The menu went with the choice; the focus is still on the page.
    await expect(page.locator(':focus')).toHaveCount(1)

    await activate((await openAvatarMenu(page)).getByRole('menuitem', { name: 'Client Work' }))
    await activate(asked.getByRole('button', { name: 'Discard changes' }))
    await expect(page).toHaveURL(new RegExp(`/o/${client.orgId}$`))
    await expect(heading(page)).toBeVisible()
  }

  // The organization in use leads out of Settings, too.
  await page.goto(`${base}${isPhone(page) ? '/settings' : '/settings/accessibility'}${about}`)
  await activate((await openAvatarMenu(page)).getByRole('menuitem', { name: 'Studio' }))
  await expect(page).toHaveURL(today(studio, 'Research'))
})

test('a long list scrolls, and a long name is cut off', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  await signInRoot(page, base)
  const first = await organization(page, base, 'A very long organization name that cannot fit in any menu at all')
  for (let i = 1; i <= 24; i++) await organization(page, base, `Organization ${i}`)
  await page.goto(`${base}/o/${first.orgId}`)
  const menu = await openAvatarMenu(page)
  const list = menu.getByRole('group', { name: 'Organizations' })
  await expect(menu).toBeInViewport({ ratio: 1 })
  await expect(menu.getByRole('menuitem', { name: 'Sign out' })).toBeInViewport({ ratio: 1 })
  expect(await list.evaluate((el) => [el.scrollHeight > el.clientHeight, el.scrollWidth - el.clientWidth])).toEqual([true, 0])
  const last = list.getByRole('menuitem', { name: 'Organization 24' })
  await expect(last).not.toBeInViewport()
  await last.scrollIntoViewIfNeeded()
  await activate(last)
  await expect(heading(page)).toBeFocused()
  await expect((await openRail(page)).getByTestId('context-org')).toHaveText('Organization 24')
})

test('the phone’s avatar sheet switches organizations too', async ({ page, freshRoot }) => {
  test.skip(!isPhone(page), 'the sheet is the phone’s')
  const base = freshRoot.baseURL
  await signInRoot(page, base)
  const studio = await organization(page, base, 'Studio', 'Research')
  await organization(page, base, 'Client Work')
  await page.goto(`${base}/o/${studio.orgId}/w/${studio.workspaces.Research}/today`)
  const avatar = page.getByRole('button', { name: /account menu/ })
  const sheet = page.getByRole('dialog')
  const list = sheet.getByRole('group', { name: 'Organizations' })
  await activate(avatar)
  await expect(list.getByRole('link')).toHaveText(['SStudio', 'CClient Work'])
  await expect(sheet.getByRole('link', { name: 'New organization' })).toBeVisible()
  // Already there: it only closes.
  await activate(list.getByRole('link', { name: 'Studio' }))
  await expect(sheet).toHaveCount(0)
  await expect(avatar).toBeFocused()
  await activate(avatar)
  await activate(list.getByRole('link', { name: 'Client Work' }))
  await expect(sheet).toHaveCount(0)
  await expect(heading(page)).toBeFocused()
  await activate(avatar)
  await activate(list.getByRole('link', { name: 'Studio' }))
  await expect(page).toHaveURL(today(studio, 'Research'))
})

test('the palette finds a workspace of another organization', async ({ page, freshRoot }) => {
  test.skip(isPhone(page), 'the palette opens from a keyboard')
  const base = freshRoot.baseURL
  await signInRoot(page, base)
  const studio = await organization(page, base, 'Studio')
  const client = await organization(page, base, 'Client Work', 'Website')
  await page.goto(`${base}/o/${studio.orgId}`)
  await expect(heading(page)).toBeVisible()
  await page.keyboard.press('ControlOrMeta+k')
  const command = page.getByTestId('palette-command').filter({ hasText: 'Switch to Website in Client Work' })
  await expect(page.getByTestId('palette-command').first()).toBeVisible()
  await expect(command).toHaveCount(0)
  await page.getByTestId('palette-input').fill('website')
  await activate(command)
  await expect(page).toHaveURL(new RegExp(`/o/${client.orgId}/w/${client.workspaces.Website}$`))
  await expect((await openRail(page)).getByTestId('workspace-name')).toHaveText('Website')
})
