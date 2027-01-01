// Written by `dev shots` (tools/dev/shots.go) into web/.dev/ and run there;
// never committed under web/. It seeds a small demo project and page, then
// screenshots each screen in each viewport and theme. Settings screens that
// differ by role (users, members) are taken again as a non-root admin, with
// an -admin suffix; settings shots are full-page, so no row falls below the fold.
import { test, type Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, firstOrg } from '../e2e/kb-helpers.ts'
import { SAMPLE_DOC } from '../e2e/sample-doc.ts'

type Options = { screens: string[]; themes: ('light' | 'dark')[]; viewports: string[]; out: string }
const opts = JSON.parse(process.env.NUCLEUS_SHOTS ?? '{}') as Options
const sizes: Record<string, { width: number; height: number }> = {
  desktop: { width: 1280, height: 720 },
  phone: { width: 390, height: 844 },
}

const PASSWORD = 'design pass password'
const settings = new Set(['users', 'users-deactivate', 'members', 'password', 'tokens', 'accessibility', 'settings', 'project-settings', 'trash', 'retention', 'backup', 'workspace-trash', 'audit'])
const CRITERIA = '## Acceptance criteria\n\n- [x] One\n- [x] Two\n- [x] Three\n- [ ] Four\n- [ ] Five\n'
const asAdmin = new Set(['users', 'users-deactivate', 'members'])

test('design shots', async ({ page, browser, baseURL }) => {
  // Room for the seeding and for every shot to run into its own 15 s limit.
  test.setTimeout(120_000 + 20_000 * opts.screens.length * opts.themes.length * opts.viewports.length)
  const org = await firstOrg(page.request)
  // A key prefix no other run uses: S plus four random letters.
  const key = 'S' + Array.from(crypto.getRandomValues(new Uint8Array(4)), (b) => 'ABCDEFGHJKLMNPRSTUVWXYZ'[b % 23]).join('')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', {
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
  let lastIssueId = ''
  for (const [index, [title, priority, type]] of seeds.entries()) {
    const issueId = uuidv7()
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
  for (const [name, color] of [['Design', 'violet'], ['Backend', 'sky'], ['Blocked', 'red']]) {
    await cmd(page.request, 'issues.CreateLabel', { orgId: org.orgId, projectId: project.id, labelId: uuidv7(), name, color })
  }
  const pageId = await createPage(page.request, org, { name: 'Design notes', doc: SAMPLE_DOC })
  // For the AI banner: a page tagged for AI.
  let aiPageId = ''
  if (opts.screens.includes('ai-page')) {
    aiPageId = await createPage(page.request, org, { name: 'Agent notes', doc: SAMPLE_DOC })
    await cmd(page.request, 'kb.SetUserAITag', { orgId: org.orgId, itemKind: 'page', itemId: aiPageId })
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
  const routes: Record<string, string> = {
    home: `/o/${org.orgId}`,
    today: `/o/${org.orgId}/w/${org.wsId}/today`,
    list: `/o/${org.orgId}/p/${key}`,
    // The same project as a board (the switch is remembered, so set it below).
    board: `/o/${org.orgId}/p/${key}`,
    issue: `/o/${org.orgId}/issue/${key}-1`,
    page: `/o/${org.orgId}/page/${pageId}`,
    // A page tagged for AI, with its banner.
    'ai-page': `/o/${org.orgId}/page/${aiPageId}`,
    activity: `/o/${org.orgId}/w/${org.wsId}/activity`,
    // The page with the Activity panel open over it (opened below).
    'activity-panel': `/o/${org.orgId}/page/${pageId}`,
    users: `/settings/users?org=${org.orgId}`,
    // Users with the question before Deactivate open.
    'users-deactivate': `/settings/users?org=${org.orgId}`,
    members: `/settings/members?org=${org.orgId}`,
    password: `/settings/password?org=${org.orgId}`,
    tokens: `/settings/tokens?org=${org.orgId}`,
    accessibility: `/settings/accessibility?org=${org.orgId}`,
    // Level settings: the workspace's, its KB switch and templates.
    settings: `/settings/level?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    // The project's statuses, issue types and labels.
    'project-settings': `/settings/level?org=${org.orgId}&level=project&id=${project.id}`,
    // The workspace's trash and Delete workspace, scrolled to.
    trash: `/settings/level?org=${org.orgId}&level=workspace&id=${org.wsId}`,
    'workspace-trash': `/o/${org.orgId}/w/${org.wsId}/trash`,
    audit: `/audit?org=${org.orgId}`,
    backup: `/settings/level?org=${org.orgId}&level=instance`,
    retention: `/settings/level?org=${org.orgId}&level=instance`,
    // Search results for a common word: issues and the sample page, matches marked.
    search: `/o/${org.orgId}/search?q=the`,
    // The command palette over the project list, typed into; the shortcut list over it.
    palette: `/o/${org.orgId}/p/${key}`,
    shortcuts: `/o/${org.orgId}/p/${key}`,
  }
  const shoot = async (p: Page, screen: string, name: string) => {
    // The live-events connection stays open while the organization is loaded.
    await p.goto(routes[screen], { waitUntil: 'load' })
    if (screen === 'today') await p.getByTestId('today-row').filter({ hasText: seeds[0][0] }).waitFor()
    if (screen === 'ai-page') await p.getByTestId('ai-banner').waitFor()
    if (screen === 'audit') await p.getByRole('list', { name: 'Audit events' }).waitFor()
    if (screen === 'backup') {
      await p.getByRole('tab', { name: 'Backup' }).click()
      await p.getByRole('button', { name: 'Start backup' }).waitFor()
    }
    if (screen === 'retention') await p.getByTestId('setting-version_retention').waitFor()
    if (screen === 'workspace-trash') await p.getByText('Previous design notes', { exact: true }).waitFor()
    if (screen === 'activity-panel') {
      if (p.viewportSize()!.width < 600) await p.getByRole('button', { name: 'Open navigation' }).click()
      await p.getByTestId('activity-panel-toggle').click()

    }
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
      await p.getByTestId('view-switch').getByRole('radio', { name: screen === 'board' ? 'Board' : 'List' }).click()
      if (screen === 'board') await p.getByTestId('board').waitFor()
    }
    await p.waitForTimeout(400) // let entrance motion settle
    const path = `${opts.out}/${name}.png`
    await p.screenshot({ path, fullPage: settings.has(screen) })
    console.log(`SHOT ${path}`)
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
    for (const p of [page, admin, todayPage]) await p?.setViewportSize(sizes[viewport])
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
