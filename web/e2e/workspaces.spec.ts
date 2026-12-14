import { activate } from './test.ts'
import type { Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { cmd, firstOrg, openRail } from './kb-helpers.ts'

// FEN-44, FEN-55 (BEN-35): the workspace card opens the switcher; an
// organization admin creates a workspace, validated in place, which opens
// (its KB off by default) and joins the switcher; an editor sees no
// "New workspace".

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
  await activate(rail.getByTestId('workspace-card'))
  const menu = page.getByTestId('workspace-menu')
  await expect(menu).toBeVisible()
  return menu
}

test('switch and create workspaces from the workspace card', async ({ page, browser, freshRoot }) => {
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
  // Keyboard: Escape closes the menu and returns focus to the card.
  await other.keyboard.press('Escape')
  await expect((await openRail(other)).getByTestId('workspace-card')).toBeFocused()
})
