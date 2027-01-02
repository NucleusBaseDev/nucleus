import { activate } from './test.ts'
import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { choose } from './control-helpers.ts'
import { cmd, firstOrg } from './kb-helpers.ts'

// FEN-42, FEN-58 (BEN-24, BEN-38): a project's statuses, issue types and
// labels in its settings: add, rename, reorder and remove, with a question
// where the issues of a status go, and the new status usable on an issue.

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

/** Chooses an action in the menu of a row. */
async function rowAction(page: Page, name: string, action: string) {
  await activate(page.getByRole('button', { name: `Actions for ${name}`, exact: true }))
  await activate(page.getByRole('menuitem', { name: action, exact: true }))
}

test('manage a project’s statuses, issue types and labels', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  const { org, project } = await signInWithProject(page, base)
  await page.goto(`${base}/settings/statuses?org=${org.orgId}&level=project&id=${project.id}`)
  const statuses = page.getByTestId('catalog-status')
  await expect(rows(page, 'status')).toHaveCount(5)

  // Add a Done status; rename it in place.
  await activate(statuses.getByRole('button', { name: 'New status' }))
  await statuses.getByTestId('new-status-name').fill('Deployed')
  await choose(statuses.getByLabel('New status kind'), 'Done')
  await activate(statuses.getByTestId('add-status'))
  await expect(rows(page, 'status')).toHaveCount(6)
  const field = statuses.getByLabel('Status Deployed name')
  await field.fill('Shipped')
  await field.press('Enter')
  await expect(statuses.getByLabel('Status Shipped name')).toBeVisible()

  // Move up in its menu: inside the Done kind, above Done.
  await rowAction(page, 'Shipped', 'Move up')
  await expect(page.getByTestId('announcer')).toHaveText('Shipped moved to position 5 of 6')
  await expect(rows(page, 'status').nth(4).getByRole('textbox')).toHaveValue('Shipped')

  // Removing a status in use asks where its issues go.
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue',
    { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Ship it', status: 'Shipped' }, base)
  expect(issue.key).toBe('FLW-1')
  await rowAction(page, 'Shipped', 'Remove')
  const ask = page.getByTestId('move-issues')
  await expect(ask).toContainText('1 issue uses this status.')
  await activate(ask.getByRole('button', { name: 'Cancel' }))
  await expect(statuses.getByRole('button', { name: 'Actions for Shipped' })).toBeFocused()
  await expect(rows(page, 'status')).toHaveCount(6)
  await rowAction(page, 'Shipped', 'Remove')
  await choose(ask.getByLabel('Move it to'), 'Review')
  await activate(ask.getByRole('button', { name: 'Move and remove' }))
  await expect(ask).toHaveCount(0)
  await expect(rows(page, 'status')).toHaveCount(5)
  await expect(statuses.getByRole('button', { name: 'New status' })).toBeFocused()

  // Issue types: add and remove one.
  const types = page.getByTestId('catalog-type')
  await activate(types.getByRole('button', { name: 'New issue type' }))
  await types.getByTestId('new-type-name').fill('Chore')
  await activate(types.getByTestId('add-type'))
  await expect(rows(page, 'type')).toHaveCount(4)
  await rowAction(page, 'Chore', 'Remove')
  await expect(rows(page, 'type')).toHaveCount(3)

  // Labels: add one with a colour; a duplicate is refused; removing one confirms.
  const labels = page.getByTestId('catalog-label')
  await activate(labels.getByRole('button', { name: 'New label' }))
  await labels.getByTestId('new-label-name').fill('Design')
  await labels.getByRole('radio', { name: 'Violet' }).check()
  await activate(labels.getByTestId('add-label'))
  await expect(rows(page, 'label')).toHaveCount(1)
  await expect(rows(page, 'label').getByRole('img', { name: 'Violet' })).toBeVisible()
  await activate(labels.getByRole('button', { name: 'New label' }))
  await labels.getByTestId('new-label-name').fill('design')
  await activate(labels.getByTestId('add-label'))
  await expect(labels.getByTestId('name-problem')).toHaveText('This name is already in the list.')
  await labels.getByTestId('new-label-name').press('Escape')
  await rowAction(page, 'Design', 'Remove…')
  await expect(page.getByTestId('delete-label-dialog')).toContainText('loses it')
  await activate(page.getByTestId('delete-label-dialog-confirm'))
  await expect(rows(page, 'label')).toHaveCount(0)

  // The changes are in the workspace's activity, about the project.
  await page.goto(`${base}/o/${org.orgId}/w/${org.wsId}/activity`)
  const oldest = page.getByTestId('activity-row').last()
  await activate(oldest.getByTestId('activity-show'))
  await expect(oldest.getByTestId('change-lines')).toContainText('changed the statuses')

  // The issue is where it was sent, and its own history says so.
  await page.goto(`${base}/o/${org.orgId}/p/FLW`)
  await expect(page.getByRole('button', { name: 'Review 1' })).toBeVisible()
  await page.goto(`${base}/o/${org.orgId}/issue/${issue.key}`)
  await expect(page.getByTestId('timeline').getByTestId('timeline-event').filter({ hasText: 'changed the status' })).toBeVisible()
})
