import type { Browser, Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { choose } from './control-helpers.ts'
import { cmd, firstOrg, isPhone, openAttributes } from './kb-helpers.ts'
import { activate } from './test.ts'

const PASSWORD = 'dana password 1234'

async function signIn(page: Page, base: string) {
  await page.goto(base + '/login')
  await page.getByLabel('Username').fill('dana')
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await activate(page.getByRole('button', { name: 'Sign in to Nucleus' }))
}

async function otherBrowser(browser: Browser, base: string) {
  const ctx = await browser.newContext({ baseURL: base, storageState: { cookies: [], origins: [] } })
  return ctx.newPage()
}

/** On a phone, a finger can hit each of these. */
async function expectTouchSize(page: Page, buttons: Locator[]) {
  if (!isPhone(page)) return
  for (const button of buttons) {
    await expect(button).toBeVisible()
    expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  }
}

// Deactivating someone signs them out where they are, keeps their name on their
// work, and stops offering them; activating lets them in again.
test('root deactivates a signed-in person and activates them again', async ({ page, browser, freshRoot }) => {
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Leavers' }, base)
  const org = await firstOrg(page.request, base)
  const dana = await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username: 'dana', password: PASSWORD }, base)
  await cmd(page.request, 'org.CreateUser', { userId: uuidv7(), username: 'bo', password: PASSWORD }, base)
  await cmd(page.request, 'org.GrantRole', { orgId, userId: dana.id, resourceKind: 'workspace', resourceId: org.wsId, role: 'editor' }, base)
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Handover', keyPrefix: 'HND' }, base)
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title: 'Left behind' }, base)
  await cmd(page.request, 'issues.SetAssignee', { orgId, issueId: issue.id, assigneeId: dana.id }, base)

  const theirs = await otherBrowser(browser, base)
  await signIn(theirs, base)
  await theirs.waitForURL((u) => !u.pathname.startsWith('/login'))
  await theirs.goto(`${base}/o/${orgId}/issue/${issue.key}`)
  await expect(theirs.getByText('Left behind').first()).toBeVisible({ timeout: 10_000 })

  // Cancel first: nothing happens, and focus is back on the button.
  await page.goto(`${base}/settings/users?org=${orgId}`)
  const row = page.getByTestId('user-row').filter({ hasText: 'dana' })
  const deactivate = row.getByRole('button', { name: 'Deactivate dana' })
  await expectTouchSize(page, [deactivate, row.getByTestId('reset-password')])
  await activate(deactivate)
  const dialog = page.getByRole('dialog', { name: 'Deactivate dana?' })
  await expect(dialog).toContainText('access tokens end for good')
  await expectTouchSize(page, [dialog.getByRole('button', { name: 'Cancel' }), page.getByTestId('deactivate-dialog-confirm')])
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(deactivate).toBeFocused()

  await activate(deactivate)
  await activate(page.getByTestId('deactivate-dialog-confirm'))
  await expect(page.getByTestId('users-notice')).toHaveText('dana is deactivated. 1 session ended.')
  await expect(row).toContainText('Deactivated')
  const activateButton = row.getByRole('button', { name: 'Activate dana' })
  await expect(activateButton).toBeFocused()

  // Their open tab goes to sign-in by itself, and the right password says why.
  await theirs.waitForURL(/\/login/, { timeout: 15_000 })
  await signIn(theirs, base)
  await expect(theirs.getByTestId('auth-error')).toContainText('This account is deactivated.')

  // Their issue keeps their name, marked; the picker no longer offers them.
  await page.goto(`${base}/o/${orgId}/issue/${issue.key}`)
  await openAttributes(page)
  const assignee = page.getByTestId('issue-assignee')
  await expect(assignee).toContainText('dana (deactivated)', { timeout: 10_000 })
  await activate(assignee)
  const picker = page.getByTestId('assignee-picker')
  await expect(picker.getByRole('option', { name: 'Unassigned' })).toBeVisible()
  await expect(picker.getByRole('option', { name: 'dana' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await page.goto(`${base}/o/${orgId}/p/HND`)
  await expect(page.getByTitle('dana (deactivated)').first()).toBeVisible({ timeout: 10_000 })

  await page.goto(`${base}/settings/members?org=${orgId}`)
  await choose(page.getByTestId('member-level'), `${org.name} (workspace)`)
  await expect(page.getByTestId('member-row').filter({ hasText: 'dana' })).toContainText('Deactivated')
  const person = page.getByTestId('grant-user')
  if (isPhone(page)) await expect(person.locator('option:not([hidden])')).toHaveText(['bo'])
  else {
    await activate(person)
    await expect(page.getByRole('option')).toHaveText(['bo'])
    await page.keyboard.press('Escape')
  }

  await page.goto(`${base}/settings/users?org=${orgId}`)
  await activate(activateButton)
  await expect(page.getByTestId('users-notice')).toContainText('dana is active again')
  await expect(deactivate).toBeFocused()
  await signIn(theirs, base)
  await theirs.waitForURL((u) => !u.pathname.startsWith('/login'))
  await theirs.goto(`${base}/o/${orgId}/issue/${issue.key}`)
  await openAttributes(theirs)
  await expect(theirs.getByTestId('issue-assignee')).toHaveText(/dana$/, { timeout: 10_000 })
  await theirs.context().close()
})
