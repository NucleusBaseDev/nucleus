import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test, type Page } from './test.ts'
import { cmd, createFolder, createPage, expandFolders, isolatedOrg, isPhone, openRail, readTree, row as treeRow, showAs, uniq, type Org } from './kb-helpers.ts'

// Undo after a status change, a move and trash: the one message that offers
// it, by pointer and by keyboard, offline, and when someone else changed the
// item meanwhile.

type Issue = { id: string; key: string; statusId: string; parentId: string }
type Status = { id: string; name: string }

const message = (page: Page) => page.getByTestId('message')
const undo = (page: Page) => message(page).getByRole('button', { name: 'Undo' })
const announcer = (page: Page) => page.getByTestId('announcer')
const issueRow = (page: Page, title: string) => page.getByTestId('issue-row').filter({ has: page.getByTestId('row-title').getByText(title, { exact: true }) })
const titles = (page: Page) => page.getByTestId('row-title')

/** A project with these issues, the first one on top. */
async function setUp(page: Page, names: string[]) {
  const org = await isolatedOrg(page.request, 'Undo')
  const project = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'House', keyPrefix: 'HSE' })
  const made: Record<string, Issue> = {}
  for (const title of names.toReversed()) made[title] = await cmd<Issue>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title })
  const list = `/o/${org.orgId}/p/HSE`
  const statuses = (await (await page.request.get(`/api/v1/o/${org.orgId}/projects/${project.id}/issues`)).json()).statuses as Status[]
  const stored = async (title: string) => (await (await page.request.get(`/api/v1/o/${org.orgId}/issue/${made[title].key}`)).json()).issue as Issue
  const statusOf = async (title: string) => { const { statusId } = await stored(title); return statuses.find((s) => s.id === statusId)?.name }
  /** How many status changes the issue's history holds. */
  const history = async (title: string) => {
    const { entries } = await (await page.request.get(`/api/v1/o/${org.orgId}/issues/${made[title].id}/timeline`)).json()
    return (entries as { command?: string }[]).filter((e) => e.command === 'issues.SetStatus').length
  }
  return { org, project, made, list, statuses, stored, statusOf, history }
}

async function setStatus(page: Page, title: string, name: string) {
  await activate(issueRow(page, title).getByTestId('status-button'))
  await activate(page.getByRole('menuitemradio', { name, exact: true }))
}

test('a status change is taken back, as a change of its own in the history', async ({ page }) => {
  const { made, list, statusOf, history } = await setUp(page, ['Alder', 'Birch'])
  await page.goto(list)
  await setStatus(page, 'Alder', 'In progress')
  await expect(message(page)).toContainText(`${made.Alder.key} moved to In progress`)
  await expect(announcer(page)).toHaveText(`${made.Alder.key} moved to In progress`)
  // Another action replaces the message.
  await setStatus(page, 'Birch', 'Review')
  await expect(message(page)).toHaveCount(1)
  await expect(message(page)).toContainText(`${made.Birch.key} moved to Review`)
  await expect.poll(() => statusOf('Birch')).toBe('Review')

  const tabs = page.getByRole('navigation', { name: 'Main' })
  if (isPhone(page)) {
    const [bar, below] = [await message(page).boundingBox(), await tabs.boundingBox()]
    expect(bar!.y + bar!.height).toBeLessThanOrEqual(below!.y)
  }
  await activate(undo(page))
  await expect(message(page)).toHaveCount(0)
  await expect(announcer(page)).toHaveText('Move undone')
  await expect.poll(() => statusOf('Birch')).toBe('Todo')
  expect(await statusOf('Alder')).toBe('In progress')
  await expect.poll(() => history('Birch')).toBe(2)
})

test('the keyboard takes back a change with Ctrl+Z, F6 or the palette, and the row gets the focus', async ({ page }) => {
  test.skip(isPhone(page), 'a phone has no keys')
  const { list, statusOf } = await setUp(page, ['Alder', 'Birch'])
  await page.goto(list)
  const link = issueRow(page, 'Birch').getByRole('link')
  const change = async () => {
    await setStatus(page, 'Birch', 'In progress')
    await expect(undo(page)).toBeVisible()
    await expect.poll(() => statusOf('Birch')).toBe('In progress')
  }
  const undone = async () => {
    await expect(message(page)).toHaveCount(0)
    await expect(link).toBeFocused()
    await expect.poll(() => statusOf('Birch')).toBe('Todo')
  }
  await change()
  // While typing, the keys belong to the field.
  await page.getByTestId('quick-add').fill('Draft')
  await page.getByTestId('quick-add').press('ControlOrMeta+z')
  await expect(undo(page)).toBeVisible()
  await page.getByTestId('quick-add').fill('')
  await issueRow(page, 'Alder').getByRole('link').focus()
  await page.keyboard.press('ControlOrMeta+z')
  await undone()

  await change()
  await page.keyboard.press('F6')
  await expect(undo(page)).toBeFocused()
  await page.keyboard.press('Enter')
  await undone()

  await change()
  await page.keyboard.press('ControlOrMeta+k')
  await page.getByTestId('palette').getByRole('combobox').fill('>undo last')
  await page.keyboard.press('Enter')
  await expect(undo(page)).toBeFocused()
  await page.keyboard.press('Enter')
  await undone()

  await page.keyboard.press('?')
  await expect(page.getByTestId('shortcut-undo.keys')).toBeVisible()
  await expect(page.getByTestId('shortcut-message.focus')).toContainText('F6')
})

test('a move in the order by hand and to another column goes back to its place', async ({ page }) => {
  const { org, project, made, list, statusOf } = await setUp(page, ['Alder', 'Birch', 'Cedar'])
  const order = async () => (await (await page.request.get(`/api/v1/o/${org.orgId}/projects/${project.id}/issues?sort=manual`)).json()).issues.map((i: { title: string }) => i.title)
  await page.goto(`${list}?sort=manual`)
  await activate(issueRow(page, 'Birch').getByTestId('row-menu-button'))
  await activate(page.getByTestId('row-menu').getByRole('menuitem', { name: 'Move up' }))
  await expect(titles(page)).toHaveText(['Birch', 'Alder', 'Cedar'])
  await expect(message(page)).toContainText(`${made.Birch.key} moved up in Todo, now position 1`)
  await activate(undo(page))
  await expect(titles(page)).toHaveText(['Alder', 'Birch', 'Cedar'])
  await expect.poll(order).toEqual(['Alder', 'Birch', 'Cedar'])

  await showAs(page, 'Board')
  const card = page.getByTestId('board-card').filter({ hasText: 'Alder' })
  await activate(card.getByTestId('card-menu-button'))
  await activate(page.getByTestId('card-menu').getByRole('menuitemradio', { name: 'In progress' }))
  await expect.poll(() => statusOf('Alder')).toBe('In progress')
  await activate(undo(page))
  await expect.poll(() => statusOf('Alder')).toBe('Todo')
  await expect(page.locator('[data-testid="board-column"]', { has: card }).getByTestId('board-card')).toHaveCount(3)
  await expect.poll(order).toEqual(['Alder', 'Birch', 'Cedar'])
  await expect(card.getByRole('link')).toBeFocused()
})

test('a page moved to another folder goes back', async ({ page }) => {
  const org: Org = await isolatedOrg(page.request, 'Undo pages')
  const [from, to] = [await createFolder(page.request, org, 'Plans'), await createFolder(page.request, org, 'Archive')]
  const id = await createPage(page.request, org, { folderId: from, name: 'Notes' })
  const folder = async () => (await readTree(page.request, org)).pages.find((p) => p.id === id)?.folderId
  await page.goto(`/o/${org.orgId}/page/${id}`)
  await openRail(page)
  await expandFolders(page, 'Plans')
  await activate(treeRow(page, 'Notes').getByRole('button', { name: 'More actions for Notes' }))
  await activate(page.getByRole('menuitem', { name: 'Move to…' }))
  await activate(page.getByRole('dialog', { name: 'Move “Notes” to…' }).getByRole('button', { name: 'Archive', exact: true }))
  await expect.poll(folder).toBe(to)
  // On a phone the tree is a sheet over the message.
  if (isPhone(page)) await page.keyboard.press('Escape')
  await expect(message(page)).toContainText('Notes moved to Archive')
  await activate(undo(page))
  await expect.poll(folder).toBe(from)
  if (isPhone(page)) return
  await expect(page.getByTestId('kb-path')).toContainText('Plans')
  await expect(treeRow(page, 'Notes')).toBeFocused()
})

for (const keep of [false, true]) {
  test(`a trashed issue comes back with its sub-issues${keep ? ' that stayed' : ''}`, async ({ page }) => {
    const { org, made, list, stored } = await setUp(page, ['Roof', 'Gutter', 'Fence'])
    await cmd(page.request, 'issues.SetParent', { orgId: org.orgId, issueId: made.Gutter.id, parentId: made.Roof.id })
    await page.goto(`/o/${org.orgId}/issue/${made.Roof.key}`)
    await expect(page.getByTestId('sub-issue')).toHaveCount(1)
    await activate(page.getByTestId('item-more'))
    await activate(page.getByTestId('issue-trash'))
    const dialog = page.getByTestId('issue-trash-dialog')
    await dialog.getByTestId(keep ? 'sub-issues-detach' : 'sub-issues-trash').check()
    await activate(dialog.getByTestId('issue-trash-confirm'))
    // The message stays for the list that opens.
    await expect(page).toHaveURL(new RegExp(`${list}$`))
    await expect(issueRow(page, 'Roof')).toHaveCount(0)
    await expect(message(page)).toContainText(`${made.Roof.key}${keep ? '' : ' and 1 sub-issue'} moved to the trash`)
    await activate(undo(page))
    await expect(titles(page)).toHaveText(['Roof', 'Gutter', 'Fence'])
    await expect(announcer(page)).toHaveText('Move to trash undone')
    // The screen is ahead of the server, which doesn't find the issue until it is restored.
    await expect.poll(async () => (await stored('Gutter') as Issue | undefined)?.parentId).toBe(made.Roof.id)
  })
}

test('an issue done on Today comes back with Undo', async ({ page }) => {
  const { org, project } = await setUp(page, [])
  // Today lists a member's own issues; the instance's first user is no member here.
  const [userId, username, password] = [uuidv7(), uniq('undo').replace(' ', '-'), 'member password 1234']
  await cmd(page.request, 'org.CreateUser', { userId, username, password })
  await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'org', resourceId: org.orgId, role: 'editor' })
  const issue = await cmd<Issue>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Call' })
  await cmd(page.request, 'issues.SetAssignee', { orgId: org.orgId, issueId: issue.id, assigneeId: userId })
  await cmd(page.request, 'issues.SetDueDate', { orgId: org.orgId, issueId: issue.id, dueDate: '2026-12-01' })
  await page.context().clearCookies()
  expect((await page.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password } } })).ok()).toBe(true)
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/today`)
  const today = page.getByRole('region', { name: 'Due' }).getByTestId('today-row').filter({ hasText: 'Call' })
  await activate(today.getByRole('button', { name: /change status/ }))
  await activate(page.getByRole('menuitemradio', { name: 'Done', exact: true }))
  await expect(today).toHaveCount(0)
  await expect(message(page)).toContainText(`${issue.key} moved to Done`)
  await activate(undo(page))
  await expect(today.getByRole('link')).toBeFocused()
})

test('an item that someone else changed is left alone', async ({ page }) => {
  const { org, made, list, statuses, statusOf, history } = await setUp(page, ['Alder'])
  await page.goto(list)
  await setStatus(page, 'Alder', 'In progress')
  await expect.poll(() => statusOf('Alder')).toBe('In progress')
  await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: made.Alder.id, statusId: statuses.find((s) => s.name === 'Review')!.id })
  await activate(undo(page))
  await expect(message(page)).toContainText(`${made.Alder.key} was changed in the meantime. Nothing was undone.`)
  await expect(undo(page)).toHaveCount(0)
  await expect(issueRow(page, 'Alder').getByTestId('status-button')).toHaveAccessibleName('Status: Review, change status')
  expect(await statusOf('Alder')).toBe('Review')
  expect(await history('Alder')).toBe(2)
  await activate(message(page).getByRole('button', { name: 'Dismiss' }))
  await expect(message(page)).toHaveCount(0)
})

test('a change that waits offline is taken back in order, and the view’s end takes the message', async ({ page, context }) => {
  const { list, statusOf, history } = await setUp(page, ['Alder'])
  await page.goto(list)
  const status = issueRow(page, 'Alder').getByTestId('status-button')
  await expect(status).toBeVisible()
  await context.setOffline(true)
  await setStatus(page, 'Alder', 'Review')
  await activate(undo(page))
  await expect(status).toHaveAccessibleName('Status: Todo, change status')
  await context.setOffline(false)
  await expect.poll(() => history('Alder')).toBe(2)
  expect(await statusOf('Alder')).toBe('Todo')

  await setStatus(page, 'Alder', 'Review')
  await expect(message(page)).toBeVisible()
  await activate(issueRow(page, 'Alder').getByRole('link'))
  await expect(page.getByTestId('issue-view')).toBeVisible()
  await expect(message(page)).toHaveCount(0)

  // On the issue itself the message keeps clear of the comment box.
  await page.getByTestId('issue-status').press('Enter')
  await page.getByRole('menuitemradio', { name: 'Done', exact: true }).press('Enter')
  await expect(message(page)).toContainText('moved to Done')
  if (isPhone(page)) {
    const [bar, box] = [await message(page).boundingBox(), await page.getByTestId('comment-composer').boundingBox()]
    expect(bar!.y + bar!.height).toBeLessThanOrEqual(box!.y)
  }
  await activate(undo(page))
  await expect.poll(() => statusOf('Alder')).toBe('Review')
})
