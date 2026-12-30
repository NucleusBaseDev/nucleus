import { activate } from './test.ts'
import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { closeViewControls, cmd, firstOrg, isPhone, openViewControls } from './kb-helpers.ts'

// FEN-67, FEN-68 (FR-40, FR-47): filter, sort and group a project's list.
// Typing filters without a reload; the Filter menu combines filters, shows a
// count and Clear; filtered to empty offers Clear filters; sort and group
// follow their menus; the view lives in the address and is remembered per
// project; J/K follow it and Back returns to it.

const titles = (page: Page) => page.getByTestId('issue-list').getByTestId('row-title')

test('filter, sort and group the list; the view is kept and remembered', async ({ page, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Filter space' }, base)
  const org = await firstOrg(page.request, base)
  const project = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Flow', keyPrefix: 'FLW' }, base)
  const bug = uuidv7()
  await cmd(page.request, 'issues.CreateLabel', { orgId, projectId: project.id, labelId: bug, name: 'Bug', color: 'red' }, base)
  const made: Record<string, string> = {}
  for (const [title, status] of [['Fix login', 'Todo'], ['Login page copy', 'In progress'], ['Paint the shed', 'Todo'], ['Archive logs', 'Done']]) {
    const i = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title }, base)
    await cmd(page.request, 'issues.SetStatus', { orgId, issueId: i.id, status }, base)
    made[title] = i.key
  }
  await cmd(page.request, 'issues.ChangeLabels', { orgId, issueId: (await (await page.request.get(`${base}/api/v1/o/${orgId}/issue/${made['Fix login']}`)).json()).issue.id, add: [bug], remove: [] }, base)

  const url = `${base}/o/${orgId}/p/${project.keyPrefix}`
  await page.goto(url)
  await expect(titles(page)).toHaveCount(3)
  await activate(page.getByRole('button', { name: 'Done 1' }))
  await expect(titles(page)).toHaveCount(4)

  // Typing filters as you type, no reload.
  await page.evaluate(() => { (window as unknown as { marker: number }).marker = 1 })
  await openViewControls(page)
  await page.getByTestId('filter-text').fill('LOGIN')
  await closeViewControls(page)
  await expect(titles(page)).toHaveText(['Fix login', 'Login page copy'])
  await expect(page).toHaveURL(/q=LOGIN/)
  expect(await page.evaluate(() => (window as unknown as { marker?: number }).marker)).toBe(1)
  await expect(page.getByTestId('filter-button')).toHaveAccessibleName('Filter, 1 on')

  // The Filter menu: Status Todo, combined with the text.
  await activate(page.getByTestId('filter-button'))
  // The phone's sheet lists every filter's choices; the desktop's menu has a submenu for each.
  if (!isPhone(page)) await activate(page.getByTestId('filter-status'))
  await activate(page.getByTestId('filter-status-menu').getByRole(isPhone(page) ? 'checkbox' : 'menuitemcheckbox', { name: 'Todo' }))
  await page.keyboard.press('Escape')
  if (!isPhone(page)) await page.keyboard.press('Escape')
  await expect(titles(page)).toHaveText(['Fix login'])
  await expect(page.getByTestId('filter-button')).toHaveAccessibleName('Filter, 2 on')

  // Filtered to empty, then Clear filters.
  await openViewControls(page)
  await page.getByTestId('filter-text').fill('zzz')
  await closeViewControls(page)
  await expect(page.getByTestId('filtered-empty')).toContainText('No issues match these filters.')
  await activate(page.getByRole('button', { name: 'Clear filters' }))
  await expect(titles(page)).toHaveCount(4)
  await openViewControls(page)
  await expect(page.getByTestId('filter-text')).toHaveValue('')
  await closeViewControls(page)
  await expect(page.getByTestId('filter-clear')).toHaveCount(0)

  // Sort by title, no grouping: one ordered list.
  await openViewControls(page)
  await activate(page.getByTestId('sort-button'))
  await activate(page.getByTestId('sort-menu').getByRole('menuitemradio', { name: 'Title' }))
  await activate(page.getByTestId('group-button'))
  await activate(page.getByTestId('group-menu').getByRole('menuitemradio', { name: 'No grouping' }))
  await closeViewControls(page)
  await expect(titles(page)).toHaveText(['Archive logs', 'Fix login', 'Login page copy', 'Paint the shed'])
  await expect(page).toHaveURL(/sort=title/)

  // Grouped by label: Bug, then No label.
  await openViewControls(page)
  await activate(page.getByTestId('group-button'))
  await activate(page.getByTestId('group-menu').getByRole('menuitemradio', { name: 'Label' }))
  await closeViewControls(page)
  await expect(page.getByTestId('issue-list').getByTestId('group-name')).toHaveText(['Bug', 'No label'])

  // J/K follow the view; Back returns to it.
  await activate(page.getByTestId('issue-list').getByRole('link', { name: /Login page copy/ }))
  await expect(page.getByTestId('issue-position')).toContainText('3 / 4')
  await page.keyboard.press('j')
  await expect(page.getByTestId('issue-key')).toHaveText(made['Paint the shed'])
  await activate(page.getByTestId('issue-back'))
  await expect(page).toHaveURL(/group=label/)
  await expect(page.getByTestId('issue-list').getByTestId('group-name')).toHaveText(['Bug', 'No label'])

  // Remembered per project: the plain address opens the same view.
  await page.goto(url)
  await expect(page).toHaveURL(/sort=title/)
  await expect(page.getByTestId('issue-list').getByTestId('group-name')).toHaveText(['Bug', 'No label'])
})
