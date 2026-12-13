import type { APIRequestContext, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { cmd, firstOrg, openRail } from './kb-helpers.ts'

// FEN-52, FEN-56, FEN-57 (BEN-30, BEN-36, BEN-37): one settings layout at
// every level, with each value's state and source; the workspace KB switch
// (confirmed off, content kept); a lock above makes a level read-only; and
// the status template a new project copies.

async function signInWithOrg(page: Page, base: string) {
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Settings space' }, base)
  return firstOrg(page.request, base)
}

const kbOn = async (request: APIRequestContext, base: string, orgId: string) =>
  ((await (await request.get(`${base}/api/v1/orgs/${orgId}`)).json()) as { workspaces: { kbEnabled: boolean }[] }).workspaces[0].kbEnabled

const settingRow = (page: Page, key: string) => page.locator(`[data-testid="setting-row"][data-key="${key}"]`)

test('level settings: KB switch, lock from above, templates', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  const org = await signInWithOrg(page, base)

  // The avatar menu opens the current workspace's settings.
  await page.goto(`${base}/o/${org.orgId}`)
  const rail = await openRail(page)
  await rail.getByTestId('avatar').click()
  await page.getByTestId('menu-settings-workspace').click()
  await expect(page.getByRole('heading', { name: 'Settings', level: 1 })).toBeVisible()
  await expect(page.getByTestId('settings-level')).toHaveValue(`workspace:${org.wsId}`)

  // The first workspace's KB is its own "on".
  const kb = settingRow(page, 'kb_enabled')
  await expect(kb.getByTestId('setting-state')).toHaveText('Set here')
  await expect(kb.getByTestId('setting-kb_enabled')).toHaveAttribute('aria-checked', 'true')

  // Turning it off confirms first and keeps the content.
  await kb.getByTestId('setting-kb_enabled').click()
  await expect(page.getByTestId('kb-off-dialog')).toContainText('are kept')
  await page.getByTestId('confirm-kb-off').click()
  await expect(kb.getByTestId('setting-kb_enabled')).toHaveAttribute('aria-checked', 'false')
  await expect.poll(() => kbOn(page.request, base, org.orgId)).toBe(false)

  // Revert to inherited: the default (off) applies.
  await kb.getByTestId('setting-revert').click()
  await expect(kb.getByTestId('setting-state')).toHaveText('Default')

  // The organization turns it on and locks it: the workspace shows it locked, read-only.
  await page.getByTestId('settings-level').selectOption(`org:${org.orgId}`)
  const orgKb = settingRow(page, 'kb_enabled')
  await orgKb.getByTestId('setting-kb_enabled').click()
  await expect(orgKb.getByTestId('setting-kb_enabled')).toHaveAttribute('aria-checked', 'true')
  await orgKb.getByTestId('setting-lock').click()
  await expect(orgKb.getByTestId('setting-lock')).toHaveAttribute('aria-pressed', 'true')
  await expect.poll(() => kbOn(page.request, base, org.orgId)).toBe(true)

  await page.getByTestId('settings-level').selectOption(`workspace:${org.wsId}`)
  const locked = settingRow(page, 'kb_enabled')
  await expect(locked.getByTestId('setting-state')).toHaveText('Locked by organization')
  await expect(locked.getByTestId('setting-kb_enabled')).toHaveAttribute('aria-disabled', 'true')
  await expect(locked.getByTestId('setting-revert')).toHaveCount(0)
  // The server refuses a write below the lock.
  await expect(
    cmd(page.request, 'settings.Set', { orgId: org.orgId, level: 'workspace', scopeId: org.wsId, key: 'kb_enabled', value: false }, base),
  ).rejects.toThrow(/locked/)

  // The organization's status template: rename Todo to Ready; new projects copy it.
  await page.getByTestId('settings-level').selectOption(`org:${org.orgId}`)
  const statuses = settingRow(page, 'status_template')
  await statuses.getByLabel('Status 2 name').fill('Ready')
  await statuses.getByTestId('template-save').click()
  await expect(statuses.getByTestId('setting-state')).toHaveText('Set here')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Templated', keyPrefix: 'TPL' }, base)
  const list = await (await page.request.get(`${base}/api/v1/o/${org.orgId}/projects/${project.id}/issues`)).json()
  expect((list.statuses as { name: string }[]).map((s) => s.name)).toEqual(['Backlog', 'Ready', 'In progress', 'Review', 'Done'])

  // The instance retention policy shows its effective value with no edit actions.
  await page.getByTestId('settings-level').selectOption('instance:')
  const retention = settingRow(page, 'version_retention')
  await expect(retention.getByTestId('setting-version_retention')).toHaveText('3 days')
  await expect(retention.getByRole('button')).toHaveCount(0)
  await expect(
    cmd(page.request, 'settings.Set', { level: 'instance', key: 'version_retention', value: 7 }, base),
  ).rejects.toThrow(/read-only/)

  // A project level shows its own statuses, types and labels.
  await page.goto(`${base}/settings/level?org=${org.orgId}&level=project&id=${project.id}`)
  await expect(page.getByTestId('settings-level')).toHaveValue(`project:${project.id}`)
  await expect(page.getByTestId('project-catalog')).toBeVisible()
})
