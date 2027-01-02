// Written by `dev shots` (tools/dev/shots.go) into web/.dev/ and run there;
// never committed under web/. It seeds a small demo project and page, then
// screenshots each screen in each viewport and theme. Settings screens that
// differ by role (users, members) are taken again as a non-root admin, with
// an -admin suffix; settings shots are full-page, so no row falls below the fold.
import { test, type Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { agentOf } from '../e2e/agent-helpers.ts'
import { cmd, createPage, firstOrg } from '../e2e/kb-helpers.ts'
import { CHOICES_DOC, SAMPLE_DOC } from '../e2e/sample-doc.ts'

type Options = { screens: string[]; themes: ('light' | 'dark')[]; viewports: string[]; out: string }
const opts = JSON.parse(process.env.NUCLEUS_SHOTS ?? '{}') as Options
const sizes: Record<string, { width: number; height: number }> = {
  desktop: { width: 1280, height: 720 },
  tablet: { width: 834, height: 1112 },
  phone: { width: 390, height: 844 },
}

const PASSWORD = 'design pass password'
const settings = new Set(['users', 'users-deactivate', 'members', 'password', 'tokens', 'accessibility', 'settings', 'project-settings', 'trash', 'retention', 'backup', 'workspace-trash', 'audit', 'settings-menu', 'appearance', 'theme', 'projects', 'statuses', 'statuses-org', 'statuses-remove', 'organizations'])
const CRITERIA = '## Acceptance criteria\n\n- [x] One\n- [x] Two\n- [x] Three\n- [ ] Four\n- [ ] Five\n'
const asAdmin = new Set(['users', 'users-deactivate', 'members'])

/** As an agent leaves an issue, by the issue standard. */
const CHECK_TEXT = `## Problem

Settings chooses its level with a plain drop-down, so it doesn’t show where the level sits.

## Expected behaviour

The level reads as a path, from the instance down to the project.

## Acceptance criteria

- [x] The path shows the current level and marks it.
- [x] Every level you could choose before can still be chosen.
- [x] It works by keyboard, screen reader and touch.

## Agent notes

Look at the level picker first.

## Outcome

The settings level is now a path. Each step opens a small menu, and it works by keyboard and touch. All checks passed.
`

test('design shots', async ({ page, browser, baseURL }) => {
  // Room for the seeding and for every shot to run into its own 15 s limit.
  test.setTimeout(120_000 + 20_000 * opts.screens.length * opts.themes.length * opts.viewports.length)
  const org = await firstOrg(page.request)
  // A key prefix no other run uses: S plus four random letters.
  const key = 'S' + Array.from(crypto.getRandomValues(new Uint8Array(4)), (b) => 'ABCDEFGHJKLMNPRSTUVWXYZ'[b % 23]).join('')
  const project = await cmd<{ id: string; statuses: { id: string; name: string }[] }>(page.request, 'issues.CreateProject', {
    orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Design pass', keyPrefix: key,
  })
  const seeds: [string, string, string][] = [
    ['Ship the priority field', 'urgent', 'Feature'],
    ['Fix the stale draft', 'high', 'Bug'],
    ['Tidy the menu spacing', 'medium', 'Task'],
    ['Polish the icon', 'low', 'Task'],
    ['Unranked idea', 'none', 'Task'],
  ]
  // Today shows assigned issues due today or overdue, using the server's date.
  let todayPage: Page | undefined
  let todayUserId: string | undefined
  let date: string | undefined
  if (opts.screens.includes('today')) {
    const username = `today-${key.toLowerCase()}`
    const member = await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username, password: PASSWORD })
    todayUserId = member.id
    await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId: member.id, resourceKind: 'workspace', resourceId: org.wsId, role: 'editor' })
    const context = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] } })
    todayPage = await context.newPage()
    const signIn = await todayPage.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password: PASSWORD } } })
    if (!signIn.ok()) throw new Error(`Today sign-in: ${signIn.status()}`)
    const response = await todayPage.request.get(`/api/v1/o/${org.orgId}/today?workspaceId=${org.wsId}`)
    if (!response.ok()) throw new Error(`Today date: ${response.status()}`)
    date = ((await response.json()) as { today: string }).today
  }
  let [firstIssueId, lastIssueId] = ['', '']
  for (const [index, [title, priority, type]] of seeds.entries()) {
    const issueId = uuidv7()
    firstIssueId ||= issueId
    lastIssueId = issueId
    // The third issue is a sub-issue of the first, so the list shows a nested row.
    const parent = index === 2 ? { parent: `${key}-1` } : {}
    await cmd(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId, projectId: project.id, title, priority, type, ...parent, ...(index === 1 ? { markdown: CRITERIA } : {}) })
    // For the board: a card with a claim, one with criteria, and one without either.
    if (index === 0) await cmd(page.request, 'issues.ClaimIssue', { orgId: org.orgId, issueId })
    if (date && todayUserId && index < 3) {
      const due = new Date(`${date}T00:00:00Z`)
      if (index === 0) due.setUTCDate(due.getUTCDate() - 1)
      await cmd(page.request, 'issues.SetAssignee', { orgId: org.orgId, issueId, assigneeId: todayUserId })
      await cmd(page.request, 'issues.SetDueDate', { orgId: org.orgId, issueId, dueDate: due.toISOString().slice(0, 10) })
    }
  }
  // Beside its status stands the next step; under way it has the longer words.
  if (opts.screens.includes('status-menu')) {
    const working = project.statuses.find((s) => s.name === 'In progress')!
    await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: firstIssueId, statusId: working.id })
  }
  for (const [name, color] of [['Design', 'violet'], ['Backend', 'sky'], ['Blocked', 'red']]) {
    await cmd(page.request, 'issues.CreateLabel', { orgId: org.orgId, projectId: project.id, labelId: uuidv7(), name, color })
  }
  const pageId = await createPage(page.request, org, { name: 'Design notes', doc: SAMPLE_DOC })
  if (opts.screens.includes('page-version')) {
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pageId })
    for (const name of ['Notes on design', 'Design notes']) await cmd(page.request, 'kb.RenamePage', { orgId: org.orgId, pageId, name })
  }
  // For the history and Activity: an agent's run on the first issue, a comment, and a page saved several times.
  if (opts.screens.some((s) => s === 'issue' || s.startsWith('activity'))) {
    const agent = await agentOf(page.request)
    const first = { orgId: org.orgId, key: `${key}-1` }
    for (const title of ['Priority field', seeds[0][0]]) await cmd(page.request, 'issues.SetTitle', { orgId: org.orgId, issueId: firstIssueId, title })
    await agent('issue_set_status', { ...first, status: 'Todo' })
    await agent('issue_set_priority', { ...first, priority: 'medium' })
    await agent('issue_change_labels', { ...first, add: ['Design'] })
    await agent('issue_comment_add', { ...first, markdown: 'The field is in. The due date is next.' })
    await agent('issue_set_status', { ...first, status: 'In progress' })
    for (const name of ['Notes on design', 'Design notes']) await cmd(page.request, 'kb.RenamePage', { orgId: org.orgId, pageId, name })
  }
  // Something for each group of Today: issues that wait, one an agent has, and one it finished.
  if (todayPage) {
    const review = project.statuses.find((s) => s.name === 'Review')!
    await cmd(page.request, 'issues.SetStatusWaits', { orgId: org.orgId, projectId: project.id, statusId: review.id, waitsForPerson: true })
    const add = (title: string, status: string) => cmd<{ key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title, status })
    await add('Show the settings level as a path picker', 'Review')
    const work = await add('Let the desktop board use the full width', 'In progress')
    const done = await add('Pin the comment box in the phone issue view', 'In progress')
    const agent = await agentOf(page.request)
    await agent('issue_claim', { orgId: org.orgId, key: work.key, place: 'a-branch' })
    await agent('issue_set_status', { orgId: org.orgId, key: done.key, status: 'Done' })
  }
  // An issue an agent finished, to check, and the next one after it.
  const toCheck: string[] = []
  if (opts.screens.some((s) => s.startsWith('check'))) {
    const status = project.statuses.find((s) => s.name === 'Review')!
    await cmd(page.request, 'issues.SetStatusWaits', { orgId: org.orgId, projectId: project.id, statusId: status.id, waitsForPerson: true })
    await cmd(page.request, 'issues.RenameStatus', { orgId: org.orgId, projectId: project.id, statusId: status.id, name: 'To check' })
    const agent = await agentOf(page.request)
    for (const title of ['Compact the issue header on the phone', 'Show the settings level as a path picker']) {
      const made = await cmd<{ key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title, markdown: CHECK_TEXT })
      await agent('issue_set_status', { orgId: org.orgId, key: made.key, status: 'To check' })
      toCheck.unshift(made.key)
    }
  }
  // For the AI banner: a page tagged for AI.
  let aiPageId = ''
  if (opts.screens.includes('ai-page')) {
    aiPageId = await createPage(page.request, org, { name: 'Agent notes', doc: SAMPLE_DOC })
    await cmd(page.request, 'kb.SetUserAITag', { orgId: org.orgId, itemKind: 'page', itemId: aiPageId })
  }
  // A page to choose on, before and after "I'm done choosing".
  let choicesId = ''
  let chosenId = ''
  if (opts.screens.some((s) => s.startsWith('choices'))) {
    choicesId = await createPage(page.request, org, { name: 'Choose the new page', doc: CHOICES_DOC })
    chosenId = await createPage(page.request, org, { name: 'Chosen: the new page', doc: CHOICES_DOC })
    await cmd(page.request, 'kb.SetChoicesDone', { orgId: org.orgId, pageId: chosenId, done: true })
  }
  // Something to switch between: another organization and another workspace.
  if (opts.screens.some((s) => ['account-menu', 'switcher'].includes(s))) {
    await cmd(page.request, 'org.CreateOrg', { orgId: uuidv7(), name: `Home ${key}` })
    await cmd(page.request, 'org.CreateWorkspace', { orgId: org.orgId, workspaceId: uuidv7(), name: `Experiments ${key}` })
  }
  // For the trash: a deleted project in the workspace's trash.
  if (opts.screens.includes('trash')) {
    const old = await cmd<{ id: string }>(page.request, 'issues.CreateProject', {
      orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Old plans', keyPrefix: key + 'X',
    })
    await cmd(page.request, 'history.TrashItem', { orgId: org.orgId, itemKind: 'project', itemId: old.id })
  }

  if (opts.screens.includes('workspace-trash')) {
    const oldPage = await createPage(page.request, org, { name: 'Previous design notes', doc: SAMPLE_DOC })
    await cmd(page.request, 'history.TrashItem', { orgId: org.orgId, itemKind: 'page', itemId: oldPage })
  }

  // For the settings screens: an admin of the organization; three editors the
  // admin added, one of them allowed to create organizations (so Users shows
  // Reset password and Can create organizations to both root and the admin)
  // and one deactivated;
  // and a token so Access tokens isn't empty.
  let admin: Page | undefined
  if (opts.screens.some((s) => settings.has(s))) {
    const low = key.toLowerCase()
    const adminName = `admin-${low}`
    const adminUser = await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username: adminName, password: PASSWORD })
    await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId: adminUser.id, resourceKind: 'org', resourceId: org.orgId, role: 'admin' })
    if (opts.screens.includes('tokens')) await cmd(page.request, 'org.CreateAccessToken', { tokenId: uuidv7(), name: 'Design pass' })
    if (opts.screens.some((s) => asAdmin.has(s))) {
      const ctx = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] } })
      admin = await ctx.newPage()
      const res = await admin.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username: adminName, password: PASSWORD } } })
      if (!res.ok()) throw new Error(`admin sign-in: ${res.status()} ${await res.text()}`)
      for (const name of ['editor', 'creator', 'former']) {
        const member = await cmd<{ id: string }>(admin.request, 'org.CreateUser', { userId: uuidv7(), username: `${name}-${low}`, password: PASSWORD })
        await cmd(admin.request, 'org.GrantRole', { orgId: org.orgId, userId: member.id, resourceKind: 'workspace', resourceId: org.wsId, role: 'editor' })
        // Someone who left: marked in both lists, with Activate in Users, and on their issue in the list and on the board.
        if (name === 'former') {
          await cmd(page.request, 'issues.SetAssignee', { orgId: org.orgId, issueId: lastIssueId, assigneeId: member.id })
          await cmd(page.request, 'org.SetUserActive', { userId: member.id, active: false })
        }
        if (name === 'creator') await cmd(page.request, 'org.SetOrgCreator', { userId: member.id, allowed: true })
      }
    }
  }
  // A status that waits for a person, among the project's own.
  if (opts.screens.some((s) => ['project-settings', 'statuses-remove'].includes(s))) {
    const statusId = uuidv7()
    await cmd(page.request, 'issues.CreateStatus', { orgId: org.orgId, projectId: project.id, statusId, name: 'To check', category: 'started' })
    await cmd(page.request, 'issues.SetStatusWaits', { orgId: org.orgId, projectId: project.id, statusId, waitsForPerson: true })
  }
  // Settings from every source: set by the workspace over the organization's, locked by the organization, and from above.
  if (opts.screens.some((s) => ['settings', 'statuses', 'statuses-org'].includes(s))) {
    const at = { orgId: org.orgId, level: 'org' }
    await cmd(page.request, 'settings.Set', { ...at, key: 'kb_enabled', value: false })
    await cmd(page.request, 'settings.Set', { orgId: org.orgId, level: 'workspace', scopeId: org.wsId, key: 'kb_enabled', value: true })
    await cmd(page.request, 'settings.Set', { ...at, key: 'allow_project_logos', value: true })
    await cmd(page.request, 'settings.Lock', { ...at, key: 'allow_project_logos', locked: true })
    await cmd(page.request, 'settings.Set', { ...at, key: 'type_template', value: [{ name: 'Task' }, { name: 'Bug' }] })
    await cmd(page.request, 'issues.DefineAttribute', { orgId: org.orgId, attributeId: uuidv7(), name: `Team ${key}`, type: 'text' })
  }
  const routes: Record<string, string> = {
    home: `/o/${org.orgId}`,
    today: `/o/${org.orgId}/w/${org.wsId}/today`,
    list: `/o/${org.orgId}/p/${key}`,
    // The same project as a board (the switch is remembered, so set it below).
    board: `/o/${org.orgId}/p/${key}`,
    issue: `/o/${org.orgId}/issue/${key}-1`,
    // The same with its right column: on a tablet over the text. The phone has a sheet.
    'issue-side': `/o/${org.orgId}/issue/${key}-1`,
    // An issue with nothing linked, its empty fields open.
    'issue-fields': `/o/${org.orgId}/issue/${key}-2`,
    // The same with its status menu open.
    'status-menu': `/o/${org.orgId}/issue/${key}-1`,
    check: `/o/${org.orgId}/issue/${toCheck[0]}`,
    // The same with its question open, and the next issue after Accept (undone again below).
    'check-send-back': `/o/${org.orgId}/issue/${toCheck[0]}`,
    'check-accepted': `/o/${org.orgId}/issue/${toCheck[0]}`,
    page: `/o/${org.orgId}/page/${pageId}`,
    // The same with its right column, on a tablet over the text.
    'page-side': `/o/${org.orgId}/page/${pageId}`,
    // The same with a version chosen in its history.
    'page-version': `/o/${org.orgId}/page/${pageId}`,
    // A page tagged for AI, with its banner.
    'ai-page': `/o/${org.orgId}/page/${aiPageId}`,
    // The page's "On this page" list, opened from its menu (below).
    outline: `/o/${org.orgId}/page/${pageId}`,
    // The same page with the pointer on a heading, and with the line the browser refused to copy.
    'copy-heading': `/o/${org.orgId}/page/${pageId}`,
    'copy-by-hand': `/o/${org.orgId}/page/${pageId}`,
    choices: `/o/${org.orgId}/page/${choicesId}`,
    'choices-done': `/o/${org.orgId}/page/${chosenId}`,
    // With a filter on, which shows its chip.
    activity: `/o/${org.orgId}/w/${org.wsId}/activity?range=24h`,
    // The same with its Filter menu open, or its sheet on the phone.
    'activity-filter': `/o/${org.orgId}/w/${org.wsId}/activity?range=24h`,
    // The page with the Activity panel open over it (opened below).
    'activity-panel': `/o/${org.orgId}/page/${pageId}`,
    users: `/settings/users?org=${org.orgId}`,
    // Users with the question before Deactivate open.
    'users-deactivate': `/settings/users?org=${org.orgId}`,
    members: `/settings/members?org=${org.orgId}`,
    password: `/settings/password?org=${org.orgId}`,
    tokens: `/settings/tokens?org=${org.orgId}`,
    accessibility: `/settings/accessibility?org=${org.orgId}`,
    // The menu: a screen of its own on the phone; on a computer it leads to General.
    'settings-menu': `/settings?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    appearance: `/settings/appearance?org=${org.orgId}`,
    // Level settings: the workspace's name, logo and options, with Delete workspace.
    settings: `/settings/general?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    theme: `/settings/theme?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    projects: `/settings/projects?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    // The lists new projects start with, and the workspace's attributes.
    statuses: `/settings/statuses?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    // The organization's own list of types, and the default one of statuses.
    'statuses-org': `/settings/statuses?org=${org.orgId}&level=org&id=${org.orgId}`,
    organizations: `/settings/organizations?org=${org.orgId}`,
    // The project's statuses, issue types and labels.
    'project-settings': `/settings/statuses?org=${org.orgId}&level=project&id=${project.id}`,
    // The same, asking where the issues of a removed status go.
    'statuses-remove': `/settings/statuses?org=${org.orgId}&level=project&id=${project.id}`,
    // The workspace's trash, scrolled to its deleted projects, and from its top.
    trash: `/settings/trash?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    'workspace-trash': `/settings/trash?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    audit: `/settings/audit?org=${org.orgId}`,
    backup: `/settings/backups?org=${org.orgId}`,
    retention: `/settings/general?org=${org.orgId}&level=instance`,
    // Search results for a common word: issues and the sample page, matches marked.
    search: `/o/${org.orgId}/search?q=the`,
    // The rail's footer with the avatar menu open; on the phone in the navigation sheet.
    'account-menu': `/settings/general?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    // The project list with the rail: on a tablet over it, on the phone the menu.
    rail: `/o/${org.orgId}/p/${key}`,
    // The rail's list of workspaces.
    switcher: `/o/${org.orgId}/w/${org.wsId}/today`,
    // The phone's +, its choice of a project and Filter, each with its sheet open; on a computer only the list, and its Filter menu.
    'add-sheet': `/o/${org.orgId}/p/${key}`,
    'project-sheet': `/o/${org.orgId}/p/${key}`,
    'filter-sheet': `/o/${org.orgId}/p/${key}`,
    // The command palette over the project list, typed into; the shortcut list over it.
    palette: `/o/${org.orgId}/p/${key}`,
    shortcuts: `/o/${org.orgId}/p/${key}`,
  }
  const width = (p: Page) => p.viewportSize()!.width
  /** Shows the rail where it isn't beside the screen: a phone's menu, or over a tablet's content. */
  const showRail = async (p: Page) => {
    if (width(p) < 600) await p.getByRole('button', { name: 'Menu', exact: true }).click()
    else if (width(p) <= 1024) await p.getByTestId('navigation-panel-toggle').click()
  }
  const shoot = async (p: Page, screen: string, name: string) => {
    // The live-events connection stays open while the organization is loaded.
    await p.goto(routes[screen], { waitUntil: 'load' })
    if (screen === 'today') await p.getByTestId('today-row').filter({ hasText: seeds[0][0] }).waitFor()
    if (screen.startsWith('check')) await p.getByTestId('check-panel').waitFor()
    if (screen === 'check-send-back') {
      await p.getByTestId('check-bar').getByRole('button', { name: 'Send back' }).click()
      await p.getByRole('textbox', { name: 'What is missing?' }).fill('The menu closes when I scroll on my phone.')
    }
    if (screen === 'check-accepted') {
      await p.getByTestId('check-bar').getByRole('button', { name: 'Accept' }).click()
      await p.getByTestId('issue-position').getByText('1 left to check').waitFor()
    }
    if (screen === 'status-menu') {
      if (width(p) >= 600 && width(p) <= 1024) await p.getByTestId('side-panel-toggle').click()
      await p.getByTestId('issue-status').click()
      await p.getByTestId('status-menu').waitFor()
    }
    if (screen === 'ai-page') await p.getByTestId('ai-banner').waitFor()
    if (screen === 'outline') {
      // On a computer the right column has it until it is hidden.
      if (width(p) > 1024) await p.getByRole('button', { name: 'Hide side panel' }).click()
      await p.getByTestId('item-more').click()
      await p.getByTestId('outline-open').click()
      await p.getByTestId('outline-dialog').waitFor()
    }
    if (screen === 'copy-heading') await p.getByTestId('editor').getByRole('heading').nth(1).hover()
    if (screen === 'copy-by-hand') {
      await p.evaluate(() => Object.defineProperty(navigator, 'clipboard', { value: undefined }))
      await p.getByTestId('copy-for-agent').click()
      await p.getByTestId('copy-by-hand').waitFor()
    }
    if (screen.startsWith('choices')) await p.getByTestId('choices-panel').waitFor()
    if (screen === 'audit') await p.getByRole('list', { name: 'Audit events' }).waitFor()
    if (screen === 'backup') await p.getByRole('button', { name: 'Start backup' }).waitFor()
    if (['settings', 'theme', 'statuses', 'statuses-org', 'project-settings'].includes(screen)) await p.getByTestId('settings-body').waitFor()
    if (screen === 'statuses-remove') {
      await p.getByRole('button', { name: 'Actions for Todo' }).click()
      await p.getByRole('menuitem', { name: 'Remove' }).click()
      await p.getByTestId('move-issues').waitFor()
    }
    if (screen === 'projects') await p.getByTestId('settings-projects').getByRole('link').first().waitFor()
    if (screen === 'retention') await p.getByTestId('setting-version_retention').waitFor()
    if (screen === 'workspace-trash') await p.getByText('Previous design notes', { exact: true }).waitFor()
    if (screen === 'activity-panel') {
      await showRail(p)
      await p.getByTestId('activity-panel-toggle').click()
    }
    // The first run is open.
    if (screen.startsWith('activity')) await p.getByTestId('activity-show').nth(1).click()
    if (screen === 'activity-filter') await p.getByTestId('activity-filter-button').click()
    if (screen === 'issue') {
      const run = p.getByTestId('timeline-event').getByRole('button').first()
      await run.click()
      await run.scrollIntoViewIfNeeded()
    }
    if (screen === 'rail') {
      await p.getByTestId('view-switch').waitFor()
      await showRail(p)
    }
    if (screen.endsWith('-side')) {
      const column = p.getByTestId(screen)
      await p.getByTestId('item-more').waitFor()
      if (width(p) >= 600 && width(p) <= 1024) await p.getByTestId('side-panel-toggle').click()
      else if (width(p) < 600 && screen === 'issue-side') {
        await p.getByTestId('item-more').click()
        await p.getByTestId('attributes-open').click()
      }
      if (width(p) >= 600) await column.waitFor()
    }
    if (screen === 'issue-fields' && width(p) >= 600 && width(p) <= 1024) await p.getByTestId('side-panel-toggle').click()
    if (screen === 'issue-fields') await p.getByTestId('empty-fields').click()
    if (screen === 'page-version') {
      if (width(p) < 600) await p.getByTestId('item-more').click()
      await p.getByTestId('history-toggle').click()
      await p.getByTestId('history-row').last().click()
      await p.getByTestId('editor-diff').waitFor()
    }
    if (screen === 'account-menu') {
      await p.getByTestId('settings-body').waitFor()
      if (width(p) < 600) {
        await p.goto(routes.today, { waitUntil: 'load' })
      }
      await showRail(p)
      await p.getByTestId('avatar').click()
      await p.getByTestId('avatar-menu').waitFor()
    }
    if (screen === 'switcher') {
      await showRail(p)
      await p.getByTestId('context-row').click()
      await p.getByTestId('workspace-menu').waitFor()
    }
    if (screen === 'add-sheet' && width(p) < 600) await p.getByTestId('phone-add').click()
    if (screen === 'project-sheet' && width(p) < 600) {
      await p.getByTestId('phone-add').click()
      await p.getByTestId('add-issue').click()
      await p.getByRole('button', { name: /^Project: / }).click()
      await p.getByRole('dialog', { name: 'Choose project' }).waitFor()
    }
    if (screen === 'filter-sheet') await p.getByTestId('filter-button').click()
    if (screen === 'users-deactivate') await p.getByRole('button', { name: `Deactivate editor-${key.toLowerCase()}` }).click()
    if (screen === 'trash') await p.getByTestId('trash').scrollIntoViewIfNeeded()
    if (screen === 'palette' || screen === 'shortcuts') {
      // The app listens for the keys only once it has rendered; the switch is
      // there in both views (the board shot leaves the project on Board).
      await p.getByTestId('view-switch').waitFor()
      await p.keyboard.press('ControlOrMeta+k')
      await p.getByTestId('palette-input').fill(screen === 'palette' ? 'the' : '>shortcuts')

      if (screen === 'shortcuts') await p.keyboard.press('Enter')
    }
    if (screen === 'board' || screen === 'list') {
      const other = screen === 'board' ? 'Board' : 'List'
      const phoneSwitch = p.getByRole('button', { name: `Show as ${screen}` })
      if (width(p) >= 600) await p.getByTestId('view-switch').getByRole('radio', { name: other }).click()
      // The phone's button is there only while the other view shows.
      else {
        await p.getByTestId('view-switch').waitFor()
        if (await phoneSwitch.count()) await phoneSwitch.click()
      }
      if (screen === 'board') await p.getByTestId('board').waitFor()
    }
    await p.waitForTimeout(400) // let entrance motion settle
    const path = `${opts.out}/${name}.png`
    await p.screenshot({ path, fullPage: settings.has(screen) })
    if (screen === 'check-accepted') {
      await p.getByTestId('message').getByRole('button', { name: 'Undo' }).click()
      await p.getByRole('heading', { level: 1, name: 'Show the settings level as a path picker' }).waitFor()
    }
    console.log(`SHOT ${path}`)
    if (screen === 'outline') await p.evaluate(() => localStorage.removeItem('nucleus.panel.side'))
  }
  // A screen that never gets ready fails on its own, not at the test's limit.
  for (const p of [page, admin, todayPage]) p?.setDefaultTimeout(15_000)
  const failed: string[] = []
  // One failed screen doesn't cost the others their screenshots.
  const attempt = async (p: Page, screen: string, name: string) => {
    try {
      await shoot(p, screen, name)
    } catch (e) {
      failed.push(`${name}: ${e instanceof Error ? e.message : String(e)}`)
      if (p.isClosed()) throw new Error(failed.join('\n\n'))
    }
  }
  for (const viewport of opts.viewports) {
    for (const p of [page, admin, todayPage]) {
      await p?.setViewportSize(sizes[viewport])
      await p?.context().newCDPSession(p).then((cdp) => cdp.send('Emulation.setTouchEmulationEnabled', { enabled: viewport === 'tablet' }))
    }
    for (const theme of opts.themes) {
      for (const p of [page, admin, todayPage]) await p?.emulateMedia({ colorScheme: theme })
      for (const screen of opts.screens) {
        await attempt(screen === 'today' && todayPage ? todayPage : page, screen, `${viewport}-${theme}-${screen}`)
        if (admin && asAdmin.has(screen)) await attempt(admin, screen, `${viewport}-${theme}-${screen}-admin`)
      }
    }
  }
  if (failed.length > 0) throw new Error(`${failed.length} screen(s) failed\n${failed.join('\n\n')}`)
})
