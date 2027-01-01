import { activate } from './test.ts'
import { fileURLToPath } from 'node:url'
import type { APIRequestContext, Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { expectChosen } from './control-helpers.ts'
import { chooseLevel, cmd, firstOrg, isPhone, openRail } from './kb-helpers.ts'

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

  // The footer's Settings menu opens the current workspace's settings.
  await page.goto(`${base}/o/${org.orgId}`)
  const rail = await openRail(page)
  await activate(rail.getByTestId('settings-menu'))
  await activate(page.getByTestId('menu-settings-workspace'))
  await expect(page.getByRole('heading', { name: 'Settings', level: 1 })).toBeVisible()
  await expect(page.getByTestId('settings-level')).toHaveAttribute('data-level', `workspace:${org.wsId}`)

  // The first workspace's KB is its own "on".
  const kb = settingRow(page, 'kb_enabled')
  await expect(kb.getByTestId('setting-state')).toHaveText('Set here')
  await expect(kb.getByTestId('setting-kb_enabled')).toHaveAttribute('aria-checked', 'true')

  // Turning it off confirms first and keeps the content.
  await activate(kb.getByTestId('setting-kb_enabled'))
  await expect(page.getByTestId('kb-off-dialog')).toContainText('are kept')
  await activate(page.getByTestId('confirm-kb-off'))
  await expect(kb.getByTestId('setting-kb_enabled')).toHaveAttribute('aria-checked', 'false')
  await expect.poll(() => kbOn(page.request, base, org.orgId)).toBe(false)

  // Revert to inherited: the default (off) applies.
  await activate(kb.getByTestId('setting-revert'))
  await expect(kb.getByTestId('setting-state')).toHaveText('Default')

  // The organization turns it on and locks it: the workspace shows it locked, read-only.
  await chooseLevel(page, 'org', 'Settings space')
  const orgKb = settingRow(page, 'kb_enabled')
  await activate(orgKb.getByTestId('setting-kb_enabled'))
  await expect(orgKb.getByTestId('setting-kb_enabled')).toHaveAttribute('aria-checked', 'true')
  await activate(orgKb.getByTestId('setting-lock'))
  await expect(orgKb.getByTestId('setting-lock')).toHaveAttribute('aria-pressed', 'true')
  await expect.poll(() => kbOn(page.request, base, org.orgId)).toBe(true)

  await chooseLevel(page, 'workspace', 'Settings space')
  const locked = settingRow(page, 'kb_enabled')
  await expect(locked.getByTestId('setting-state')).toHaveText('Locked by organization')
  await expect(locked.getByTestId('setting-kb_enabled')).toHaveAttribute('aria-disabled', 'true')
  await expect(locked.getByTestId('setting-revert')).toHaveCount(0)
  // The server refuses a write below the lock.
  await expect(
    cmd(page.request, 'settings.Set', { orgId: org.orgId, level: 'workspace', scopeId: org.wsId, key: 'kb_enabled', value: false }, base),
  ).rejects.toThrow(/locked/)

  // The organization's status template: rename Todo to Ready; new projects copy it.
  await chooseLevel(page, 'org', 'Settings space')
  const statuses = settingRow(page, 'status_template')
  await statuses.getByLabel('Status 2 name').fill('Ready')
  await activate(statuses.getByTestId('template-save'))
  await expect(statuses.getByTestId('setting-state')).toHaveText('Set here')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Templated', keyPrefix: 'TPL' }, base)
  const list = await (await page.request.get(`${base}/api/v1/o/${org.orgId}/projects/${project.id}/issues`)).json()
  expect((list.statuses as { name: string }[]).map((s) => s.name)).toEqual(['Backlog', 'Ready', 'In progress', 'Review', 'Done'])

  // The instance retention policy shows its effective value with no edit actions.
  await activate(page.getByTestId('settings-level-instance'))
  const retention = settingRow(page, 'version_retention')
  await expect(retention.getByTestId('setting-version_retention')).toHaveText('3 days')
  await expect(retention.getByRole('button')).toHaveCount(0)
  await expect(
    cmd(page.request, 'settings.Set', { level: 'instance', key: 'version_retention', value: 7 }, base),
  ).rejects.toThrow(/read-only/)

  // A project level shows its own statuses, types and labels.
  await page.goto(`${base}/settings/level?org=${org.orgId}&level=project&id=${project.id}`)
  await expect(page.getByTestId('settings-level')).toHaveAttribute('data-level', `project:${project.id}`)
  await expect(page.getByTestId('project-catalog')).toBeVisible()
})

test('branding, theme preview, inherited defaults and a local backup', async ({ page, freshRoot }) => {
  const base = freshRoot.baseURL
  const { orgId, wsId } = await signInWithOrg(page, base)
  await page.goto(`${base}/settings/level?org=${orgId}&level=workspace&id=${wsId}`)
  const name = page.getByLabel('Workspace name', { exact: true })
  await name.fill('Design studio')
  await activate(page.getByRole('button', { name: 'Save name' }))
  await expect(page.getByTestId('settings-level').getByRole('button', { name: 'Workspace: Design studio' })).toHaveAttribute('aria-current', 'location')
  await activate(page.getByRole('tab', { name: 'Theme' }))
  const editor = page.getByRole('region', { name: 'Theme editor' })
  await activate(editor.getByRole('button', { name: 'Graphite' }))
  await activate(editor.getByRole('button', { name: 'Preview' }))
  const preview = page.getByRole('dialog', { name: 'Theme preview' })
  // All of it: the browser rounds its share of the screen to just under 1.
  await expect(preview).toBeInViewport({ ratio: 0.999 })
  await activate(preview.getByRole('radio', { name: 'Dark' }))
  await expect(preview.getByRole('radio', { name: 'Dark' })).toBeChecked()
  await activate(preview.getByRole('button', { name: 'Apply to workspace' }))
  await expect(editor.getByText('Set here')).toBeVisible()
  await page.reload()
  await expect(name).toHaveValue('Design studio')
  await activate(page.getByRole('tab', { name: 'Theme' }))
  await expect(editor.getByRole('button', { name: 'Graphite' })).toHaveAttribute('aria-pressed', 'true')
  await activate(editor.getByRole('button', { name: 'Revert to inherited' }))
  await expect(editor.getByRole('button', { name: 'Nucleus Dark' })).toHaveAttribute('aria-pressed', 'true')

  await activate(page.getByTestId('settings-level-instance'))
  await activate(page.getByRole('tab', { name: 'Backup' }))
  await expectChosen(page.getByRole('combobox', { name: 'Destination' }), 'Local')
  await activate(page.getByRole('button', { name: 'Start backup' }))
  await expect(page.getByText(/Local backup completed/)).toBeVisible({ timeout: 15_000 })
  await expect(page.getByRole('form', { name: 'S3-compatible storage' })).toBeVisible()
})

test('a workspace logo can be uploaded, seen in the phone header, and removed', async ({ page, freshRoot }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  const base = freshRoot.baseURL
  const { orgId, wsId } = await signInWithOrg(page, base)
  const home = `${base}/o/${orgId}/w/${wsId}/today`
  const avatar = page.getByRole('button', { name: /account settings/ })
  const logo = page.getByTestId('phone-header').getByTestId('context-logo').locator('img')
  const openSettings = async () => {
    await activate(avatar)
    await activate(page.getByTestId('menu-settings-workspace'))
    await expect(page.getByTestId('settings-level')).toHaveAttribute('data-level', `workspace:${wsId}`)
  }
  await page.goto(home)
  await openSettings()
  const projectLogos = settingRow(page, 'allow_project_logos').getByRole('switch')
  const before = await projectLogos.getAttribute('aria-checked')
  await activate(projectLogos)
  await expect(projectLogos).toHaveAttribute('aria-checked', before === 'true' ? 'false' : 'true')
  await page.getByLabel('Logo: choose image').setInputFiles(fileURLToPath(new URL('../public/app-icon-192.png', import.meta.url)))
  const remove = page.getByRole('button', { name: 'Remove logo' })
  await expect(remove).toBeEnabled()
  await page.goto(home)
  await expect(logo).toBeVisible()
  await expect.poll(() => logo.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(192)
  await openSettings()
  await activate(remove)
  await expect(remove).toHaveCount(0)
  await page.goto(home)
  await expect(page.getByTestId('phone-header').getByTestId('context-logo')).toBeVisible()
  await expect(logo).toHaveCount(0)
})

const ROOT_NOTE = 'The root user of this Nucleus instance can see and change everything in this organization, without appearing in its member list.'

/** Creates a member with one Read-only role and signs them in, in a browser context of their own. */
async function signedInReader(browser: Browser, rootPage: Page, base: string, orgId: string, resourceKind: 'org' | 'workspace' | 'kb', resourceId: string) {
  const username = `${resourceKind}-reader`
  const password = 'reader password 1234'
  const userId = uuidv7()
  await cmd(rootPage.request, 'org.CreateUser', { userId, username, password }, base)
  await cmd(rootPage.request, 'org.GrantRole', { orgId, userId, resourceKind, resourceId, role: 'read_only' }, base)
  const context = await browser.newContext({ baseURL: base, viewport: rootPage.viewportSize(), storageState: { cookies: [], origins: [] } })
  const page = await context.newPage()
  await page.goto(base + '/login')
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await activate(page.getByRole('button', { name: 'Sign in to Nucleus' }))
  await expect(page.getByLabel('Username')).toHaveCount(0)
  return page
}

test('Settings tells members that root has access, only while it has', async ({ page, browser, freshRoot }) => {
  const base = freshRoot.baseURL
  const org = await signInWithOrg(page, base)
  const { workspaces } = await (await page.request.get(`${base}/api/v1/orgs/${org.orgId}`)).json()
  const note = (p: Page) => p.getByTestId('root-access-note')

  // A Read-only member finds it from the Settings menu, above the tabs, with nothing to dismiss it.
  const reader = await signedInReader(browser, page, base, org.orgId, 'org', org.orgId)
  await reader.goto(`${base}/o/${org.orgId}`)
  await activate((await openRail(reader)).getByTestId('settings-menu'))
  await expect(reader.getByTestId('menu-settings-org')).toBeVisible()
  await expect(reader.getByTestId('menu-settings-overview')).toHaveCount(0)
  await activate(reader.getByTestId('menu-settings-org'))
  await expect(reader.getByTestId('settings-viewonly')).toBeVisible()
  await expect(note(reader)).toHaveText(ROOT_NOTE)
  await expect(note(reader)).toBeInViewport({ ratio: 1 })
  await expect(note(reader).getByRole('button')).toHaveCount(0)
  const noteBox = (await note(reader).boundingBox())!
  const tabsBox = (await reader.getByRole('tablist', { name: 'Settings sections' }).boundingBox())!
  expect(noteBox.y + noteBox.height).toBeLessThanOrEqual(tabsBox.y)

  // Another organization with no level of theirs says so, and Back returns to the one before (FEN-271).
  const otherId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId: otherId, name: 'Knowledge only' }, base)
  const other = await (await page.request.get(`${base}/api/v1/orgs/${otherId}`)).json()
  const readerId = (await (await reader.request.get(`${base}/api/v1/session`)).json()).user.id
  await cmd(page.request, 'org.GrantRole', { orgId: otherId, userId: readerId, resourceKind: 'kb', resourceId: other.workspaces[0].kbId, role: 'read_only' }, base)
  await reader.reload()
  await activate(reader.getByTestId('settings-level-org'))
  await activate(reader.getByRole('menuitemradio', { name: 'Knowledge only' }))
  await expect(reader.getByText('There are no settings for you to view in this organization.')).toBeVisible()
  await reader.goBack()
  await expect(reader.getByTestId('settings-level-org')).toBeVisible()

  // So do members who hold a role only on a workspace, or only on its knowledge base.
  const workspaceReader = await signedInReader(browser, page, base, org.orgId, 'workspace', org.wsId)
  await workspaceReader.goto(`${base}/o/${org.orgId}`)
  await activate((await openRail(workspaceReader)).getByTestId('settings-menu'))
  await activate(workspaceReader.getByTestId('menu-settings-workspace'))
  await expect(note(workspaceReader)).toHaveText(ROOT_NOTE)
  const kbReader = await signedInReader(browser, page, base, org.orgId, 'kb', workspaces[0].kbId)
  await kbReader.goto(`${base}/o/${org.orgId}`)
  if (isPhone(page)) await activate(kbReader.getByRole('button', { name: /account settings/ }))
  else await activate((await openRail(kbReader)).getByTestId('settings-menu'))
  const overview = kbReader.getByTestId('menu-settings-overview')
  await expect(overview).toHaveText('Overview')
  await activate(overview)
  await expect(kbReader).toHaveURL(`${base}/settings/level?org=${org.orgId}`)
  await expect(note(kbReader)).toHaveText(ROOT_NOTE)
  await expect(kbReader.getByTestId('settings-level')).toHaveCount(0)
  // There is no level to choose, so the screen says so and doesn't explain levels (FEN-241).
  const noLevels = kbReader.getByText('There are no settings for you to view in this organization.')
  const lead = kbReader.getByText('A level inherits each setting')
  await expect(noLevels).toBeVisible()
  await expect(lead).toHaveCount(0)
  await kbReader.goto(`${base}/settings/level`)
  await expect(kbReader.getByText('Open Settings from an organization.')).toBeVisible()
  await expect(noLevels).toHaveCount(0)
  await kbReader.goto(`${base}/settings/level?org=${org.orgId}&level=org`)
  await expect(kbReader.getByTestId('not-found')).toBeVisible()

  // The Instance level is about no organization, so it has no note.
  await page.goto(`${base}/settings/level?org=${org.orgId}&level=org`)
  await expect(note(page)).toBeVisible()
  await activate(page.getByTestId('settings-level-instance'))
  await expect(settingRow(page, 'root_access')).toBeVisible()
  await expect(note(page)).toHaveCount(0)

  await cmd(page.request, 'settings.Set', { level: 'instance', key: 'root_access', value: false }, base)
  await reader.reload()
  await expect(reader.getByTestId('settings-viewonly')).toBeVisible()
  await expect(note(reader)).toHaveCount(0)
  await kbReader.goto(`${base}/settings/level?org=${org.orgId}`)
  await expect(noLevels).toBeVisible()
  await expect(note(kbReader)).toHaveCount(0)

  for (const p of [reader, workspaceReader, kbReader]) await p.context().close()
})
