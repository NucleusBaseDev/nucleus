import { activate } from './test.ts'
import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { cmd, firstOrg, isPhone, openSettings } from './kb-helpers.ts'

// FEN-59 (BEN-39; FR-20, FR-21): delete a project, a workspace and an
// organization from their settings, leave them, restore them from the
// level above, and delete permanently after typing the name.

async function setup(page: Page, base: string) {
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Trash space' }, base)
  const org = await firstOrg(page.request, base)
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject',
    { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Flow', keyPrefix: 'FLW' }, base)
  await cmd(page.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title: 'Ship it' }, base)
  const labs = uuidv7()
  await cmd(page.request, 'org.CreateWorkspace', { orgId, workspaceId: labs, name: 'Labs' }, base)
  return { org, project, labs }
}

const level = (base: string, orgId: string, l: string, id?: string, screen = 'general') =>
  `${base}/settings/${screen}?org=${orgId}&level=${l}${id ? `&id=${id}` : ''}`

test('delete, restore and permanently delete a project', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { org, project } = await setup(page, base)

  // Delete from the project's settings: the dialog names what moves, and
  // the app leaves for the workspace.
  await page.goto(level(base, org.orgId, 'project', project.id))
  await activate(page.getByTestId('delete-project'))
  await expect(page.getByTestId('delete-dialog')).toContainText('its issues, statuses, issue types and labels go with it')
  await activate(page.getByTestId('delete-dialog-confirm'))
  await expect(page).toHaveURL(new RegExp(`/o/${org.orgId}/w/${org.wsId}$`))

  // The workspace's trash lists it; Restore brings it back with its issue.
  await page.goto(level(base, org.orgId, 'workspace', org.wsId, 'trash'))
  const row = page.getByTestId('trash-row').filter({ hasText: 'Flow (FLW)' })
  await expect(row).toContainText('1 issue · deleted by')
  await activate(row.getByTestId('trash-restore'))
  await expect(page.getByTestId('trash').getByTestId('trash-empty')).toHaveText('No deleted projects.')
  await page.goto(`${base}/o/${org.orgId}/p/FLW`)
  await expect(page.getByTestId('issue-row').filter({ hasText: 'Ship it' })).toBeVisible()

  // Delete permanently only after typing the name.
  await cmd(page.request, 'history.TrashItem', { orgId: org.orgId, itemKind: 'project', itemId: project.id }, base)
  await page.goto(level(base, org.orgId, 'workspace', org.wsId, 'trash'))
  await activate(page.getByTestId('trash-row').getByTestId('trash-purge'))
  const dialog = page.getByTestId('purge-dialog')
  await expect(dialog).toContainText('its 1 issue, statuses, issue types and labels are deleted for good')
  await expect(dialog.getByTestId('purge-dialog-confirm')).toHaveAttribute('aria-disabled', 'true')
  await dialog.getByTestId('confirm-name').fill('Flow (FLW)')
  await activate(dialog.getByTestId('purge-dialog-confirm'))
  await expect(page.getByTestId('trash').getByTestId('trash-empty')).toBeVisible()
})

test('delete and restore a workspace and an organization', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { org, labs } = await setup(page, base)

  // A workspace goes to its organization's trash; the app leaves it.
  await page.goto(level(base, org.orgId, 'workspace', labs))
  await activate(page.getByTestId('delete-workspace'))
  await expect(page.getByTestId('delete-dialog')).toContainText('knowledge base, pages and projects')
  await activate(page.getByTestId('delete-dialog-confirm'))
  await expect(page).toHaveURL(new RegExp(`/o/${org.orgId}$`))
  await page.goto(level(base, org.orgId, 'org', undefined, 'trash'))
  const row = page.getByTestId('trash-row').filter({ hasText: 'Labs' })
  await expect(row).toContainText('0 projects')
  // The last workspace can't go.
  await page.goto(level(base, org.orgId, 'workspace', org.wsId))
  await activate(page.getByTestId('delete-workspace'))
  await activate(page.getByTestId('delete-dialog-confirm'))
  await expect(page.getByTestId('delete-error')).toContainText('at least one workspace')
  await page.goto(level(base, org.orgId, 'org', undefined, 'trash'))
  await activate(row.getByTestId('trash-restore'))
  await expect(page.getByTestId('trash').getByTestId('trash-empty')).toHaveText('No deleted workspaces.')
  await openSettings(page, 'General')

  // The organization goes to the instance trash, which only root sees.
  await activate(page.getByTestId('delete-org'))
  await expect(page.getByTestId('delete-dialog')).toContainText('Only the instance’s root user can restore it')
  await activate(page.getByTestId('delete-dialog-confirm'))
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible()
  await page.goto(`${base}/settings/organizations`)
  const orgRow = page.getByTestId('trash-row').filter({ hasText: 'Trash space' })
  // The account bar wraps on a phone: nothing is wider than the screen.
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  await activate(orgRow.getByTestId('trash-restore'))
  await expect(page.getByTestId('trash').getByTestId('trash-empty')).toHaveText('No deleted organizations.')
  const { orgs } = await (await page.request.get(`${base}/api/v1/orgs`)).json()
  expect(orgs.map((o: { name: string }) => o.name)).toEqual(['Trash space'])
})

test('an editor trashes the issue they created and restores it, and is not offered it on others', async ({ page, browser, freshRoot }) => {
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Editor space' }, base)
  const { wsId } = await firstOrg(page.request, base)
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: wsId, name: 'Flow', keyPrefix: 'FLW' }, base)
  const password = 'member password 1234'
  const { id: userId } = await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username: 'ana', password }, base)
  await cmd(page.request, 'org.GrantRole', { orgId, userId, resourceKind: 'workspace', resourceId: wsId, role: 'editor' }, base)
  const theirs = await cmd<{ key: string }>(page.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title: 'From root' }, base)

  const ana = await (await browser.newContext({ baseURL: base, storageState: { cookies: [], origins: [] } })).newPage()
  await ana.goto(base + '/login')
  await ana.getByLabel('Username').fill('ana')
  await ana.getByLabel('Password', { exact: true }).fill(password)
  await activate(ana.getByRole('button', { name: 'Sign in to Nucleus' }))
  await expect(ana).not.toHaveURL(/\/login/, { timeout: 10_000 })
  const own = await cmd<{ key: string }>(ana.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title: 'From Ana' }, base)

  await ana.goto(`${base}/o/${orgId}/issue/${theirs.key}`)
  await expect(ana.getByTestId('issue-title')).toHaveText('From root')
  const more = ana.getByRole('button', { name: 'More actions', exact: true })
  if (isPhone(ana)) {
    // The phone keeps Edit in the menu, too.
    await activate(more)
    await expect(ana.getByRole('menuitem', { name: 'Edit', exact: true })).toBeVisible()
    await expect(ana.getByRole('menuitem', { name: 'Move to trash…' })).toHaveCount(0)
  } else {
    await expect(ana.getByRole('button', { name: 'Edit', exact: true }).first()).toBeVisible()
    await activate(more)
    await expect(ana.getByRole('menuitem', { name: 'Save version' })).toBeVisible()
    await expect(ana.getByRole('menuitem', { name: 'Move to trash…' })).toHaveCount(0)
  }

  await ana.goto(`${base}/o/${orgId}/issue/${own.key}`)
  await activate(ana.getByRole('button', { name: 'More actions', exact: true }))
  await activate(ana.getByRole('menuitem', { name: 'Move to trash…' }))
  await activate(ana.getByRole('dialog').getByRole('button', { name: 'Move to trash' }))
  await expect(ana).toHaveURL(/\/p\/FLW$/)
  await ana.goto(`${base}/o/${orgId}/w/${wsId}/trash`)
  await activate(ana.getByRole('button', { name: `Restore ${own.key} From Ana` }))
  await expect(ana.getByTestId('workspace-trash').getByTestId('trash-empty')).toBeVisible()
  await ana.context().close()
})

test('workspace trash restores a page to Home after its deleted folder is purged', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  const { org } = await setup(page, base)
  const { orgId, wsId, homeId } = org
  const folderId = uuidv7()
  const pageId = uuidv7()
  await cmd(page.request, 'kb.CreateFolder', { orgId, folderId, parentId: homeId, name: 'Drafts' }, base)
  await cmd(page.request, 'kb.CreatePage', { orgId, pageId, folderId, name: 'Brief' }, base)
  await cmd(page.request, 'history.TrashItem', { orgId, itemKind: 'page', itemId: pageId }, base)
  await cmd(page.request, 'history.TrashItem', { orgId, itemKind: 'folder', itemId: folderId }, base)

  await page.goto(`${base}/settings/trash?org=${orgId}&level=workspace&id=${wsId}`)
  const trash = page.getByTestId('workspace-trash')
  const restore = trash.getByRole('button', { name: 'Restore Brief' })
  await expect(restore).toBeDisabled()
  await activate(trash.getByRole('button', { name: 'Delete Drafts permanently' }))
  const dialog = page.getByTestId('purge-dialog')
  await expect(dialog).toContainText('all contents trashed with it')
  await expect(dialog.getByTestId('purge-dialog-confirm')).toHaveAttribute('aria-disabled', 'true')
  await dialog.getByTestId('confirm-name').fill('Drafts')
  await activate(dialog.getByTestId('purge-dialog-confirm'))
  await expect(restore).toBeEnabled()
  await activate(restore)
  await expect(trash).toContainText('Restored Brief to Home.')
  await expect(trash.getByTestId('trash-empty')).toBeVisible()
  const read = await page.request.get(`${base}/api/v1/o/${orgId}/pages/${pageId}`)
  expect((await read.json()).folderId).toBe(homeId)
})
