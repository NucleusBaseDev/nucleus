import { activate } from './test.ts'
import { expect, type APIRequestContext, type Locator, type Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { BLOCK_TYPES } from '../src/editor/schema/model.ts'

// KB helpers over the HTTP API, signed in as the page's browser context.

export type Org = { orgId: string; wsId: string; homeId: string; name: string }

export interface DocNode {
  type: string
  attrs?: Record<string, unknown>
  content?: DocNode[]
  text?: string
  marks?: { type: string; attrs?: Record<string, unknown> }[]
}
export interface Doc {
  schemaVersion: number
  content: DocNode[]
}

/** The shared server's organization (global-setup.ts creates it), or the first one on a fresh server. */
export async function firstOrg(request: APIRequestContext, base = ''): Promise<Org> {
  const { orgs } = await (await request.get(`${base}/api/v1/orgs`)).json()
  expect(orgs.length).toBeGreaterThan(0)
  const org = await (await request.get(`${base}/api/v1/orgs/${orgs[0].id}`)).json()
  return { orgId: org.id, name: org.name, wsId: org.workspaces[0].id, homeId: org.workspaces[0].homeFolderId }
}

/** An isolated workspace for tests whose row order or pointer position matters. */
export async function isolatedOrg(request: APIRequestContext, label: string): Promise<Org> {
  const orgId = uuidv7()
  const name = uniq(label)
  const { workspaces: [workspace] } = await cmd<{ workspaces: { id: string; homeFolderId: string }[] }>(
    request, 'org.CreateOrg', { orgId, name },
  )
  return { orgId, name, wsId: workspace.id, homeId: workspace.homeFolderId }
}

/** Runs a command as the signed-in user and returns its result. */
export async function cmd<T = unknown>(request: APIRequestContext, name: string, payload: object, base = ''): Promise<T> {
  const s = await (await request.get(`${base}/api/v1/session`)).json()
  const res = await request.post(`${base}/api/v1/cmd/${name}`, {
    headers: { 'X-CSRF-Token': s.csrfToken },
    data: { commandId: uuidv7(), payload },
  })
  if (!res.ok()) throw new Error(`${name}: ${res.status()} ${await res.text()}`)
  return (await res.json()).result as T
}

const blocks = new Set<string>(BLOCK_TYPES)

/** A copy of the tree with a fresh UUIDv7 on every block that has none (the server requires them). */
export function withIds(doc: Doc): Doc {
  const walk = (nodes: DocNode[] | undefined): DocNode[] | undefined =>
    nodes?.map((n) => ({
      ...n,
      ...(blocks.has(n.type) ? { attrs: { ...n.attrs, id: (n.attrs?.id as string) ?? uuidv7() } } : {}),
      ...(n.content ? { content: walk(n.content) } : {}),
    }))
  return { ...doc, content: walk(doc.content) ?? [] }
}

/** A page name no other test uses. */
export const uniq = (base: string) => `${base} ${uuidv7().slice(-8)}`

export async function createPage(request: APIRequestContext, org: Org, opts: { name?: string; folderId?: string; doc?: Doc } = {}) {
  const pageId = uuidv7()
  await cmd(request, 'kb.CreatePage', {
    orgId: org.orgId,
    pageId,
    folderId: opts.folderId ?? org.homeId,
    name: opts.name ?? uniq('Page'),
    ...(opts.doc ? { content: withIds(opts.doc) } : {}),
  })
  return pageId
}

export async function createFolder(request: APIRequestContext, org: Org, name: string, parentId = org.homeId) {
  const folderId = uuidv7()
  await cmd(request, 'kb.CreateFolder', { orgId: org.orgId, folderId, parentId, name })
  return folderId
}

export async function readPage(request: APIRequestContext, org: Org, pageId: string, base = '') {
  const res = await request.get(`${base}/api/v1/o/${org.orgId}/pages/${pageId}`)
  expect(res.ok()).toBe(true)
  return (await res.json()) as { name: string; folderId: string; revision: number; contentRevision: number; content: Doc }
}

export async function readTree(request: APIRequestContext, org: Org) {
  const res = await request.get(`/api/v1/o/${org.orgId}/w/${org.wsId}/tree`)
  expect(res.ok()).toBe(true)
  return (await res.json()) as {
    folders: { id: string; name: string; parentId: string | null }[]
    pages: { id: string; name: string; folderId: string }[]
  }
}

export const isPhone = (page: Page) => (page.viewportSize()?.width ?? 1000) < 600

/** The rail: on the phone layout it is a sheet opened from the header. */
export async function openRail(page: Page) {
  if (!isPhone(page)) return page.getByRole('navigation', { name: 'Workspace' })
  const nav = page.getByRole('navigation', { name: 'Workspace' })
  if (!(await nav.isVisible())) await activate(page.getByRole('button', { name: 'Open navigation' }))
  await expect(nav).toBeVisible()
  return nav
}

/** The tree row (treeitem) with this exact name. */
export const row = (page: Page, name: string) => page.getByRole('treeitem', { name, exact: true })

/** Edit, Save version or History of the open page or issue, ready to press: Save version is in its "⋯" menu, and on a phone all three are. */
export async function itemAction(page: Page, testId: 'edit-toggle' | 'save-version' | 'history-toggle') {
  if (isPhone(page) || testId === 'save-version') await activate(page.getByTestId('item-more'))
  return page.getByTestId(testId)
}

/** Leaves the open issue, one level back: with Back on a phone, with Esc elsewhere. */
export async function leaveIssue(page: Page) {
  if (isPhone(page)) await activate(page.getByTestId('issue-back'))
  else await page.keyboard.press('Escape')
}

/** Enters edit mode on the open page or issue (they open read-only); focus goes to the body. */
export async function enterEdit(page: Page) {
  const toggle = await itemAction(page, 'edit-toggle')
  await expect(toggle).toHaveAccessibleName('Edit')
  await activate(toggle)
  await expect(page.getByTestId('editor')).toHaveAttribute('data-mode', 'edit')
  await expect(page.getByTestId('editor')).toBeFocused()
}

/** The open project's new-issue field: on the screen on the desktop, behind the + button on a phone. */
export async function openQuickAdd(page: Page) {
  const field = page.getByTestId('quick-add')
  if (isPhone(page)) {
    await activate(page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'New issue' }))
    await expect(field).toBeFocused()
  }
  return field
}

/** On a phone, closes the sheet that holds the new-issue field. */
export async function closeQuickAdd(page: Page) {
  const sheet = page.getByTestId('quick-add-sheet')
  if (!(await sheet.count())) return
  await activate(sheet.getByRole('button', { name: 'Close' }))
  await expect(sheet).toHaveCount(0)
  // Focus goes back a moment later.
  await expect(page.locator(':focus')).toHaveCount(1)
}

/** Collapse all or Expand all, ready to press: in the Group menu, or in a phone's Filter sheet, which openViewControls opens. */
export async function foldAll(page: Page, name: 'Collapse all' | 'Expand all') {
  if (isPhone(page)) return page.getByRole('button', { name })
  await activate(page.getByTestId('group-button'))
  return page.getByRole('menuitem', { name })
}

/** Makes a project's title filter, sort, group and Collapse all reachable: a phone keeps them in the Filter sheet. */
export async function openViewControls(page: Page) {
  if (!isPhone(page)) return
  await activate(page.getByTestId('filter-button'))
  await expect(page.getByTestId('filter-menu')).toBeVisible()
}

/** On a phone, closes the Filter sheet. */
export async function closeViewControls(page: Page) {
  const sheet = page.getByTestId('filter-menu')
  if (!isPhone(page)) return
  await activate(sheet.getByRole('button', { name: 'Close' }))
  await expect(sheet).toHaveCount(0)
  // Focus goes back a moment later.
  await expect(page.getByTestId('filter-button')).toBeFocused()
}

/** Opens one screen of Settings from anywhere in an organization, the way a person does: the rail's Settings, then the menu. */
export async function enterSettings(page: Page, name: string) {
  const rail = await openRail(page)
  await activate(rail.getByTestId('settings-link'))
  await expect(page.getByRole('navigation', { name: 'Settings menu' })).toBeVisible()
  const entry = page.getByRole('navigation', { name: 'Settings menu' }).getByRole('link', { name, exact: true })
  if (!(await entry.getAttribute('aria-current'))) await activate(entry)
  await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible()
}

/** Presses Lock for levels below (or takes it off) in a setting's menu. */
export async function toggleLock(page: Page, row: Locator, locked: boolean) {
  await activate(row.getByTestId('setting-more'))
  const item = page.getByTestId('setting-lock')
  await expect(item).toHaveAttribute('aria-checked', String(!locked))
  await activate(item)
  await expect(item).toHaveCount(0)
  await expect(row.getByText('Locked for the levels below.')).toHaveCount(locked ? 1 : 0)
}

/** Opens another screen of Settings from its menu: on the phone the menu is a screen of its own, one step back. */
export async function openSettings(page: Page, name: string) {
  const back = page.getByTestId('settings-back')
  if (await back.isVisible()) await activate(back)
  await activate(page.getByRole('navigation', { name: 'Settings menu' }).getByRole('link', { name, exact: true }))
  await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible()
}

/** Switches Settings to another level through its step of the level picker. */
export async function chooseLevel(page: Page, level: 'org' | 'workspace' | 'project', name: string) {
  await activate(page.getByTestId(`settings-level-${level}`))
  await activate(page.getByTestId(`settings-level-${level}-menu`).getByRole('menuitemradio', { name }))
  await expect(page.getByTestId('settings-level')).toHaveAttribute('data-level', new RegExp(`^${level}:`))
}

/** Shows the issue's empty fields, which fold behind one line (FEN-328). */
export async function openEmptyFields(page: Page) {
  const fold = page.getByTestId('empty-fields')
  await activate(fold)
  await expect(fold).toHaveAttribute('aria-expanded', 'true')
}
