import { activate, expect, test, type APIRequestContext, type Page } from './test.ts'
import { v7 as uuidv7 } from 'uuid'
import { closeAttributes, cmd, firstOrg, leaveIssue, openAttributes, openEmptyFields, type Org } from './kb-helpers.ts'

// FEN-64, FEN-65 (BEN-43, BEN-44): sub-issues and typed links on the issue
// view. Issues created with a parent (as an agent does) are listed under it
// with their status; Back from a sub-issue opened there goes to the parent,
// then to the list; the Parent picker never offers the issue or anything
// below it; links show on both issues with the inverse words; Move to trash
// asks about the sub-issues.

type Project = { id: string; keyPrefix: string; name: string }
type Issue = { id: string; key: string; title: string }

const prefix = () => 'S' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')

const createProject = (request: APIRequestContext, org: Org, name: string) =>
  cmd<Project>(request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name, keyPrefix: prefix() })

const createIssue = (request: APIRequestContext, org: Org, project: Project, title: string, parent?: string) =>
  cmd<Issue>(request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title, ...(parent ? { parent } : {}) })

const read = async (page: Page, org: Org, key: string) => (await (await page.request.get(`/api/v1/o/${org.orgId}/issue/${key}`)).json()).issue

test('sub-issues, the parent picker, Back to the parent, typed links and trash', async ({ page }) => {
  test.slow()
  const org = await firstOrg(page.request)
  const project = await createProject(page.request, org, 'House')
  const roof = await createIssue(page.request, org, project, 'Fix the roof')
  // As an agent does: issue_create with a parent.
  const gutter = await createIssue(page.request, org, project, 'Clear the gutter', roof.key)
  const fence = await createIssue(page.request, org, project, 'Paint the fence')

  // ---- Sub-issues: listed with their status; one added inline --------------
  await page.goto(`/o/${org.orgId}/issue/${roof.key}`)
  const subs = page.getByTestId('sub-issues')
  await expect(subs.getByTestId('sub-issue')).toHaveCount(1)
  await expect(subs.getByTestId('sub-issue').first()).toContainText(gutter.key)
  await expect(subs.getByTestId('sub-issue').first().getByTestId('status-icon')).toBeVisible()
  await activate(subs.getByTestId('add-sub-issue'))
  await page.getByTestId('sub-issue-input').fill('Replace the shingles')
  await page.keyboard.press('Enter')
  await expect(subs.getByTestId('sub-issue')).toHaveCount(2)
  await expect(subs.getByTestId('sub-issue').nth(1)).toContainText(/S\w+-\d+/)
  await expect(subs.getByTestId('sub-issue').nth(1)).toContainText('Replace the shingles')
  await page.keyboard.press('Escape')

  // The parent picker offers neither the issue nor its sub-issues.
  await openEmptyFields(page)
  await activate(page.getByTestId('issue-parent'))
  const picker = page.getByTestId('parent-picker')
  await expect(picker.getByTestId('option-name')).toHaveText(['No parent', `${fence.key} Paint the fence`])
  await page.keyboard.press('Escape')
  await expect(picker).toBeHidden()
  await closeAttributes(page)

  // ---- Back from a sub-issue opened here returns here, then to the list ----
  await activate(subs.getByRole('link', { name: new RegExp(gutter.key) }))
  await expect(page).toHaveURL(new RegExp(`/issue/${gutter.key}$`))
  await openAttributes(page)
  await expect(page.getByTestId('issue-parent')).toHaveAccessibleName(`Parent: ${roof.key} Fix the roof, change parent`)
  await closeAttributes(page)
  await leaveIssue(page)
  await expect(page).toHaveURL(new RegExp(`/issue/${roof.key}$`))
  await leaveIssue(page)
  await expect(page).toHaveURL(new RegExp(`/p/${project.keyPrefix}$`))

  // ---- A parent chosen in the picker; the cycle refusal comes from the server --
  await page.goto(`/o/${org.orgId}/issue/${fence.key}`)
  await openEmptyFields(page)
  await activate(page.getByTestId('issue-parent'))
  const parentFilter = picker.getByRole('combobox')
  await parentFilter.fill('roof')
  const roofOption = picker.getByRole('option', { name: `${roof.key} Fix the roof` })
  await expect(roofOption).toBeVisible()
  await expect(roofOption).toHaveAttribute('data-highlighted', '')
  await parentFilter.press('Enter')
  await expect(page.getByTestId('issue-parent')).toHaveAccessibleName(`Parent: ${roof.key} Fix the roof, change parent`)
  await closeAttributes(page)
  await expect.poll(async () => (await read(page, org, fence.key)).parentId).toBe(roof.id)
  await expect(cmd(page.request, 'issues.SetParent', { orgId: org.orgId, issueId: roof.id, parentId: fence.id })).rejects.toThrow(/cycle/)

  // ---- Typed links: added here, read with the inverse words there ---------
  await activate(page.getByTestId('link-issue'))
  await activate(page.getByTestId('link-relation-menu').getByRole('menuitemradio', { name: 'Blocks' }))
  await page.getByRole('combobox', { name: 'Find an issue' }).fill(gutter.key)
  await expect(page.getByRole('option', { name: new RegExp(gutter.key) })).toBeVisible()
  await page.keyboard.press('Enter')
  const links = page.getByTestId('issue-links')
  await expect(links.getByTestId('issue-link-group')).toHaveCount(1)
  await expect(links.getByTestId('issue-link-group').first()).toContainText('Blocks')
  await expect(links.getByTestId('issue-link').first()).toContainText(gutter.key)

  await page.goto(`/o/${org.orgId}/issue/${gutter.key}`)
  const there = page.getByTestId('issue-links')
  await expect(there.getByTestId('issue-link-group').first()).toContainText('Is blocked by')
  await expect(there.getByTestId('issue-link').first()).toContainText(fence.key)
  await activate(there.getByTestId('issue-link-remove').first())
  await expect(there.getByTestId('issue-link')).toHaveCount(0)
  await page.goto(`/o/${org.orgId}/issue/${fence.key}`)
  await expect(page.getByTestId('add-line').getByTestId('link-issue')).toBeVisible()
  await expect(page.getByTestId('issue-links')).toHaveCount(0)

  // ---- Move to trash asks about the sub-issues; Keep detaches them ---------
  await page.goto(`/o/${org.orgId}/issue/${roof.key}`)
  await expect(page.getByTestId('sub-issue')).toHaveCount(3)
  await activate(page.getByTestId('item-more'))
  await activate(page.getByTestId('issue-trash'))
  const dialog = page.getByTestId('issue-trash-dialog')
  await expect(dialog).toContainText('has 3 sub-issues')
  await dialog.getByTestId('sub-issues-detach').check()
  await activate(dialog.getByTestId('issue-trash-confirm'))
  await expect(page).toHaveURL(new RegExp(`/p/${project.keyPrefix}$`))
  await expect(page.getByTestId('issue-row').filter({ hasText: 'Fix the roof' })).toHaveCount(0)
  await expect(page.getByTestId('issue-row').filter({ hasText: 'Clear the gutter' })).toBeVisible()
  expect((await read(page, org, gutter.key)).parentId).toBe('')
})
