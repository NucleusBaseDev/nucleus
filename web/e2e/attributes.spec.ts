import { activate } from './test.ts'
import type { Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, routedTest } from './fresh-server.ts'
import { chooseDay } from './control-helpers.ts'
import { closeAttributes, cmd, enterEdit, firstOrg, isPhone, openAttributes, openQuickAdd } from './kb-helpers.ts'

// FEN-60..63 (BEN-40..42): an issue's assignee, labels and due date. Pickers
// open by click or A, L, D on the issue and A, L, P on a focused list row,
// never while typing; values show at once and survive a reload; a refusal
// snaps back with its reason; overdue rows are marked; read-only users see
// the values without pickers.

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

/** A date `days` from today, YYYY-MM-DD (UTC; far enough from today to be safe in any zone). */
// The local date, as the browser shows it (it shares the runner's time zone); not UTC (FEN-122).
const dayFromNow = (days: number) => {
  const d = new Date()
  d.setDate(d.getDate() + days)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

const rowOf = (page: Page, title: string) => page.getByTestId('issue-row').filter({ hasText: title })

async function setupProject(page: Page, base: string) {
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Attribute space' }, base)
  const org = await firstOrg(page.request, base)
  const project = await cmd<{ id: string; keyPrefix: string; statuses: { id: string; name: string }[] }>(
    page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Flow', keyPrefix: 'FLW' }, base)
  const labelIds: string[] = []
  for (const [name, color] of [['Bug', 'red'], ['UI', 'sky']]) {
    const labelId = uuidv7()
    labelIds.push(labelId)
    await cmd(page.request, 'issues.CreateLabel', { orgId, projectId: project.id, labelId, name, color }, base)
  }
  const ids: Record<string, string> = {}
  for (const [name, role] of [['ana', 'editor'], ['reader', 'read_only']]) {
    ids[name] = (await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username: name, password: PASSWORD }, base)).id
    await cmd(page.request, 'org.GrantRole', { orgId, userId: ids[name], resourceKind: 'project', resourceId: project.id, role }, base)
  }
  const create = (title: string) => cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title }, base)
  const shed = await create('Paint the shed')
  const late = await create('Overdue fence')
  await cmd(page.request, 'issues.SetDueDate', { orgId, issueId: late.id, dueDate: dayFromNow(-3) }, base)
  return { orgId, project, labelIds, ids, shed, late }
}

routedTest('label groups keep one picker on the focused copy and share errors only within the issue', async ({ page, freshRoot }) => {
  routedTest.slow()
  const base = freshRoot.baseURL
  const { orgId, project, labelIds, shed } = await setupProject(page, base)
  await cmd(page.request, 'issues.ChangeLabels', { orgId, issueId: shed.id, add: labelIds, remove: [] }, base)
  await cmd(page.request, 'issues.CreateLabel', { orgId, projectId: project.id, labelId: uuidv7(), name: 'Docs', color: 'sky' }, base)
  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}?group=label`)
  const rows = rowOf(page, 'Paint the shed')
  const other = rowOf(page, 'Overdue fence')
  await expect(rows).toHaveCount(2)
  const link = rows.nth(1).getByRole('link')
  await link.focus()
  for (const key of ['a', 'l', 'p']) {
    await page.keyboard.press(key)
    const picker = page.locator('[data-filter-picker]')
    await expect(picker).toHaveCount(1)
    await expect(picker.getByRole('combobox')).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(link).toBeFocused()
  }

  const refuseStatus = async (row: typeof rows) => {
    await page.route('**/api/v1/cmd/issues.SetStatus', (route) =>
      route.fulfill({ status: 403, json: { code: 'forbidden', message: 'no' } }), { times: 1 })
    await activate(row.getByTestId('status-button'))
    await activate(page.getByRole('menuitemradio', { name: 'In progress' }))
    await expect(row.getByTestId('row-error')).toContainText('access')
  }
  await refuseStatus(other)
  for (const [key, value] of [['a', 'reader'], ['p', 'High'], ['l', 'Docs'], ['status', 'In progress']]) {
    await refuseStatus(rows.first())
    await expect(rows.getByTestId('row-error')).toHaveCount(key === 'status' ? 3 : 2)
    if (key === 'status') {
      await activate(rows.last().getByTestId('status-button'))
      await activate(page.getByRole('menuitemradio', { name: value }))
    } else {
      await link.focus()
      await page.keyboard.press(key)
      const option = page.getByRole('option', { name: value, exact: true })
      if (key === 'p') {
        // Hold the success to distinguish the optimistic change from its acknowledgement.
        let release!: () => void
        const held = new Promise<void>((resolve) => { release = resolve })
        const path = '**/api/v1/cmd/issues.SetPriority'
        await page.route(path, async (route) => {
          await held
          await route.continue()
        }, { times: 1 })
        try {
          await Promise.all([page.waitForRequest(path), activate(option)])
          await expect(rows.getByTestId('row-error')).toHaveCount(2)
        } finally {
          release()
        }
      } else await activate(option)
      if (key === 'l') {
        await page.keyboard.press('Escape')
        await expect(rows).toHaveCount(3)
      }
    }
    await expect(rows.getByTestId('row-error')).toHaveCount(0)
    await expect(other.getByTestId('row-error')).toContainText('access')
  }
})

routedTest('assign, label and date issues from the sidebar and the list', async ({ page, browser, freshRoot }) => {
  routedTest.slow()
  const base = freshRoot.baseURL
  const { orgId, project, ids, shed, late } = await setupProject(page, base)
  const api = async () => (await (await page.request.get(`${base}/api/v1/o/${orgId}/issue/${shed.key}`)).json()).issue

  // ---- the issue view ---------------------------------------------------------
  await page.goto(`${base}/o/${orgId}/issue/${shed.key}`)
  await expect(page.getByTestId('issue-title')).toBeFocused()
  if (!isPhone(page)) {
    await expect(page.getByRole('complementary', { name: 'Attributes' }).getByTestId('attr-label')).toHaveText(['Priority', 'Assignee', 'Type'])
  }
  await openAttributes(page)
  await expect(page.getByTestId('empty-fields')).toHaveText('3 empty fields')
  const assignee = page.getByTestId('issue-assignee')
  await expect(assignee).toHaveAccessibleName('Assignee: Unassigned, change assignee')
  await expect(assignee).toHaveAttribute('aria-keyshortcuts', 'A')
  await closeAttributes(page)

  // A: the people picker, filtered by typing; root is never offered.
  await page.keyboard.press('a')
  const people = page.getByTestId('assignee-picker')
  await expect(people.getByTestId('option-name')).toHaveText(['Unassigned', 'ana', 'reader'])
  await people.getByRole('combobox').fill('AN')
  await expect(people.getByTestId('option-name')).toHaveText(['ana'])
  await page.keyboard.press('Enter')
  await expect(people).toBeHidden()
  await expect(assignee).toHaveAccessibleName('Assignee: ana, change assignee')
  await expect(assignee).toBeFocused()
  await closeAttributes(page)

  // L: labels toggle and the picker stays open; Esc closes it.
  await page.keyboard.press('l')
  const labels = page.getByTestId('labels-picker')
  await activate(labels.getByRole('option', { name: 'UI' }))
  await labels.getByRole('combobox').fill('bu')
  await page.keyboard.press('Enter')
  await expect(labels.getByRole('option', { name: 'Bug' })).toHaveAttribute('aria-selected', 'true')
  await page.keyboard.press('Escape')
  await expect(labels).toBeHidden()
  await expect(page.getByTestId('issue-labels')).toHaveAccessibleName('Labels: Bug, UI, change labels')
  await expect(page.getByTestId('issue-labels')).toBeFocused()
  await closeAttributes(page)

  // D: a day chosen in the month is set at once; the phone's own picker waits for Enter or Set.
  const due = dayFromNow(40)
  await page.keyboard.press('d')
  if (isPhone(page)) {
    await page.getByTestId('due-input').fill(due)
    await page.keyboard.press('Enter')
  } else await chooseDay(page, due)
  await expect(page.getByTestId('due-picker')).toBeHidden()
  await expect(page.getByTestId('issue-due')).toHaveAccessibleName(/^Due date: .+, change due date$/)
  await expect(page.getByTestId('issue-due')).not.toHaveAccessibleName(/overdue/)

  // The letters never fire while typing.
  if (!isPhone(page)) {
    await enterEdit(page)
    await page.keyboard.type('ald')
    await expect(page.locator('[data-filter-picker], [data-testid="due-picker"]')).toHaveCount(0)
    await page.keyboard.press('Escape')
  }

  // Kept after a reload.
  await expect.poll(async () => { const i = await api(); return [i.assigneeId, i.labelIds.length, i.dueDate] }).toEqual([ids.ana, 2, due])
  await page.reload()
  await expect(page.getByTestId('issue-title')).toBeVisible()
  await openAttributes(page)
  await expect(page.getByTestId('issue-assignee')).toHaveAccessibleName('Assignee: ana, change assignee')
  await expect(page.getByTestId('issue-labels')).toHaveAccessibleName('Labels: Bug, UI, change labels')

  // A refusal snaps back and says why: ana left the project after this page read its members.
  await activate(page.getByTestId('issue-assignee'))
  await activate(page.getByTestId('assignee-picker').getByRole('option', { name: 'Unassigned' }))
  await expect(page.getByTestId('issue-assignee')).toHaveAccessibleName('Assignee: Unassigned, change assignee')
  await activate(page.getByTestId('issue-assignee'))
  // Revoke after the option has been chosen, before the write reaches the server.
  await page.route('**/api/v1/cmd/issues.SetAssignee', async (route) => {
    await cmd(page.request, 'org.RevokeRole', { orgId, userId: ids.ana, resourceKind: 'project', resourceId: project.id }, base)
    await route.continue()
  }, { times: 1 })
  await activate(page.getByTestId('assignee-picker').getByRole('option', { name: 'ana' }))
  await expect(page.getByTestId('assignee-error')).toHaveText('Couldn’t change the assignee. That person isn’t a member of this project.')
  await expect(page.getByTestId('issue-assignee')).toHaveAccessibleName('Assignee: Unassigned, change assignee')

  // ---- the list ---------------------------------------------------------------
  await page.goto(`${base}/o/${orgId}/p/${project.keyPrefix}`)
  const shedRow = rowOf(page, 'Paint the shed')
  if (!isPhone(page)) await expect(shedRow.getByTestId('label-chip')).toHaveText(['Bug', 'UI'])
  const lateRow = rowOf(page, 'Overdue fence')
  await expect(lateRow).toHaveAttribute('data-overdue', '')
  await expect(lateRow.getByTestId('due-text')).toHaveText(/^3 days ago/)
  await expect(lateRow.getByRole('link')).toHaveAccessibleName(/overdue/)
  await expect(shedRow).not.toHaveAttribute('data-overdue', '')

  // P, A and L on a focused row open that row's pickers; focus comes back to the row.
  const link = shedRow.locator('a[data-issue-opener]')
  await link.focus()
  await page.keyboard.press('p')
  await page.getByTestId('priority-picker').getByRole('combobox').fill('high')
  await page.keyboard.press('Enter')
  await expect(shedRow.getByRole('img', { name: 'Priority: High' })).toBeVisible()
  await expect(link).toBeFocused()
  await page.keyboard.press('a')
  await activate(page.getByTestId('assignee-picker').getByRole('option', { name: 'reader' }))
  await expect(link).toHaveAccessibleName(/Assigned to reader/)
  await expect(link).toBeFocused()
  await page.keyboard.press('l')
  await activate(page.getByTestId('labels-picker').getByRole('option', { name: 'UI' }))
  await page.keyboard.press('Escape')
  await expect(link).toBeFocused()
  if (!isPhone(page)) await expect(shedRow.getByTestId('label-chip')).toHaveText(['Bug'])
  // Not while typing in the quick-add field.
  await (await openQuickAdd(page)).focus()
  await page.keyboard.type('alp')
  await expect(page.locator('[data-filter-picker]')).toHaveCount(0)

  // Done issues are never overdue.
  const done = project.statuses.find((s) => s.name === 'Done')!
  await cmd(page.request, 'issues.SetStatus', { orgId, issueId: late.id, statusId: done.id }, base)
  await page.reload()
  await page.getByTestId('issue-list').getByRole('button', { name: /^Done/, expanded: false }).click()
  await expect(rowOf(page, 'Overdue fence')).toBeVisible()
  await expect(rowOf(page, 'Overdue fence')).not.toHaveAttribute('data-overdue', '')

  // ---- read-only --------------------------------------------------------------
  const reader = await signInAs(browser, base, 'reader')
  await reader.goto(`${base}/o/${orgId}/issue/${shed.key}`)
  await expect(reader.getByTestId('issue-title')).toBeVisible()
  await openAttributes(reader)
  await expect(reader.getByTestId('issue-assignee-readonly')).toContainText('reader')
  await expect(reader.getByTestId('issue-labels-readonly')).toContainText('Bug')
  await expect(reader.getByTestId('issue-due-readonly')).toBeVisible()
  await expect(reader.getByTestId('issue-assignee')).toHaveCount(0)
  await closeAttributes(reader)
  await reader.keyboard.press('a')
  await expect(reader.locator('[data-filter-picker]')).toHaveCount(0)
})
