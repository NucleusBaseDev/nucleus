import { activate } from './test.ts'
import type { Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { cmd, firstOrg, isPhone, itemAction, openRail } from './kb-helpers.ts'

// FEN-33 / BEN-3: root adds users in Settings › Users; a user with no role
// sees the "no access yet" state; a Read-only user reads a page with no edit
// affordances, and the server refuses their writes.

const READER_PASSWORD = 'reader password 1234'

async function signInAs(browser: Browser, base: string, username: string, password: string): Promise<Page> {
  const ctx = await browser.newContext({ baseURL: base, storageState: { cookies: [], origins: [] } })
  const page = await ctx.newPage()
  await page.goto(base + '/login')
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await activate(page.getByRole('button', { name: 'Sign in to Nucleus' }))
  return page
}

test('root adds a user; read-only reads without edit controls; writes are refused', async ({ page, browser, freshRoot }) => {
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })

  // Users, from the no-organization state.
  await activate(page.getByTestId('manage-users'))
  await expect(page.getByRole('heading', { name: 'Users' })).toBeVisible()
  await expect(page.getByTestId('user-row').filter({ hasText: 'root · You' })).toBeVisible()
  for (const name of ['reader', 'reader']) {
    await activate(page.getByTestId('add-user'))
    await page.getByTestId('new-username').fill(name)
    await page.getByTestId('new-password').fill('initial test password')
    await activate(page.getByTestId('confirm-add-user'))
  }
  // The second add is refused inline and the dialog stays open.
  await expect(page.getByTestId('username-error')).toHaveText('Username taken')
  await expect(page.getByTestId('add-user-dialog')).toBeVisible()
  await activate(page.getByRole('button', { name: 'Cancel' }))
  await expect(page.getByTestId('user-row').filter({ hasText: 'reader' })).toHaveCount(1)

  await activate(page.getByTestId('reset-password'))
  await page.getByTestId('reset-new-password').fill(READER_PASSWORD)
  await page.getByTestId('reset-confirm-password').fill(READER_PASSWORD)
  await activate(page.getByTestId('confirm-reset-password'))
  await expect(page.getByTestId('users-notice')).toContainText('Password reset for reader')
  const creator = page.getByTestId('user-creator-toggle')
  await activate(creator)
  await expect(creator).toBeChecked()
  await activate(creator)
  await expect(creator).not.toBeChecked()

  // With no role, the reader sees the empty state.
  const reader = await signInAs(browser, base, 'reader', READER_PASSWORD)
  await expect(reader.getByTestId('no-access')).toBeVisible({ timeout: 10_000 })
  await expect(reader.getByRole('heading', { name: 'You don\'t have access to anything yet.' })).toBeVisible()

  // Root creates an organization and a page, and grants Read-only on the workspace.
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Grant space' }, base)
  const org = await firstOrg(page.request, base)
  const { users } = await (await page.request.get(base + '/api/v1/users')).json()
  const readerId = (users as { id: string; username: string }[]).find((u) => u.username === 'reader')!.id
  const pid = uuidv7()
  await cmd(page.request, 'kb.CreatePage', { orgId, pageId: pid, folderId: org.homeId, name: 'Shared notes' }, base)

  // Give the role from Members. The default is Read-only.
  // Members lists the grant; root is never listed.
  await page.goto(`${base}/settings/members?org=${orgId}`)
  await page.getByTestId('member-level').selectOption(`workspace:${org.wsId}`)
  await page.getByTestId('grant-user').selectOption(readerId)
  await activate(page.getByTestId('grant'))
  await expect(page.getByTestId('member-row').filter({ hasText: 'reader' })).toContainText('Read-only')
  await expect(page.getByTestId('member-row').filter({ hasText: 'root' })).toHaveCount(0)

  // The reader reads the page: no Edit, no tree menu, no New in Knowledge.
  await reader.goto(`${base}/o/${orgId}/page/${pid}`)
  await expect(reader.getByTestId('page-title')).toHaveText('Shared notes', { timeout: 10_000 })
  await expect(await itemAction(reader, 'history-toggle')).toBeVisible()
  await expect(reader.getByTestId('edit-toggle')).toHaveCount(0)
  await expect(reader.getByTestId('save-version')).toHaveCount(0)
  if (isPhone(reader)) await reader.keyboard.press('Escape')
  const rail = await openRail(reader)
  await expect(rail.getByRole('treeitem', { name: 'Shared notes' })).toBeVisible()
  await expect(rail.getByRole('button', { name: 'New in Knowledge' })).toHaveCount(0)
  await expect(rail.getByRole('button', { name: 'More actions for Shared notes' })).toHaveCount(0)

  // The server refuses the reader's write.
  await expect(cmd(reader.request, 'kb.RenamePage', { orgId, pageId: pid, name: 'Mine' }, base)).rejects.toThrow(/403/)

  // FEN-36/37: the reader sees an issue's type and priority but can't change them.
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Shared work', keyPrefix: 'SHR' }, base)
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title: 'Ranked', type: 'Bug', priority: 'high' }, base)
  await reader.goto(`${base}/o/${orgId}/issue/${issue.key}`)
  await expect(reader.getByTestId('issue-priority-readonly')).toContainText('High', { timeout: 10_000 })
  await expect(reader.getByTestId('issue-type-readonly')).toContainText('Bug')
  await expect(reader.getByTestId('issue-priority')).toHaveCount(0)
  await expect(reader.getByTestId('issue-type')).toHaveCount(0)
  await reader.keyboard.press('p')
  await reader.keyboard.press('t')
  await expect(reader.getByTestId('priority-menu')).toHaveCount(0)
  await expect(reader.getByTestId('type-menu')).toHaveCount(0)
  await expect(cmd(reader.request, 'issues.SetPriority', { orgId, issueId: issue.id, priority: 'low' }, base)).rejects.toThrow(/403/)
  await expect(cmd(reader.request, 'issues.SetType', { orgId, issueId: issue.id, type: 'Task' }, base)).rejects.toThrow(/403/)

  // FEN-264, FEN-265: no invitation to write, no room left for a text, and no comment box.
  await expect(reader.getByTestId('add-description')).toHaveCount(0)
  await expect(reader.getByTestId('comment-composer')).toHaveCount(0)
  expect((await reader.getByTestId('editor').boundingBox())!.height).toBeLessThan(60)

  // Revoked: the next request no longer finds the organization.
  await activate(page.getByTestId('revoke-member'))
  await expect(page.getByTestId('member-row')).toHaveCount(0)
  const after = await reader.request.get(`${base}/api/v1/orgs/${orgId}`)
  expect(after.status()).toBe(404)
  await reader.context().close()
})
