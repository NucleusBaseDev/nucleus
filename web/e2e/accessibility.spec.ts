import AxeBuilder from '@axe-core/playwright'
import type { BrowserContext } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { agentOf } from './agent-helpers.ts'
import { KNOWN, type KnownProblem } from './a11yKnown.ts'
import { cmd, createPage, enterEdit, isolatedOrg, isPhone, uniq, withIds, type Org } from './kb-helpers.ts'
import { CHOICES_DOC, SAMPLE_DOC } from './sample-doc.ts'
import { activate, expect, test, type Page } from './test.ts'

// The main screens with real content have no accessibility problem that axe
// finds at WCAG A or AA, in light and dark, on the computer and the phone.
// Stories check single components the same way (web/.storybook).

const RULES = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22a', 'wcag22aa']

type Seed = { org: Org; projectId: string; pageId: string; cookies: Awaited<ReturnType<BrowserContext['cookies']>> }

/** Every kind of block, and lists to choose from. */
const DOC = { schemaVersion: 1, content: [...SAMPLE_DOC.content, ...CHOICES_DOC.content] }

/** An admin of their own organization, with a project, issues in several states, one of them full, and a page with every kind of block. */
async function seed(page: Page): Promise<Seed> {
  const { request } = page
  const org = await isolatedOrg(request, 'Accessibility')
  const project = await cmd<{ id: string; statuses: { id: string; name: string }[] }>(request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Website', keyPrefix: 'WEB' })
  const label = { orgId: org.orgId, projectId: project.id, labelId: uuidv7(), name: 'Design', color: 'violet' }
  await cmd(request, 'issues.CreateLabel', label)
  const user = { userId: uuidv7(), username: uniq('axe').replace(' ', '-'), password: 'member password 1234' }
  await cmd(request, 'org.CreateUser', user)
  await cmd(request, 'org.GrantRole', { orgId: org.orgId, userId: user.userId, resourceKind: 'org', resourceId: org.orgId, role: 'admin' })
  const { today } = await (await request.get(`/api/v1/o/${org.orgId}/today?workspaceId=${org.wsId}`)).json() as { today: string }
  const first = uuidv7()
  const description = withIds(DOC)
  const issues = [
    { issueId: first, title: 'Ship the priority field', priority: 'urgent', type: 'Feature', status: 'In progress', description },
    { title: 'Fix the stale draft', priority: 'high', type: 'Bug', status: 'Todo' },
    { title: 'Tidy the menu spacing', priority: 'medium', type: 'Task', status: 'Todo', parent: 'WEB-1' },
    { title: 'Polish the icon', priority: 'low', type: 'Task', status: 'Done' },
    { title: 'An idea without a priority', priority: 'none', type: 'Task', status: 'Backlog' },
  ]
  for (const issue of issues) await cmd(request, 'issues.CreateIssue', { orgId: org.orgId, projectId: project.id, issueId: uuidv7(), ...issue })
  await cmd(request, 'issues.SetAssignee', { orgId: org.orgId, issueId: first, assigneeId: user.userId })
  await cmd(request, 'issues.SetDueDate', { orgId: org.orgId, issueId: first, dueDate: today })
  await cmd(request, 'issues.ChangeLabels', { orgId: org.orgId, issueId: first, add: [label.labelId], remove: [] })
  await cmd(request, 'issues.AddComment', { orgId: org.orgId, issueId: first, commentId: uuidv7(), content: withIds({ schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Looks right to me.' }] }] }) })
  // Something for every group of Today.
  const review = project.statuses.find((s) => s.name === 'Review')!
  await cmd(request, 'issues.SetStatusWaits', { orgId: org.orgId, projectId: project.id, statusId: review.id, waitsForPerson: true })
  for (const status of ['Review', 'In progress']) await cmd(request, 'issues.CreateIssue', { orgId: org.orgId, projectId: project.id, issueId: uuidv7(), title: `One in ${status}`, status })
  await (await agentOf(request))('issue_claim', { orgId: org.orgId, key: 'WEB-7', place: 'a-branch' })
  const pageId = await createPage(request, org, { name: 'Design notes', doc: DOC })
  // The page's choices are open, the issue's are marked as done.
  await cmd(request, 'issues.SetChoicesDone', { orgId: org.orgId, issueId: first, done: true })
  const signIn = await request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username: user.username, password: user.password } } })
  expect(signIn.ok()).toBe(true)
  return { org, projectId: project.id, pageId, cookies: await page.context().cookies() }
}

const project = async (page: Page, { org }: Seed, view: 'List' | 'Board') => {
  await page.goto(`/o/${org.orgId}/p/WEB`)
  await activate(page.getByTestId('view-switch').getByRole('radio', { name: view }))
  await expect(page.getByText('Fix the stale draft')).toBeVisible()
}
const openPage = async (page: Page, { org, pageId }: Seed) => {
  await page.goto(`/o/${org.orgId}/page/${pageId}`)
  await expect(page.getByText('A quote holds any blocks.')).toBeVisible()
}
const settings = async (page: Page, { org }: Seed, level: 'workspace' | 'project', id: string) => {
  await page.goto(`/settings/${level === 'project' ? 'statuses' : 'general'}?org=${org.orgId}&level=${level}&id=${id}`)
  // The levels show before their settings.
  await expect(page.getByTestId('settings-body')).toBeVisible()
  if (level === 'project') await expect(page.getByRole('button', { name: 'Actions for Design', exact: true })).toBeVisible()
}

/** Opens each screen, ready to check. */
const SCREENS: Record<string, (page: Page, s: Seed) => Promise<void>> = {
  Today: async (page, { org }) => {
    await page.goto(`/o/${org.orgId}/w/${org.wsId}/today`)
    await expect(page.getByTestId('group-name')).toHaveText(['Due', 'Needs you', 'Agents at work', 'Changed since you last looked'])
  },
  List: (page, s) => project(page, s, 'List'),
  Board: (page, s) => project(page, s, 'Board'),
  Issue: async (page, { org }) => {
    await page.goto(`/o/${org.orgId}/issue/WEB-1`)
    await expect(page.getByText('A quote holds any blocks.')).toBeVisible()
    await expect(page.getByText('Looks right to me.')).toBeVisible()
  },
  'Page, reading': openPage,
  'Page, editing': async (page, s) => {
    await openPage(page, s)
    await enterEdit(page)
  },
  'Link suggestions': async (page, { org }) => {
    const pageId = await createPage(page.request, org, { name: 'Linking' })
    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await enterEdit(page)
    await page.keyboard.type('@')
    await expect(page.getByTestId('link-suggestions').getByRole('option')).toHaveCount(7)
  },
  Image: async (page, { org }) => {
    // A drawing larger than either window, so that every button shows; the policy allows images from the web only.
    await page.route('https://example.test/plan.svg', (route) => route.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="2400" height="1800"><rect width="2400" height="1800" fill="teal"/></svg>' }))
    const doc = { schemaVersion: 1, content: [{ type: 'image', attrs: { src: 'https://example.test/plan.svg', alt: 'Floor plan', title: 'Figure 1. The ground floor' } }] }
    const pageId = await createPage(page.request, org, { name: 'Plans', doc })
    await page.goto(`/o/${org.orgId}/page/${pageId}`)
    await activate(page.getByRole('button', { name: 'Open image: Floor plan' }))
    await expect(page.getByRole('button', { name: 'Show real size' })).toBeVisible()
  },
  Search: async (page, { org }) => {
    await page.goto(`/o/${org.orgId}/search?q=the`)
    await expect(page.getByText('Fix the stale draft')).toBeVisible()
  },
  Activity: async (page, { org }) => {
    await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
    await expect(page.getByTestId('activity-open').filter({ hasText: 'Design notes' })).toBeVisible()
  },
  'Workspace settings': (page, s) => settings(page, s, 'workspace', s.org.wsId),
  'Project settings': (page, s) => settings(page, s, 'project', s.projectId),
  Dialog: async (page, s) => {
    await settings(page, s, 'project', s.projectId)
    await activate(page.getByRole('button', { name: 'Actions for Design', exact: true }))
    await activate(page.getByRole('menuitem', { name: 'Remove…' }))
    await expect(page.getByTestId('delete-label-dialog')).toBeVisible()
  },
  Menu: async (page, { org }) => {
    await page.goto(`/o/${org.orgId}/issue/WEB-1`)
    await activate(page.getByTestId('item-more'))
    await expect(page.getByRole('menu')).toBeVisible()
  },
  // A sheet on the phone, a panel beside its button on the computer.
  Sheet: async (page, s) => {
    await project(page, s, 'List')
    await activate(page.getByTestId('filter-button'))
    await expect(page.getByTestId('filter-menu')).toBeVisible()
  },
}

/** The problems axe finds now, each as one line that names the rule and the element, without the known ones. */
async function problems(page: Page, known: KnownProblem[], found: Set<KnownProblem>) {
  const { violations } = await new AxeBuilder({ page }).withTags(RULES).analyze()
  const lines: string[] = []
  for (const { id, help, nodes } of violations) {
    for (const node of nodes) {
      const selector = node.target.flat().join(' ')
      const matches = await Promise.all(known.map((k) => k.rule === id && page.locator(selector).first().evaluate((el, s) => el.matches(s), k.element)))
      const entry = known[matches.indexOf(true)]
      if (entry) found.add(entry)
      else lines.push(`${id} (${help}): ${node.html.slice(0, 300)}\n    at ${selector}\n    ${[...node.any, ...node.all, ...node.none].map((c) => c.message).join('; ')}`)
    }
  }
  return lines
}

async function check(page: Page, screen: string) {
  const known = KNOWN.filter((k) => k.screens.includes(screen) && (!k.project || k.project === test.info().project.name))
  const found = new Set<KnownProblem>()
  const lines: string[] = []
  for (const colorScheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme })
    await expect(page.locator('html')).toHaveAttribute('data-theme', colorScheme)
    lines.push(...(await problems(page, known, found)).map((l) => `${screen}, ${isPhone(page) ? 'phone' : 'computer'}, ${colorScheme}: ${l}`))
  }
  expect(lines.join('\n'), 'accessibility problems').toBe('')
  expect(known.filter((k) => !found.has(k)), 'known problems that are gone: remove them from a11yKnown.ts').toEqual([])
}

// Nothing moves or fades while axe measures contrast. Without the service
// worker, which can answer before page.route does.
test.use({ contextOptions: { reducedMotion: 'reduce' }, serviceWorkers: 'block' })

test.describe('signed out', () => {
  test.use({ storageState: { cookies: [], origins: [] } })
  test('Sign-in has no accessibility problems', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByRole('button', { name: 'Sign in to Nucleus' })).toBeVisible()
    await check(page, 'Sign-in')
  })
})

let seeded: Promise<Seed> | undefined
for (const [screen, open] of Object.entries(SCREENS)) {
  test(`${screen} has no accessibility problems`, async ({ page }) => {
    const s = await (seeded ??= seed(page))
    await page.context().addCookies(s.cookies)
    await open(page, s)
    await check(page, screen)
  })
}
