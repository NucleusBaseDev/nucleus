import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test, type Page } from './test.ts'
import { closeViewControls, cmd, isolatedOrg, openViewControls, type Org } from './kb-helpers.ts'

// FEN-108 (FR-42, FR-46): the list shows sub-issues under a parent in the
// same group, indented; elsewhere they are rows of their own that name the
// parent. Parents close and open; J/K and the issue view's steps follow the
// nested order; live changes move rows and keep focus.

type Issue = { id: string; key: string }

const issueRow = (page: Page, title: string) => page.getByTestId('issue-row').filter({ hasText: title })
const link = (page: Page, title: string) => issueRow(page, title).getByRole('link')
const toggle = (page: Page, title: string) => issueRow(page, title).getByTestId('sub-issues-toggle')
/** The rows as "level title", in order. */
const shape = (page: Page) =>
  page.getByTestId('issue-row').evaluateAll((rows) => rows.map((r) => `${r.getAttribute('aria-level')} ${/(Roof|Gutter|Nails|Fence|Shed)/.exec(r.textContent ?? '')?.[0]}`))

/** Roof with Gutter (with Nails under it) and Shed; Fence on its own. Newest first: Shed, Fence, Nails, Gutter, Roof. */
async function setUp(page: Page): Promise<{ org: Org; project: { id: string; keyPrefix: string }; made: Record<string, Issue> }> {
  const org = await isolatedOrg(page.request, 'Nesting')
  const project = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'House', keyPrefix: 'HSE' })
  const made: Record<string, Issue> = {}
  for (const [title, parent] of [['Roof'], ['Gutter', 'Roof'], ['Nails', 'Gutter'], ['Fence'], ['Shed', 'Roof']]) {
    made[title] = await cmd<Issue>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title, ...(parent ? { parent: made[parent].key } : {}) })
  }
  await page.goto(`/o/${org.orgId}/p/${project.keyPrefix}`)
  await expect(page.getByTestId('issue-row')).toHaveCount(5)
  return { org, project, made }
}

test('sub-issues nest under their parent, close, and are stepped through in that order', async ({ page }) => {
  const { made } = await setUp(page)
  expect(await shape(page)).toEqual(['1 Fence', '1 Roof', '2 Shed', '2 Gutter', '3 Nails'])
  await expect(page.getByTestId('row-parent')).toHaveCount(0)
  await expect(link(page, 'Gutter')).toHaveAccessibleName(new RegExp(`sub-issue of ${made.Roof.key}`))

  // Each level starts further right, and every title keeps room to be read.
  const lefts = await Promise.all(['Roof', 'Gutter', 'Nails'].map(async (t) => (await link(page, t).boundingBox())!.x))
  expect(lefts[1]).toBeGreaterThan(lefts[0])
  expect(lefts[2]).toBeGreaterThan(lefts[1])
  expect((await issueRow(page, 'Nails').getByTestId('row-title').boundingBox())!.width).toBeGreaterThan(90)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)

  // The arrow closes the parent; the browser remembers it.
  await expect(toggle(page, 'Roof')).toHaveAccessibleName(`Sub-issues of ${made.Roof.key}`)
  await activate(toggle(page, 'Roof'))
  await expect(toggle(page, 'Roof')).toHaveAttribute('aria-expanded', 'false')
  await expect.poll(() => shape(page)).toEqual(['1 Fence', '1 Roof'])
  await expect(page.getByTestId('hidden-sub-issues')).toContainText('0/3')
  await page.reload()
  await expect(page.getByTestId('issue-row')).toHaveCount(2)
  await activate(toggle(page, 'Roof'))
  await expect(page.getByTestId('issue-row')).toHaveCount(5)

  // Keys: J in nested order, ← and → on a parent.
  await link(page, 'Roof').focus()
  await page.keyboard.press('j')
  await expect(link(page, 'Shed')).toBeFocused()
  await page.keyboard.press('j')
  await expect(link(page, 'Gutter')).toBeFocused()
  await page.keyboard.press('ArrowLeft')
  await expect(page.getByTestId('issue-row')).toHaveCount(4)
  await expect(link(page, 'Gutter')).toBeFocused()
  await page.keyboard.press('ArrowRight')
  await page.keyboard.press('j')
  await expect(link(page, 'Nails')).toBeFocused()

  // The issue view steps the same way.
  await link(page, 'Roof').focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/issue/${made.Roof.key}$`))
  await activate(page.getByRole('button', { name: 'Next issue' }))
  await expect(page).toHaveURL(new RegExp(`/issue/${made.Shed.key}$`))
})

test('a sub-issue without its parent in the group is a row that names it', async ({ page }) => {
  const { org, made } = await setUp(page)
  await openViewControls(page)
  await page.getByTestId('filter-text').fill('gutter')
  await closeViewControls(page)
  await expect(page.getByTestId('issue-row')).toHaveCount(1)
  await expect(issueRow(page, 'Gutter').getByTestId('row-parent')).toContainText(made.Roof.key)
  await openViewControls(page)
  await page.getByTestId('filter-text').fill('')
  await closeViewControls(page)
  await expect(page.getByTestId('issue-row')).toHaveCount(5)

  // Changes made elsewhere move the row; focus stays on it.
  await link(page, 'Shed').focus()
  await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: made.Shed.id, status: 'In progress' })
  await expect(issueRow(page, 'Shed').getByTestId('row-parent')).toContainText(made.Roof.key)
  await expect(link(page, 'Shed')).toBeFocused()
  await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: made.Shed.id, status: 'Todo' })
  await expect(issueRow(page, 'Shed')).toHaveAttribute('aria-level', '2')
  await expect(link(page, 'Shed')).toBeFocused()
  await cmd(page.request, 'issues.SetParent', { orgId: org.orgId, issueId: made.Shed.id, parent: made.Fence.key })
  await expect.poll(() => shape(page)).toEqual(['1 Fence', '2 Shed', '1 Roof', '2 Gutter', '3 Nails'])
  await expect(link(page, 'Shed')).toBeFocused()

  // Changed from its own status menu too.
  await issueRow(page, 'Shed').getByTestId('status-button').press('Enter')
  await page.getByTestId('status-menu').getByRole('menuitemradio', { name: 'In progress' }).press('Enter')
  await expect(issueRow(page, 'Shed').getByTestId('row-parent')).toContainText(made.Fence.key)
  await expect(page.getByTestId('status-menu')).toHaveCount(0)
  await expect(link(page, 'Shed')).toBeFocused()
})
