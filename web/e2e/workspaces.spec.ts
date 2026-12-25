import { activate } from './test.ts'
import type { Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { cmd, firstOrg, openRail } from './kb-helpers.ts'

// FEN-44, FEN-55 (BEN-35), FEN-176: the context row opens the switcher; an
// organization admin creates a workspace, validated in place, which opens
// (its KB off by default) and joins the switcher; an editor sees no
// "New workspace", "New organization" or "New project". The switcher lists
// every organization's workspaces, finds one by name, and switches by
// pointer and keyboard.

const EDITOR_PASSWORD = 'editor password 1234'

async function signInAs(browser: Browser, base: string, username: string, password: string): Promise<Page> {
  const ctx = await browser.newContext({ baseURL: base, storageState: { cookies: [], origins: [] } })
  const page = await ctx.newPage()
  await page.goto(base + '/login')
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await activate(page.getByRole('button', { name: 'Sign in to Nucleus' }))
  await expect(page).not.toHaveURL(/\/login/, { timeout: 10_000 })
  return page
}

async function openSwitcher(page: Page) {
  const rail = await openRail(page)
  await activate(rail.getByTestId('context-row'))
  const menu = page.getByTestId('workspace-menu')
  await expect(menu).toBeVisible()
  return menu
}

test('switch and create workspaces from the context row', async ({ page, browser, freshRoot }) => {
  test.slow() // two users, two browser contexts
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Studio' }, base)
  const org = await firstOrg(page.request, base)
  await page.goto(`${base}/o/${orgId}`)

  // One workspace, checked; root may add one.
  let menu = await openSwitcher(page)
  await expect(menu.getByRole('menuitem', { name: 'Studio' })).toHaveAttribute('aria-current', /^(true|page)$/)
  await activate(menu.getByTestId('new-workspace'))

  // A duplicate name (case ignored) is refused in place.
  const dialog = page.getByTestId('new-workspace-dialog')
  await dialog.getByTestId('workspace-name-input').fill('studio')
  await expect(dialog.getByTestId('workspace-name-error')).toContainText('already a workspace')
  await dialog.getByTestId('workspace-name-input').fill('Design')
  await expect(dialog.getByTestId('workspace-name-error')).toHaveCount(0)
  await activate(dialog.getByTestId('create-workspace'))

  // The new workspace opens Today, even though its KB is off.
  await expect(page.getByRole('heading', { name: 'Today', exact: true })).toBeVisible()
  await expect(page).toHaveURL(/\/w\/[0-9a-f-]+\/today$/)
  const designWorkspace = new URL(page.url()).pathname.split('/')[4]
  const rail = await openRail(page)
  await expect(rail.getByTestId('workspace-name')).toHaveText('Design')

  // The workspace home remains reachable and reports its disabled KB.
  await page.goto(`${base}/o/${orgId}/w/${designWorkspace}`)
  await expect(page.getByTestId('workspace-home')).toContainText('Knowledge is off for Design')

  // The switcher lists both; switching back opens the first workspace's Today.
  menu = await openSwitcher(page)
  await expect(menu.getByRole('menuitem', { name: 'Design' })).toHaveAttribute('aria-current', /^(true|page)$/)
  await activate(menu.getByRole('menuitem', { name: 'Studio' }))
  await expect(page).toHaveURL(new RegExp(`/w/${org.wsId}/today$`))
  await expect((await openRail(page)).getByTestId('workspace-name')).toHaveText('Studio')

  // An editor of the first workspace sees the switcher without "New workspace".
  const editor = await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username: 'editor', password: EDITOR_PASSWORD }, base)
  await cmd(page.request, 'org.GrantRole', { orgId, userId: editor.id, resourceKind: 'workspace', resourceId: org.wsId, role: 'editor' }, base)
  const other = await signInAs(browser, base, 'editor', EDITOR_PASSWORD)
  await other.goto(`${base}/o/${orgId}`)
  const otherMenu = await openSwitcher(other)
  await expect(otherMenu.getByRole('menuitem', { name: 'Studio' })).toBeVisible()
  await expect(otherMenu.getByTestId('new-workspace')).toHaveCount(0)
  await expect(otherMenu.getByTestId('new-org')).toHaveCount(0)
  // Keyboard: Escape closes the menu and returns focus to the row.
  await other.keyboard.press('Escape')
  const otherRail = await openRail(other)
  await expect(otherRail.getByTestId('context-row')).toBeFocused()
  // Not a workspace admin: no "+" for New project.
  await expect(otherRail.getByTestId('rail-projects')).toBeVisible()
  await expect(otherRail.getByRole('button', { name: 'New project' })).toHaveCount(0)

  // The create-organization permission does not grant workspace administration.
  await cmd(page.request, 'org.SetOrgCreator', { userId: editor.id, allowed: true }, base)
  await other.reload()
  const creatorMenu = await openSwitcher(other)
  await expect(creatorMenu.getByTestId('new-org')).toBeVisible()
  await expect(creatorMenu.getByTestId('new-workspace')).toHaveCount(0)
  await other.context().close()
})

test('the switcher lists workspaces across organizations, filters, and switches by keyboard and pointer (FEN-176)', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const studio = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId: studio, name: 'Studio' }, base)
  const research = await cmd<{ id: string }>(page.request, 'org.CreateWorkspace', { orgId: studio, workspaceId: uuidv7(), name: 'Research' }, base)
  const client = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId: client, name: 'Client Work' }, base)
  const website = await cmd<{ id: string }>(page.request, 'org.CreateWorkspace', { orgId: client, workspaceId: uuidv7(), name: 'Website' }, base)
  await page.goto(`${base}/o/${studio}/w/${research.id}/today`)
  const rail = await openRail(page)
  await expect(rail.getByTestId('context-row')).toHaveAccessibleName('Workspace: Research in Studio, switch workspace')
  await expect(rail.getByTestId('context-org')).toHaveText('Studio')

  // Grouped by organization, the current one checked; root may add a workspace and an organization.
  let menu = await openSwitcher(page)
  await expect(menu.getByRole('group', { name: 'Studio' }).getByRole('menuitem', { name: 'Research' })).toHaveAttribute('aria-current', /^(true|page)$/)
  await expect(menu.getByRole('group', { name: 'Client Work' }).getByRole('menuitem', { name: 'Website in Client Work' })).toBeVisible()
  await expect(menu.getByTestId('new-workspace')).toBeVisible()
  await expect(menu.getByTestId('new-org')).toBeVisible()

  // Filtering finds a workspace by name; the keyboard chooses it.
  const find = menu.getByTestId('workspace-find')
  await expect(find).toBeFocused()
  await page.keyboard.press('w')
  await expect(find).toHaveValue('w')
  const websiteItem = menu.getByRole('menuitem', { name: 'Website in Client Work' })
  await expect(websiteItem).toBeVisible()
  await websiteItem.hover()
  await expect(find).toBeFocused()
  await page.keyboard.press('e')
  await expect(find).toHaveValue('we')
  await expect(find).toBeFocused()
  await page.keyboard.press('b')
  await expect(find).toHaveValue('web')
  await expect(find).toBeFocused()
  await expect(menu.getByTestId('ctx-list').locator('[role="menuitem"]')).toHaveCount(1)
  await page.keyboard.press('ArrowDown')
  await expect(menu.getByRole('menuitem', { name: 'Website in Client Work' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/o/${client}/w/${website.id}/today$`))
  await expect((await openRail(page)).getByTestId('context-org')).toHaveText('Client Work')
  await expect((await openRail(page)).getByTestId('workspace-name')).toHaveText('Website')

  // A filter that matches nothing says so.
  menu = await openSwitcher(page)
  await page.keyboard.type('zzz')
  await expect(menu.getByRole('status')).toHaveText('No workspace matches “zzz”')
  await page.keyboard.press('Escape')
  await expect((await openRail(page)).getByTestId('context-row')).toBeFocused()

  // The pointer switches back to the other organization.
  menu = await openSwitcher(page)
  await activate(menu.getByRole('menuitem', { name: 'Research in Studio' }))
  await expect(page).toHaveURL(new RegExp(`/o/${studio}/w/${research.id}/today$`))
  await expect((await openRail(page)).getByTestId('workspace-name')).toHaveText('Research')
})

test('a project opens from the rail Projects list and is marked current (FEN-176)', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Lists' }, base)
  const org = await firstOrg(page.request, base)
  for (const [name, keyPrefix] of [['Backend', 'BE'], ['Frontend', 'FE']]) {
    await cmd(page.request, 'issues.CreateProject', { orgId, workspaceId: org.wsId, projectId: uuidv7(), name, keyPrefix }, base)
  }
  await page.goto(`${base}/o/${orgId}/w/${org.wsId}/today`)
  let rail = await openRail(page)
  const list = rail.getByTestId('project-list')
  await expect(list.getByRole('link')).toHaveText(['Backend0', 'Frontend0'])
  await expect(list.locator('[aria-current="page"]')).toHaveCount(0)
  await activate(list.getByRole('link', { name: 'Frontend, 0 open' }))
  await expect(page).toHaveURL(new RegExp(`/o/${orgId}/p/FE$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Frontend', exact: true })).toBeVisible()
  rail = await openRail(page)
  await expect(rail.getByTestId('project-list').getByRole('link', { name: 'Frontend, 0 open' })).toHaveAttribute('aria-current', 'page')
  await expect(rail.getByTestId('project-list').getByRole('link', { name: 'Backend, 0 open' })).not.toHaveAttribute('aria-current', 'page')
  // Collapsing the section is remembered across screens, like Knowledge's.
  await activate(rail.getByRole('button', { name: 'Projects — collapse' }))
  await expect(rail.getByTestId('project-list')).toHaveCount(0)
  await activate(rail.getByTestId('nav-today'))
  await expect(page).toHaveURL(new RegExp(`/w/${org.wsId}/today$`))
  rail = await openRail(page)
  await expect(rail.getByRole('button', { name: 'Projects — expand' })).toBeVisible()
  await expect(rail.getByTestId('project-list')).toHaveCount(0)
})
