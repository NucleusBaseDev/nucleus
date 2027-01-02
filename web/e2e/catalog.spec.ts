import { activate } from './test.ts'
import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { choose } from './control-helpers.ts'
import { cmd, firstOrg } from './kb-helpers.ts'

// FEN-42, FEN-58 (BEN-24, BEN-38): a project's statuses, issue types and
// labels in its settings: add, rename, reorder and delete, with a status
// in use refused with its count, and the new status usable on an issue.

async function signInWithProject(page: Page, base: string) {
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Catalog space' }, base)
  const org = await firstOrg(page.request, base)
  const project = await cmd<{ id: string; keyPrefix: string }>(
    page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Flow', keyPrefix: 'FLW' }, base)
  return { org, project }
}

const rows = (page: Page, kind: string) => page.getByTestId(`catalog-${kind}`).getByTestId('catalog-row')

test('manage a project’s statuses, issue types and labels', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { org, project } = await signInWithProject(page, base)
  await page.goto(`${base}/settings/level?org=${org.orgId}&level=project&id=${project.id}`)
  const statuses = page.getByTestId('catalog-status')
  await expect(rows(page, 'status')).toHaveCount(5)

  // Add a Done-category status; rename it in place.
  await statuses.getByTestId('new-status-name').fill('Deployed')
  await choose(statuses.getByLabel('New status category'), 'Done')
  await activate(statuses.getByTestId('add-status'))
  await expect(rows(page, 'status')).toHaveCount(6)
  const field = statuses.getByLabel('Status Deployed name')
  await field.fill('Shipped')
  await field.press('Enter')
  await expect(statuses.getByLabel('Status Shipped name')).toBeVisible()

  // Reorder inside the Done category: Shipped moves above Done.
  await activate(statuses.getByRole('button', { name: 'Move Shipped up' }))
  await expect(rows(page, 'status').nth(4).getByRole('textbox')).toHaveValue('Shipped')

  // A status in use is refused with the count.
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue',
    { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Ship it', status: 'Shipped' }, base)
  expect(issue.key).toBe('FLW-1')
  await page.reload()
  await activate(statuses.getByRole('button', { name: 'Delete status Shipped' }))
  await expect(statuses.getByTestId('catalog-error')).toHaveText('1 issue uses Shipped. Move it to another status first.')

  // Issue types: add and delete one.
  const types = page.getByTestId('catalog-type')
  await types.getByTestId('new-type-name').fill('Chore')
  await activate(types.getByTestId('add-type'))
  await expect(rows(page, 'type')).toHaveCount(4)
  await activate(types.getByRole('button', { name: 'Delete issue type Chore' }))
  await expect(rows(page, 'type')).toHaveCount(3)

  // Labels: add one with a colour; a duplicate is refused; delete confirms.
  const labels = page.getByTestId('catalog-label')
  await labels.getByTestId('new-label-name').fill('Design')
  await labels.getByRole('radio', { name: 'Violet' }).check()
  await activate(labels.getByTestId('add-label'))
  await expect(rows(page, 'label')).toHaveCount(1)
  await expect(rows(page, 'label').getByRole('img', { name: 'Violet' })).toBeVisible()
  await labels.getByTestId('new-label-name').fill('design')
  await activate(labels.getByTestId('add-label'))
  await expect(labels.getByTestId('catalog-error')).toContainText('already has a label')
  await activate(labels.getByRole('button', { name: 'Delete label Design' }))
  await expect(page.getByTestId('delete-label-dialog')).toContainText('loses it')
  await activate(page.getByTestId('confirm-delete-label'))
  await expect(rows(page, 'label')).toHaveCount(0)

  // The changes are in the workspace's activity, about the project.
  await page.goto(`${base}/o/${org.orgId}/w/${org.wsId}/activity`)
  const oldest = page.getByTestId('activity-row').last()
  await activate(oldest.getByTestId('activity-show'))
  await expect(oldest.getByTestId('change-lines')).toContainText('changed the statuses')

  // The list shows the new status's group.
  await page.goto(`${base}/o/${org.orgId}/p/FLW`)
  const shipped = page.getByRole('button', { name: 'Shipped 1' })
  await expect(shipped).toHaveAttribute('aria-expanded', 'false')
  await activate(shipped)
  await expect(page.getByTestId('issue-row').filter({ hasText: 'Ship it' })).toBeVisible()
})
