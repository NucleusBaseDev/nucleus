import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test, type Page } from './test.ts'
import { cmd, closeQuickAdd, isolatedOrg, isPhone, openQuickAdd, type Org } from './kb-helpers.ts'

// A project of 1,200 issues loads its list page by page. Its counts, and the
// place of an issue in it, are right from the first page on.

type Project = { id: string; keyPrefix: string; statuses: { id: string; name: string }[] }

const SIZE = 1200
const DONE = 100
const name = (n: number) => `Issue ${String(n).padStart(4, '0')}`

async function createProject(page: Page, org: Org, keyPrefix: string) {
  return cmd<Project>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Big', keyPrefix })
}

/** Issue 0001 to Issue 1200, with the number in the key; the oldest are done. */
async function bigProject(page: Page) {
  const org = await isolatedOrg(page.request, 'Large project')
  const project = await createProject(page, org, 'BIG')
  for (let from = 1; from <= SIZE; from += 100) {
    const issues = Array.from({ length: 100 }, (_, k) => ({ title: name(from + k), status: from + k <= DONE ? 'Done' : 'Todo' }))
    await cmd(page.request, 'issues.CreateIssues', { orgId: org.orgId, projectId: project.id, issues })
  }
  return { org, project }
}

const row = (page: Page, title: string) => page.getByTestId('issue-row').filter({ has: page.getByTestId('row-title').getByText(title, { exact: true }) })
const position = (page: Page) => page.getByTestId('issue-position')

test('the open count and the group counts cover the whole project and follow every change', async ({ page }) => {
  const { org, project } = await bigProject(page)
  // Only the first page: nothing is counted from the rows.
  await page.route('**/issues?cursor=*', (route) => route.abort())
  await page.goto(`/o/${org.orgId}/p/BIG`)
  await expect(page.getByTestId('issue-row')).toHaveCount(200)
  const counts = async (open: number, todo: number, done: number) => {
    await expect(page.getByTestId('project-open-count')).toContainText(`${open} open`)
    await expect(page.getByTestId('group-head').filter({ hasText: 'Todo' })).toHaveText(`Todo${todo}`)
    await expect(page.getByTestId('group-head').filter({ hasText: 'Done' })).toHaveText(`Done${done}`)
    if (!isPhone(page)) await expect(page.getByTestId('project-list').getByRole('link', { name: `Big, ${open} open` })).toBeVisible()
  }
  await counts(1100, 1100, 100)

  // Changes made here.
  await openQuickAdd(page)
  await page.getByTestId('quick-add').fill('One more')
  await page.getByTestId('quick-add').press('Enter')
  await expect(row(page, 'One more').getByTestId('row-key')).toHaveText('BIG-1201')
  await closeQuickAdd(page)
  await counts(1101, 1101, 100)
  await activate(row(page, 'One more').getByTestId('status-button'))
  await activate(page.getByRole('menuitemradio', { name: 'Done' }))
  await counts(1100, 1100, 101)

  // Changes made elsewhere, to issues on no page loaded here.
  const { issue } = await (await page.request.get(`/api/v1/o/${org.orgId}/issue/BIG-50`)).json()
  await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: issue.id, status: 'Todo' })
  await counts(1101, 1101, 100)
  await cmd(page.request, 'history.TrashItem', { orgId: org.orgId, itemKind: 'issue', itemId: issue.id })
  await counts(1100, 1100, 100)

  // The board's columns say the same.
  await page.goto(`/o/${org.orgId}/p/${project.keyPrefix}`)
  await page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }).click()
  await expect(page.getByTestId('board-column').filter({ has: page.getByTestId('column-name').getByText('Todo', { exact: true }) }).getByTestId('column-count')).toHaveText('1100')
})

test('J, K and the position work from the start, the middle and the end, in the view the issue was opened from', async ({ page }) => {
  const { org, project } = await bigProject(page)
  // The place comes from the server: the rest of the list never loads.
  await page.route('**/issues?cursor=*', (route) => route.abort())
  const open = (n: number) => page.goto(`/o/${org.orgId}/issue/BIG-${n}`)
  const at = async (place: string, n: number) => {
    await expect(page.getByTestId('issue-title')).toHaveText(name(n))
    await expect(position(page)).toContainText(place)
    await expect(page.getByText('Loading issue navigation…')).toHaveCount(0)
  }

  // By status, newest first: 1200 to 101 in Todo, then 100 to 1 in Done.
  await open(1200)
  await at('1 of 1200', 1200)
  await expect(page.getByRole('button', { name: 'Previous issue' })).toHaveAttribute('aria-disabled', 'true')
  await page.keyboard.press('j')
  await at('2 of 1200', 1199)
  await open(101)
  await at('1100 of 1200', 101)
  await activate(page.getByRole('button', { name: 'Next issue' }))
  await at('1101 of 1200', 100)
  await page.keyboard.press('k')
  await at('1100 of 1200', 101)
  await open(1)
  await at('1200 of 1200', 1)
  await expect(page.getByRole('button', { name: 'Next issue' })).toHaveAttribute('aria-disabled', 'true')
  await page.keyboard.press('k')
  await at('1199 of 1200', 2)

  // Another view: those with a 0 in front, by title.
  await page.goto(`/o/${org.orgId}/p/BIG?q=${encodeURIComponent('Issue 0')}&sort=title&group=none`)
  await activate(row(page, name(2)).getByRole('link'))
  await at('2 of 999', 2)
  await page.keyboard.press('j')
  await at('3 of 999', 3)

  // The open issue leaves the view: J and K continue from its first issue.
  const todo = project.statuses.find((x) => x.name === 'Todo')!.id
  await page.goto(`/o/${org.orgId}/p/BIG?status=${encodeURIComponent(JSON.stringify([todo]))}`)
  await activate(row(page, name(1190)).getByRole('link'))
  await at('11 of 1100', 1190)
  const { issue } = await (await page.request.get(`/api/v1/o/${org.orgId}/issue/BIG-1190`)).json()
  await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: issue.id, status: 'Done' })
  await expect(position(page)).toHaveText('Not in this view')
  // Said in full, on the phone's one line too.
  expect(await position(page).evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await page.keyboard.press('j')
  await at('1 of 1099', 1200)
})

test('the server places issues in the order the list and the board show', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Same order')
  const project = await createProject(page, org, 'ORD')
  const made: { id: string; key: string }[] = []
  for (const name of ['Bug', 'UI']) await cmd(page.request, 'issues.CreateLabel', { orgId: org.orgId, projectId: project.id, labelId: uuidv7(), name, color: 'sky' })
  // Sub-issues in their parent's group and in another, two levels deep; some with both labels.
  const parents = [undefined, undefined, 0, 1, 2, 0, undefined, 6, 7, 3]
  for (const [k, parent] of parents.entries()) {
    const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', {
      orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: `Same ${k % 3}`, status: ['Todo', 'Todo', 'Backlog'][k % 3], priority: ['high', 'none'][k % 2],
      ...(parent === undefined ? {} : { parent: made[parent].key }),
    })
    made.push(issue)
    const add = [k % 2 ? 'Bug' : '', k % 3 ? 'UI' : ''].filter(Boolean)
    if (add.length) await cmd(page.request, 'issues.ChangeLabels', { orgId: org.orgId, issueId: issue.id, add })
  }
  for (const layout of ['list', 'board']) {
    for (const view of ['sort=title&group=status', 'sort=title&group=label', 'sort=priority&dir=asc&group=none', 'sort=updated&group=priority']) {
      await page.goto(`/o/${org.orgId}/p/ORD?${view}`)
      await page.getByTestId('view-switch').getByRole('radio', { name: layout === 'list' ? 'List' : 'Board' }).click()
      const items = page.getByTestId(layout === 'list' ? 'issue-row' : 'board-card')
      await expect.poll(() => items.count()).toBeGreaterThanOrEqual(made.length)
      const shown = await items.evaluateAll((els) => [...new Set(els.map((e) => e.getAttribute('data-issue-id')))])
      const placed: (string | null)[] = []
      for (const { id } of made) {
        const o = await (await page.request.get(`/api/v1/o/${org.orgId}/projects/${project.id}/issues/overview?${view}&layout=${layout}&issue=${id}`)).json()
        placed[o.position - 1] = id
      }
      expect(placed, `${layout}, ${view}`).toEqual(shown)
    }
  }
})
