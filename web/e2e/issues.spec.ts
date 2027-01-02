import { activate, expect, routedTest, test, type APIRequestContext, type Page, skipIn } from './test.ts'
import { v7 as uuidv7 } from 'uuid'
import { closeQuickAdd, cmd, enterEdit, firstOrg, isPhone, openQuickAdd, openRail, uniq, type Org } from './kb-helpers.ts'
import { focusLine } from './focus-helpers.ts'

// Story 7 acceptance: projects with key prefixes, optimistic quick-add with
// PREFIX-N keys, status changes with the completion celebration, and the
// full-screen issue view (J/K, Esc back, description autosave). Every test
// runs on desktop and phone-touch.

type Project = { id: string; keyPrefix: string; name: string; statuses: { id: string; name: string; category: string }[] }

/** A key prefix no other test uses: a letter plus five random characters. */
const prefix = () => 'Q' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')

async function createProject(request: APIRequestContext, org: Org, name: string, keyPrefix = prefix()) {
  return cmd<Project>(request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name, keyPrefix })
}

async function createIssue(request: APIRequestContext, org: Org, project: Project, title: string) {
  return cmd<{ id: string; key: string }>(request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title })
}

const rowOf = (page: Page, title: string) => page.getByTestId('issue-row').filter({ hasText: title })

async function openProject(page: Page, org: Org, p: Project) {
  await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
  await expect(page.getByRole('heading', { level: 1, name: p.name })).toBeVisible()
  // A project without issues has a message in the place of its groups.
  await expect(page.getByTestId('issue-row').first().or(page.getByTestId('no-issues'))).toBeVisible()
}

test.describe('basic issues', () => {
  routedTest('incremental issues retain loaded rows on failure and support deep-link navigation', async ({ page, context }) => {
    // Creating 201 durable rows is the expensive setup of this pagination test.
    test.slow()
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Incremental issues')
    const created: { id: string; key: string }[] = []
    for (let i = 0; i < 201; i++) created.push(await createIssue(page.request, org, p, `Issue ${String(i).padStart(3, '0')}`))
    let failNext = true
    await page.route('**/api/v1/o/*/projects/*/issues?cursor=*', async (route) => {
      if (failNext) { failNext = false; await route.abort() } else await route.continue()
    })
    await openProject(page, org, p)
    await expect(page.getByTestId('issue-row')).toHaveCount(200)
    await expect(page.getByTestId('project-open-count').getByText('201 open')).toBeVisible()
    await page.getByRole('button', { name: 'Load more issues' }).click()
    await expect(page.getByText('More issues could not be loaded.')).toBeVisible()
    await expect(page.getByTestId('issue-row')).toHaveCount(200)
    await page.getByRole('button', { name: 'Retry loading more' }).click()
    await expect(page.getByTestId('issue-row')).toHaveCount(201)
    await expect(page.getByTestId('project-open-count').getByText('201 open')).toBeVisible()

    const other = await context.newPage()
    await other.goto(`/o/${org.orgId}/issue/${created[0].key}`)
    await expect(other.getByTestId('issue-title')).toHaveText('Issue 000')
    await expect(other.getByRole('button', { name: 'Previous issue' })).not.toHaveAttribute('aria-disabled', 'true', { timeout: 15_000 })
    await other.keyboard.press('k')
    await expect(other.getByTestId('issue-title')).toHaveText('Issue 001')
    await other.close()
  })

  routedTest('an in-flight description survives closing its tab', async ({ page, context }) => {
    const org = await firstOrg(page.request)
    const project = await createProject(page.request, org, 'Close description')
    const issue = await createIssue(page.request, org, project, 'Description recovery')
    const editing = await context.newPage()
    await editing.goto(`/o/${org.orgId}/issue/${issue.key}`)
    await enterEdit(editing)
    await editing.getByTestId('editor').click()
    let observed!: () => void
    const requested = new Promise<void>((resolve) => { observed = resolve })
    await editing.route('**/api/v1/cmd/issues.UpdateDescription', async (route) => {
      observed()
      await route.abort()
    })
    const marker = 'description before tab close'
    await editing.keyboard.insertText(marker)
    await requested
    const closed = editing.waitForEvent('close')
    await editing.close({ runBeforeUnload: true })
    await closed
    await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
    await expect.poll(async () => JSON.stringify((await (await page.request.get(`/api/v1/o/${org.orgId}/issue/${issue.key}`)).json()).issue.description), { timeout: 20_000 }).toContain(marker)
    await page.reload()
    await expect(page.getByTestId('editor')).toContainText(marker)
  })

  test('status menus support keyboard selection and return focus on dismissal', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Keyboard statuses')
    const issue = await createIssue(page.request, org, p, 'Keyboard issue')
    await openProject(page, org, p)
    const row = rowOf(page, 'Keyboard issue')
    const rowTrigger = row.getByTestId('status-button')
    await rowTrigger.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('status-menu')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(rowTrigger).toBeFocused()
    await page.keyboard.press('Enter')
    await page.keyboard.press('End')
    await expect(page.getByRole('menuitemradio', { name: 'Done' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(row).toHaveAttribute('data-category', 'done')

    await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
    const detailTrigger = page.getByTestId('issue-status')
    await expect(detailTrigger).toHaveAccessibleName('Status: Done, change status')
    await detailTrigger.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('status-menu')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(detailTrigger).toBeFocused()
    await page.keyboard.press('Enter')
    await page.keyboard.press('Home')
    await expect(page.getByRole('menuitemradio', { name: 'Backlog' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(detailTrigger).toHaveAccessibleName('Status: Backlog, change status')
  })

  test('scroll surfaces follow the theme and retain system colors in forced colors', async ({ page }) => {
    skipIn(page, 'firefox', 'forced-colors scrollbar styles compute differently in Firefox (open engine difference)')
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Scrollbar themes')
    await openProject(page, org, p)
    const content = page.locator('#content')
    const colors: string[] = []
    for (const theme of ['light', 'dark']) {
      await page.evaluate((value) => {
        document.documentElement.dataset.theme = value
      }, theme)
      const style = await content.evaluate((el) => ({ color: getComputedStyle(el).scrollbarColor, width: getComputedStyle(el).scrollbarWidth }))
      expect(style.color).not.toBe('auto')
      expect(style.width).toBe('auto')
      colors.push(style.color)
    }
    expect(colors[0]).not.toBe(colors[1])
    await content.hover()
    await expect.poll(() => content.evaluate((el) => getComputedStyle(el).scrollbarColor)).toBe(colors[1])
    await page.mouse.down()
    await expect.poll(() => content.evaluate((el) => getComputedStyle(el).scrollbarColor)).toBe(colors[1])
    await page.mouse.up()
    await page.emulateMedia({ forcedColors: 'active' })
    await expect.poll(() => content.evaluate((el) => getComputedStyle(el).scrollbarColor)).toBe('auto')
    await content.hover()
    await expect.poll(() => content.evaluate((el) => getComputedStyle(el).scrollbarColor)).toBe('auto')
    await page.mouse.down()
    await expect.poll(() => content.evaluate((el) => getComputedStyle(el).scrollbarColor)).toBe('auto')
    await page.mouse.up()
  })

  test('phone attribute chips remain scrollable and reachable', async ({ page }) => {
    test.skip(!isPhone(page), 'Phone attribute row is only rendered on phones')
    await page.setViewportSize({ width: 320, height: 700 })
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Attribute scrolling')
    const issue = await createIssue(page.request, org, p, 'A narrow issue')
    await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
    const chips = page.getByRole('group', { name: 'Attributes' })
    await expect(chips).toBeVisible()
    const before = await chips.evaluate((el) => ({ width: getComputedStyle(el).scrollbarWidth, client: el.clientWidth, scroll: el.scrollWidth }))
    expect(before.width).not.toBe('none')
    expect(before.scroll).toBeGreaterThan(before.client)
    const cue = page.getByTestId('attr-scroll-cue')
    await expect(cue).toBeVisible()
    await expect(cue).toHaveText('Scroll for more →')
    await page.keyboard.press('Tab')
    await chips.focus()
    await expect(chips).toBeFocused()
    await focusLine(chips)
    await expect(chips).toBeInViewport()
    await page.keyboard.press('ArrowRight')
    await expect.poll(() => chips.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0)
    await chips.evaluate((el) => { el.scrollLeft = el.scrollWidth })
    expect(await chips.evaluate((el) => el.scrollLeft)).toBeGreaterThan(0)
    await expect(chips.getByText('3 empty fields')).toBeInViewport()
    await expect(cue).toHaveText('← Scroll for more')

    // Six chips never fit a phone: the rest of the checks use the first four,
    // so the row can be made to fit without leaving the phone layout.
    await chips.evaluate((el) => { for (const c of [...el.children].slice(4)) (c as HTMLElement).style.display = 'none' })
    await chips.evaluate((el) => { el.scrollLeft = 0 })
    const four = await chips.evaluate((el) => ({ client: el.clientWidth, scroll: el.scrollWidth }))
    // The cue and keyboard access survive even one pixel of overflow.
    await page.setViewportSize({ width: 320 + four.scroll - four.client - 1, height: 700 })
    await chips.evaluate((el) => { el.scrollLeft = 0 })
    await expect.poll(() => chips.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(1)
    await expect(cue).toBeVisible()
    await expect(chips).toHaveAttribute('tabindex', '0')
    await page.setViewportSize({ width: 550, height: 700 })
    await expect(cue).toBeHidden()
    await expect(chips).not.toHaveAttribute('tabindex', '0')
    await page.setViewportSize({ width: 320, height: 700 })
    await expect(cue).toBeVisible()
    await expect(chips).toHaveAttribute('tabindex', '0')
  })

  test('a project created from the rail Projects section gets its prefix and the five statuses', async ({ page }) => {
    const org = await firstOrg(page.request)
    await page.goto(`/o/${org.orgId}`)
    let rail = await openRail(page)
    await activate(rail.getByRole('button', { name: 'New project' }))
    const dialog = page.getByTestId('new-project-dialog')
    await expect(dialog).toBeVisible()
    const name = 'Build'
    await dialog.getByTestId('project-name').fill(name)
    // Suggested from the name, then edited; validated as typed.
    await expect(dialog.getByTestId('project-prefix')).toHaveValue('BLD')
    await dialog.getByTestId('project-prefix').fill('b')
    await expect(dialog.getByTestId('prefix-error')).toHaveText('Use at least 2 characters.')
    const key = prefix()
    await dialog.getByTestId('project-prefix').fill(key.toLowerCase())
    await expect(dialog.getByTestId('project-prefix')).toHaveValue(key)
    await expect(dialog.getByTestId('prefix-error')).toHaveCount(0)
    await activate(dialog.getByTestId('create-project'))

    await expect(page).toHaveURL(new RegExp(`/o/${org.orgId}/p/${key}$`))
    await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible()
    // No issue, no group: the board has every status, and so has the phone in its tabs.
    await expect(page.getByTestId('no-issues')).toContainText('No issues yet')
    await expect(page.getByTestId('issue-list').getByRole('heading', { level: 2 })).toHaveCount(0)
    await activate(page.getByTestId('view-switch').getByRole('radio', { name: 'Board' }))
    await expect(page.getByTestId('board-column').getByTestId('column-name')).toHaveText(['Backlog', 'Todo', 'In progress', 'Review', 'Done'])

    // The Projects list shows it as the current project (FEN-176); a second project with the same prefix is refused inline.
    rail = await openRail(page)
    await expect(rail.getByTestId('project-list').locator('[aria-current="page"]')).toHaveAttribute('href', new RegExp(`/p/${key}$`))
    await activate(rail.getByRole('button', { name: 'New project' }))
    await dialog.getByTestId('project-name').fill('Again')
    await dialog.getByTestId('project-prefix').fill(key)
    await expect(dialog.getByTestId('prefix-error')).toContainText('already used')
  })

  test('with many projects the rail lists them all, scrolling with Knowledge, and opens one (FEN-176)', async ({ page }) => {
    const org = await firstOrg(page.request)
    const many = uniq('Many')
    for (let n = 0; n < 25; n++) await createProject(page.request, org, `${many} ${n}`)
    await page.goto(`/o/${org.orgId}`)
    const rail = await openRail(page)
    const list = rail.getByTestId('project-list')
    for (const n of [0, 24]) await expect(list.getByRole('link', { name: new RegExp(`^${many} ${n}, \\d+ open$`) })).toHaveCount(1)
    // The footer stays in view; the list scrolls inside the rail.
    await expect(rail.getByTestId('avatar')).toBeInViewport()
    const last = list.getByRole('link', { name: new RegExp(`^${many} 24, `) })
    await last.scrollIntoViewIfNeeded()
    await activate(last)
    await expect(page.getByRole('heading', { level: 1, name: `${many} 24`, exact: true })).toBeVisible()
    await openRail(page)
    await expect(last).toHaveAttribute('aria-current', 'page')
    await expect(rail.getByRole('button', { name: 'New project' })).toBeVisible()
  })

  routedTest('quick-add shows issues at once, then their keys; status change celebrates done', { tag: '@key-flow' }, async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Quick')
    await openProject(page, org, p)

    // Hold the first create so its pending row is visible before the server answers.
    let release!: () => void
    const held = new Promise<void>((r) => (release = r))
    let first = true
    await page.route('**/api/v1/cmd/issues.CreateIssue', async (route) => {
      if (first) {
        first = false
        await held
      }
      await route.continue()
    })

    await page.locator('body').click({ position: { x: 1, y: 1 } })
    await page.keyboard.press('c')
    const input = page.getByTestId('quick-add')
    await expect(input).toBeFocused()
    await input.fill('Fix login')
    await input.press('Enter')
    const pending = rowOf(page, 'Fix login')
    await expect(pending).toHaveAttribute('data-pending', '')
    await expect(pending.getByLabel('saving')).toHaveText(`${p.keyPrefix}-…`)
    await expect(input).toBeFocused()
    release()
    await expect(pending.getByTestId('row-key')).toHaveText(`${p.keyPrefix}-1`)
    await expect(pending).not.toHaveAttribute('data-pending', '')
    await expect(page.getByTestId('announcer')).toHaveText(`Created ${p.keyPrefix}-1 Fix login`)

    for (const t of ['Second thing', 'Third thing']) {
      await input.fill(t)
      await input.press('Enter')
    }
    await expect(rowOf(page, 'Third thing').getByTestId('row-key')).toHaveText(`${p.keyPrefix}-3`)
    // Newest first within Todo.
    await expect(page.getByTestId('issue-row').getByTestId('row-key')).toHaveText([`${p.keyPrefix}-3`, `${p.keyPrefix}-2`, `${p.keyPrefix}-1`])

    await closeQuickAdd(page)
    // Status change from the row menu: moves at once, celebrates, announces.
    await activate(rowOf(page, 'Fix login').getByTestId('status-button'))
    // Pause the browser clock so a busy runner cannot miss the 700 ms pulse.
    await page.clock.install()
    await page.clock.pauseAt(new Date(Date.now() + 60_000))
    await activate(page.getByRole('menuitemradio', { name: 'Done' }))
    const done = rowOf(page, 'Fix login')
    await expect(done).toHaveAttribute('data-category', 'done')
    await expect(done.getByTestId('status-button')).toHaveAttribute('data-celebrate', '')
    // The live region publishes the announcement on the next animation frame.
    await page.clock.runFor(32)
    await expect(page.getByTestId('announcer')).toHaveText(`${p.keyPrefix}-1 moved to Done`)
    await page.clock.runFor(700)
    await expect(done.getByTestId('status-button')).not.toHaveAttribute('data-celebrate', '')
    await page.clock.resume()
    await expect(page.getByTestId('issue-list').getByRole('heading', { level: 2 })).toHaveText(['Todo2', 'Done1'])

    // Stored on the server.
    await expect.poll(async () => {
      const res = await page.request.get(`/api/v1/o/${org.orgId}/issue/${p.keyPrefix}-1`)
      return (await res.json()).issue.statusId
    }).toBe(p.statuses.find((s) => s.category === 'done')!.id)
  })

  test('under reduce motion the done tick shows settled, without the pulse', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' })
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Calm')
    await createIssue(page.request, org, p, 'Quiet one')
    await openProject(page, org, p)
    await activate(rowOf(page, 'Quiet one').getByTestId('status-button'))
    await activate(page.getByRole('menuitemradio', { name: 'Done' }))
    const btn = rowOf(page, 'Quiet one').getByTestId('status-button')
    await expect(btn.locator('svg')).toHaveAttribute('data-category', 'done')
    expect(await btn.evaluate((el) => getComputedStyle(el).animationName)).toBe('none')
  })

  routedTest('a refused status change snaps back with the reason', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Snap')
    await createIssue(page.request, org, p, 'Stubborn')
    await openProject(page, org, p)
    await page.route('**/api/v1/cmd/issues.SetStatus', (route) =>
      route.fulfill({ status: 403, contentType: 'application/json', body: JSON.stringify({ code: 'forbidden', message: 'no' }) }),
    )
    await activate(rowOf(page, 'Stubborn').getByTestId('status-button'))
    await activate(page.getByRole('menuitemradio', { name: 'In progress' }))
    await expect(rowOf(page, 'Stubborn').getByTestId('row-error')).toContainText('You don’t have access to change this.')
    await expect(rowOf(page, 'Stubborn')).toHaveAttribute('data-category', 'unstarted')
  })

  routedTest('the list’s keys pass over a row that was never saved, from its own buttons too', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Passed over')
    await createIssue(page.request, org, p, 'Saved one')
    await openProject(page, org, p)
    await page.route('**/api/v1/cmd/issues.CreateIssue', (route) => route.fulfill({ status: 403, contentType: 'application/json', body: JSON.stringify({ code: 'forbidden', message: 'no' }) }))
    const input = await openQuickAdd(page)
    await input.fill('Never saved')
    await input.press('Enter')
    await closeQuickAdd(page)
    const failed = rowOf(page, 'Never saved').getByTestId('failed-row')
    await expect(failed).toBeVisible()
    // The newest sits first, above the saved one.
    await expect(page.getByTestId('issue-row').first()).toContainText('Never saved')
    const saved = rowOf(page, 'Saved one').getByRole('link')
    await failed.getByRole('button', { name: 'Discard' }).focus()
    await page.keyboard.press('j')
    await expect(saved).toBeFocused()
    await page.keyboard.press('k')
    await expect(saved).toBeFocused()
    // From the field on the desktop, and from no focus at all.
    if (!isPhone(page)) await input.focus()
    await page.evaluate(() => (document.activeElement as HTMLElement).blur())
    await page.keyboard.press('j')
    await expect(saved).toBeFocused()
  })

  routedTest('a refused create stays as a failed row with Retry and Discard', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Fails')
    await openProject(page, org, p)
    let refuse = true
    await page.route('**/api/v1/cmd/issues.CreateIssue', (route) =>
      refuse ? route.fulfill({ status: 403, contentType: 'application/json', body: JSON.stringify({ code: 'forbidden', message: 'no' }) }) : route.continue(),
    )
    const input = await openQuickAdd(page)
    await input.fill('Will fail')
    await input.press('Enter')
    await closeQuickAdd(page)
    const failed = rowOf(page, 'Will fail').getByTestId('failed-row')
    await expect(failed).toContainText('Couldn’t save Will fail.')
    refuse = false
    await failed.getByRole('button', { name: 'Retry' }).click()
    await expect(rowOf(page, 'Will fail').getByTestId('row-key')).toHaveText(`${p.keyPrefix}-1`)

    refuse = true
    await openQuickAdd(page)
    await input.fill('Then discarded')
    await input.press('Enter')
    await closeQuickAdd(page)
    await rowOf(page, 'Then discarded').getByRole('button', { name: 'Discard' }).click()
    await expect(rowOf(page, 'Then discarded')).toHaveCount(0)
  })

  test('the issue view opens with Enter and by deep link; J/K step; Esc returns with scroll restored', async ({ page }) => {
    test.slow()
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Many')
    for (let i = 1; i <= 30; i++) await createIssue(page.request, org, p, `Issue number ${i}`)
    await openProject(page, org, p)

    // Scroll down and open a row from the keyboard.
    const link = page.getByRole('link', { name: new RegExp(`^${p.keyPrefix}-8 Issue number 8`) })
    await link.scrollIntoViewIfNeeded()
    const scrolled = await page.evaluate(() => document.getElementById('content')!.scrollTop)
    expect(scrolled).toBeGreaterThan(100)
    await link.focus()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(new RegExp(`/issue/${p.keyPrefix}-8$`))
    const view = page.getByTestId('issue-view')
    await expect(page.getByTestId('issue-key')).toHaveText(`${p.keyPrefix}-8`)
    await expect(view.getByTestId('issue-title')).toHaveText('Issue number 8')
    await expect(page.getByTestId('issue-title')).toBeFocused()
    // Opened from the list, the description loads into the editor.
    await expect(view.getByTestId('editor')).toBeVisible()
    // Newest first: BLD-30 is 1, so BLD-8 is 23 of 30.
    await expect(page.getByTestId('issue-position')).toHaveText('23 of 30')
    if (!isPhone(page)) await expect(view.getByTestId('issue-type')).toHaveAccessibleName('Type: Task, change type')
    else await expect(view.getByRole('group', { name: 'Attributes' })).toContainText('Task')

    await page.keyboard.press('j')
    await expect(page).toHaveURL(new RegExp(`/issue/${p.keyPrefix}-7$`))
    await expect(page.getByTestId('issue-position')).toHaveText('24 of 30')
    await expect(page.getByTestId('issue-view').getByTestId('editor')).toBeVisible()
    await page.keyboard.press('k')
    await page.keyboard.press('k')
    await expect(page).toHaveURL(new RegExp(`/issue/${p.keyPrefix}-9$`))
    await expect(page.getByTestId('issue-view').getByTestId('editor')).toBeVisible()

    // Esc (not typing) goes back to the list, scroll and focus restored.
    await page.keyboard.press('Escape')
    await expect(page).toHaveURL(new RegExp(`/p/${p.keyPrefix}$`))
    await expect(page.getByTestId('issue-list')).toBeVisible()
    await expect.poll(() => page.evaluate(() => document.getElementById('content')!.scrollTop)).toBeGreaterThan(scrolled - 60)

    // Opening a row with a click (or tap) also loads the description.
    await page.getByRole('link', { name: new RegExp(`^${p.keyPrefix}-12 Issue number 12`) }).click()
    await expect(page).toHaveURL(new RegExp(`/issue/${p.keyPrefix}-12$`))
    await expect(page.getByTestId('issue-view').getByTestId('editor')).toBeVisible()

    // Deep link, lowercase; the ends of the list do nothing.
    await page.goto(`/o/${org.orgId}/issue/${p.keyPrefix.toLowerCase()}-30`)
    await expect(page.getByTestId('issue-position')).toHaveText('1 of 30')
    await expect(page.getByTestId('issue-title')).toBeFocused()
    await page.keyboard.press('k')
    await expect(page.getByTestId('issue-position')).toHaveText('1 of 30')
    await expect(page).toHaveURL(new RegExp(`/issue/${p.keyPrefix.toLowerCase()}-30$`))

    // An unknown key: the not-found state.
    await page.goto(`/o/${org.orgId}/issue/${p.keyPrefix}-999`)
    await expect(page.getByTestId('not-found')).toContainText('This issue doesn’t exist, or you don’t have access to it.')
  })

  routedTest('HTML blocks run and persist in issue descriptions', async ({ page }) => {
    const org = await firstOrg(page.request)
    const project = await createProject(page.request, org, 'Interactive issue')
    const issue = await createIssue(page.request, org, project, 'Interactive description')
    await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
    await enterEdit(page)
    const editor = page.getByTestId('editor')
    await editor.click()
    await page.keyboard.type('/')
    await expect(page.getByTestId('slash-menu')).toBeVisible()
    await page.keyboard.insertText('html')
    await page.keyboard.press('Enter')
    const block = editor.getByTestId('html-block')
    await block.locator('pre').click()
    const source = `<button onclick="this.textContent='done';document.querySelector('#long').style.height='20px'">Run</button><div id="long" style="height:1000px">Long content</div><script>try { parent.document.body.dataset.compromised = 'yes' } catch { document.body.dataset.parentBlocked = 'yes' }; fetch('https://example.test/issue-resource').then(r => r.text()).then(t => document.body.dataset.external = t)</script>`
    await page.route('https://example.test/issue-resource', (route) => route.fulfill({ body: 'loaded', headers: { 'Access-Control-Allow-Origin': '*' } }))
    await page.keyboard.insertText(source)
    await expect(page.getByTestId('save-status')).toHaveText('Saved', { timeout: 10000 })
    await expect.poll(async () => (await (await page.request.get(`/api/v1/o/${org.orgId}/issue/${issue.key}`)).json()).issue.description.content[0]?.content?.[0]?.text).toBe(source)
    await block.getByRole('button', { name: 'Run preview' }).click()
    const button = page.frameLocator('iframe[title="HTML preview"]').locator('button')
    await button.click()
    await expect(button).toHaveText('done')
    await page.reload()
    const readBlock = page.getByTestId('editor').getByTestId('html-block')
    await expect(readBlock).toBeVisible()
    await expect(readBlock.locator('pre')).toBeHidden()
    await expect(readBlock.locator('pre')).toHaveAttribute('aria-hidden', 'true')
    await expect(readBlock.getByRole('button', { name: /preview/i })).toHaveCount(0)
    const readonlyButton = page.frameLocator('iframe[title="HTML preview"]').locator('button')
    const readFrame = readBlock.locator('iframe')
    await expect.poll(() => readFrame.evaluate((el) => el.clientHeight)).toBeGreaterThan(1000)
    await expect(page.frameLocator('iframe[title="HTML preview"]').locator('body')).toHaveAttribute('data-parent-blocked', 'yes')
    await expect(page.frameLocator('iframe[title="HTML preview"]').locator('body')).toHaveAttribute('data-external', 'loaded')
    await readonlyButton.click()
    await expect(readonlyButton).toHaveText('done')
    await expect.poll(() => readFrame.evaluate((el) => el.clientHeight)).toBeLessThan(100)
    await enterEdit(page)
    await expect(readBlock.locator('pre')).toHaveText(source)
    await expect(page.locator('iframe[title="HTML preview"]')).toHaveCount(0)
    await readBlock.locator('pre').click()
    await readBlock.locator('pre code').evaluate((code) => {
      const range = document.createRange()
      range.selectNodeContents(code)
      range.collapse(false)
      window.getSelection()?.removeAllRanges()
      window.getSelection()?.addRange(range)
    })
    await page.keyboard.insertText('<p>Latest issue source</p>')
    const latest = `${source}<p>Latest issue source</p>`
    await expect.poll(async () => (await (await page.request.get(`/api/v1/o/${org.orgId}/issue/${issue.key}`)).json()).issue.description.content[0]?.content?.[0]?.text).toBe(latest)
    await activate(page.getByTestId('edit-toggle'))
    await expect(page.frameLocator('iframe[title="HTML preview"]').getByText('Latest issue source')).toBeVisible()
    await page.reload()
    await expect(page.frameLocator('iframe[title="HTML preview"]').getByText('Latest issue source')).toBeVisible()
    await enterEdit(page)
    await expect(readBlock.locator('pre')).toHaveText(latest)
  })

  test('T and P change type and priority; the list shows the priority; both survive reload', async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Ranked work')
    const i = await createIssue(page.request, org, p, 'Rank me')
    await page.goto(`/o/${org.orgId}/issue/${i.key}`)
    await expect(page.getByTestId('issue-title')).toBeFocused()
    await expect(page.getByTestId('issue-priority')).toHaveAccessibleName('Priority: None, change priority')

    await page.keyboard.press('t')
    await expect(page.getByTestId('type-menu')).toBeVisible()
    await activate(page.getByRole('menuitemradio', { name: 'Bug' }))
    await expect(page.getByTestId('issue-type')).toHaveAccessibleName('Type: Bug, change type')

    // Keyboard: P opens the picker, End reaches Low, Up then Enter chooses Medium.
    await page.keyboard.press('p')
    await expect(page.getByTestId('priority-menu')).toBeVisible()
    await expect(page.getByTestId('priority-menu').getByRole('menuitemradio')).toHaveText(['No priority', 'Urgent', 'High', 'Medium', 'Low'])
    await page.keyboard.press('ArrowDown')
    await page.keyboard.press('End')
    await expect(page.getByRole('menuitemradio', { name: 'Low' })).toBeFocused()
    await page.keyboard.press('ArrowUp')
    await expect(page.getByRole('menuitemradio', { name: 'Medium' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('issue-priority')).toHaveAccessibleName('Priority: Medium, change priority')
    await expect(page.getByTestId('issue-priority')).toBeFocused()

    await expect.poll(async () => (await (await page.request.get(`/api/v1/o/${org.orgId}/issue/${i.key}`)).json()).issue.priority).toBe('medium')
    await page.reload()
    await expect(page.getByTestId('issue-priority')).toHaveAccessibleName('Priority: Medium, change priority')
    await expect(page.getByTestId('issue-type')).toHaveAccessibleName('Type: Bug, change type')

    await openProject(page, org, p)
    await expect(rowOf(page, 'Rank me').getByRole('img', { name: 'Priority: Medium' })).toBeVisible()
    await createIssue(page.request, org, p, 'Unranked')
    await page.reload()
    await expect(rowOf(page, 'Unranked').getByRole('img', { name: /^Priority/ })).toHaveCount(0)
  })

  test('S opens the status menu; title edits save; the description autosaves and survives reload', { tag: '@key-flow' }, async ({ page }) => {
    const org = await firstOrg(page.request)
    const p = await createProject(page.request, org, 'Details')
    const i = await createIssue(page.request, org, p, 'Write the spec')
    await page.goto(`/o/${org.orgId}/issue/${i.key}`)
    await expect(page.getByTestId('issue-title')).toBeFocused()

    await page.keyboard.press('s')
    await expect(page.getByTestId('status-menu')).toBeVisible()
    await activate(page.getByRole('menuitemradio', { name: 'In progress' }))
    await expect(page.getByTestId('issue-status')).toHaveAccessibleName('Status: In progress, change status')

    await enterEdit(page)
    const title = page.getByRole('textbox', { name: 'Issue title' })
    await activate(title)
    await title.fill('Write the real spec')
    await title.press('Enter')

    const editor = page.getByTestId('editor')
    await editor.click()
    await page.keyboard.type('The description lives here')
    // Shortcuts never fire while typing.
    await page.keyboard.type(' jk s c')
    await expect(page).toHaveURL(new RegExp(`/issue/${i.key}$`))
    await expect(page.getByTestId('status-menu')).toHaveCount(0)
    await expect(page.getByTestId('save-status')).toHaveText('Saved', { timeout: 10_000 })
    await expect
      .poll(async () => JSON.stringify((await (await page.request.get(`/api/v1/o/${org.orgId}/issue/${i.key}`)).json()).issue.description))
      .toContain('The description lives here jk s c')

    await page.reload()
    await expect(page.getByTestId('editor')).toContainText('The description lives here jk s c')
    await expect(page.getByTestId('issue-title')).toHaveText('Write the real spec')
    await expect(page.getByTestId('issue-status')).toHaveAccessibleName('Status: In progress, change status')
  })
})
