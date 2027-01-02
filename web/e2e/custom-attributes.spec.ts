import { activate } from './test.ts'
import type { Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { choose, expectChosen } from './control-helpers.ts'
import { closeAttributes, cmd, firstOrg, isPhone, openAttributes, openEmptyFields } from './kb-helpers.ts'

// BEN-46 (FR-49): custom issue attributes. An admin adds them in the
// organization's or a workspace's settings ("N of 20"); every issue of the
// workspace's projects shows them after Parent, folded while empty, with an input per type; a
// value the server refuses shows its reason in place; values survive a
// reload and show in the activity; a read-only user sees the values only.

const PASSWORD = 'member password 1234'

async function signInAs(browser: Browser, base: string, username: string): Promise<Page> {
  const ctx = await browser.newContext({ baseURL: base, storageState: { cookies: [], origins: [] } })
  const page = await ctx.newPage()
  await page.goto(base + '/login')
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await activate(page.getByRole('button', { name: 'Sign in to Nucleus' }))
  await expect(page).not.toHaveURL(/\/login/, { timeout: 10_000 })
  return page
}

// WebKit: a refused value stayed in the field when the write and its revert landed in one render.
test('define custom attributes and set them on an issue', { tag: '@webkit' }, async ({ page, browser, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Custom space' }, base)
  const org = await firstOrg(page.request, base)
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Fields', keyPrefix: 'FLD' }, base)
  const reader = (await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username: 'reader', password: PASSWORD }, base)).id
  await cmd(page.request, 'org.GrantRole', { orgId, userId: reader, resourceKind: 'project', resourceId: project.id, role: 'read_only' }, base)
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title: 'Measure it' }, base)

  // ---- settings: the organization's, then the workspace's ---------------------
  await page.goto(`${base}/settings/statuses?org=${orgId}&level=org`)
  const orgAttrs = page.getByTestId('issue-attributes')
  await expect(orgAttrs.getByTestId('attribute-count')).toHaveText('0 of 20')
  await orgAttrs.getByTestId('new-attribute-name').fill('Team')
  await choose(orgAttrs.getByTestId('new-attribute-type'), 'Select')
  await orgAttrs.getByTestId('new-attribute-options').fill('Core, Web')
  await activate(orgAttrs.getByTestId('add-attribute'))
  await expect(page.getByTestId('announcer')).toHaveText('Added attribute Team')
  await expect(orgAttrs.getByTestId('attribute-row')).toHaveCount(1)
  await expect(orgAttrs.getByTestId('attribute-options')).toHaveValue('Core, Web')

  await page.goto(`${base}/settings/statuses?org=${orgId}&level=workspace&id=${org.wsId}`)
  const wsAttrs = page.getByTestId('issue-attributes')
  await expect(wsAttrs.getByTestId('inherited-attributes')).toContainText('Team')
  await wsAttrs.getByTestId('new-attribute-name').fill('Points')
  await choose(wsAttrs.getByTestId('new-attribute-type'), 'Number')
  await wsAttrs.getByTestId('add-attribute').press('Enter')
  await expect(wsAttrs.getByTestId('attribute-row')).toHaveCount(1)
  await expect(wsAttrs.getByTestId('attribute-count')).toHaveText('2 of 20')
  // A name that already applies is refused with its reason.
  const name = wsAttrs.getByTestId('new-attribute-name')
  await expect(name).toHaveValue('')
  await name.fill('team')
  await activate(wsAttrs.getByTestId('add-attribute'))
  await expect(wsAttrs.getByTestId('attribute-error')).toHaveText('An attribute with that name already applies here.')

  // ---- the issue view -------------------------------------------------------
  await page.goto(`${base}/o/${orgId}/issue/${issue.key}`)
  await expect(page.getByTestId('issue-title')).toBeFocused()
  await openEmptyFields(page)
  const fields = isPhone(page) ? page.getByRole('dialog', { name: 'Attributes' }) : page.getByTestId('issue-view')
  await expect(page.getByTestId('custom-attribute').getByTestId('attr-label')).toHaveText(['Team', 'Points'])
  await choose(fields.getByLabel('Team'), 'Web')
  const points = fields.getByLabel('Points')
  await points.fill('lots')
  await points.press('Enter')
  await expect(fields.getByTestId('custom-Points-error')).toHaveText('Use a number.')
  await expect(points).toHaveValue('')
  await points.fill('5')
  await points.press('Enter')
  await expect(fields.getByTestId('custom-Points-error')).toHaveCount(0)
  await expect.poll(async () => (await (await page.request.get(`${base}/api/v1/o/${orgId}/issue/${issue.key}`)).json()).issue.custom).toEqual({ Team: 'Web', Points: 5 })
  await page.reload()
  await openAttributes(page)
  await expectChosen(fields.getByLabel('Team'), 'Web')
  await expect(fields.getByLabel('Points')).toHaveValue('5')
  await closeAttributes(page)
  await expect(page.getByTestId('timeline').getByTestId('timeline-event').filter({ hasText: 'changed the Team' })).toBeVisible()

  // ---- a read-only user sees the values only ----------------------------------
  const other = await signInAs(browser, base, 'reader')
  await other.goto(`${base}/o/${orgId}/issue/${issue.key}`)
  await openAttributes(other)
  await expect(other.getByTestId('custom-Team-readonly')).toHaveText('Web')
  await expect(other.getByTestId('custom-Points-readonly')).toHaveText('5')
  await expect(other.getByTestId('custom-attribute').locator('input, select, button')).toHaveCount(0)
  await other.context().close()

  // ---- deleting an attribute takes it off every issue --------------------------
  await page.goto(`${base}/settings/statuses?org=${orgId}&level=workspace&id=${org.wsId}`)
  await activate(page.getByRole('button', { name: 'Delete attribute Points' }))
  await activate(page.getByTestId('confirm-delete-attribute'))
  await expect(page.getByTestId('announcer')).toHaveText('Deleted attribute Points')
  await expect.poll(async () => (await (await page.request.get(`${base}/api/v1/o/${orgId}/issue/${issue.key}`)).json()).issue.custom).toEqual({ Team: 'Web' })
})
