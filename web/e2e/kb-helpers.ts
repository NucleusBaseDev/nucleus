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

/** From 600 to 1,024px: the rail and the right column open over the content, Sort and Group are in "⋯". */
export const isTablet = (page: Page) => !isPhone(page) && (page.viewportSize()?.width ?? 1280) <= 1024

/** The rail: on the phone layout it is a sheet opened from the header. An issue or page has Back there instead, so Today comes first. A tablet opens it over the content. */
export async function openRail(page: Page) {
  const nav = page.getByRole('navigation', { name: 'Workspace' })
  if (isTablet(page)) {
    // A window that has just been made narrower still shows the rail beside the content.
    await expect(page.locator('[data-rail-over]')).toBeVisible()
    const toggle = page.getByTestId('navigation-panel-toggle')
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') await activate(toggle)
    await expect(nav).toBeVisible()
    return nav
  }
  if (!isPhone(page)) return nav
  if (!(await nav.isVisible())) {
    // An issue and a page have Back in its place.
    if (/\/(issue|page)\//.test(page.url()) && !(await page.getByTestId('not-found').count())) {
      await expect(page.getByTestId('item-back')).toBeVisible()
      await activate(page.getByRole('navigation', { name: 'Main' }).getByText('Today'))
    }
    await activate(page.getByRole('button', { name: 'Menu', exact: true }))
  }
  await expect(nav).toBeVisible()
  return nav
}

/** The tree row (treeitem) with this exact name. */
export const row = (page: Page, name: string) => page.getByRole('treeitem', { name, exact: true })

/** Closes what openAttributes opened. */
export async function closeAttributes(page: Page) {
  if (!isPhone(page)) return
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog', { name: 'Attributes' })).toHaveCount(0)
  await expect(page.getByTestId('item-more')).toBeFocused()
}

/** Opens these folders in the phone's menu: it opens from Today, where no open page opens its folders. */
export async function expandFolders(page: Page, ...names: string[]) {
  if (!isPhone(page)) return
  for (const name of names) {
    await expect(row(page, name)).toBeVisible()
    if ((await row(page, name).getAttribute('aria-expanded')) !== 'true') await row(page, name).press('ArrowRight')
    await expect(row(page, name)).toHaveAttribute('aria-expanded', 'true')
  }
}

/** Edit, Save version or History of the open page or issue, ready to press: Save version is in its "⋯" menu, and on a phone all three are. */
export async function itemAction(page: Page, testId: 'edit-toggle' | 'save-version' | 'history-toggle') {
  if (isPhone(page) || testId === 'save-version') await activate(page.getByTestId('item-more'))
  return page.getByTestId(testId)
}

/** Leaves the open issue, one level back: with Back on a phone, with Esc elsewhere. */
export async function leaveIssue(page: Page) {
  if (isPhone(page)) await activate(page.getByTestId('item-back'))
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

/** The phone's + in the tab bar, with its sheet open. */
export async function openAdd(page: Page) {
  await activate(page.getByRole('navigation', { name: 'Main' }).getByRole('button', { name: 'New', exact: true }))
  const sheet = page.getByRole('dialog', { name: 'New', exact: true })
  await expect(sheet).toBeVisible()
  return sheet
}

/** The open project's new-issue field: on the screen on the desktop, behind + in the tab bar on a phone. */
export async function openQuickAdd(page: Page) {
  const field = page.getByTestId('quick-add')
  if (isPhone(page)) {
    await activate((await openAdd(page)).getByTestId('add-issue'))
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

/** Collapse all or Expand all, ready to press: in the Group menu, or in the "⋯" menu of a phone and a tablet. */
export async function foldAll(page: Page, name: 'Collapse all' | 'Expand all') {
  await activate(page.getByTestId(isPhone(page) || isTablet(page) ? 'view-more' : 'group-button'))
  return page.getByRole('menuitem', { name })
}

/** Shows the open project as a list or a board: with the switch, or a phone's one button to the other view. */
export async function showAs(page: Page, view: 'Board' | 'List') {
  const button = page.getByTestId('view-switch')
  if (!isPhone(page)) return activate(button.getByRole('radio', { name: view }))
  await expect(button).toBeVisible()
  const wanted = page.getByRole('button', { name: `Show as ${view.toLowerCase()}` })
  if (await wanted.count()) await activate(wanted)
}

/** Chooses how the open project is sorted or grouped: in its menu, or from the "⋯" menu of a phone and a tablet. */
export async function chooseView(page: Page, kind: 'sort' | 'group', name: string) {
  const inMore = isPhone(page) || isTablet(page)
  if (inMore) await activate(page.getByTestId('view-more'))
  await activate(page.getByTestId(`${kind}-button`))
  const choices = page.getByTestId(`${kind}-menu`)
  await activate(choices.getByRole(inMore ? 'radio' : 'menuitemradio', { name, exact: true }))
  if (inMore) await activate(choices.getByRole('button', { name: 'Close' }))
  await expect(choices).toHaveCount(0)
  // Focus goes back a moment later.
  await expect(page.getByTestId(inMore ? 'view-more' : `${kind}-button`)).toBeFocused()
}

/** What the open project is sorted or grouped by. */
export async function expectView(page: Page, kind: 'sort' | 'group', name: string) {
  const inMore = isPhone(page) || isTablet(page)
  if (inMore) await activate(page.getByTestId('view-more'))
  await expect(page.getByTestId(`${kind}-button`)).toHaveAccessibleName(name)
  if (inMore) await page.keyboard.press('Escape')
}

/** The open issue's place in the view it was opened from: in its header, or in a phone's "⋯" menu. */
export async function expectPosition(page: Page, text: string) {
  if (!isPhone(page)) return expect(page.getByTestId('issue-position')).toContainText(text)
  await activate(page.getByTestId('item-more'))
  await expect(page.getByTestId('issue-position')).toContainText(text)
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('issue-position')).toHaveCount(0)
}

/** Previous issue or Next issue, ready to press: in the header, or in a phone's "⋯" menu. */
export async function issueStep(page: Page, name: 'Previous issue' | 'Next issue') {
  if (!isPhone(page)) return page.getByRole('button', { name })
  await activate(page.getByTestId('item-more'))
  return page.getByRole('menuitem', { name })
}

/** Turns Today's All workspaces on or off: its switch, or a choice in a phone's "⋯" menu. */
export async function setAllWorkspaces(page: Page) {
  if (!isPhone(page)) return activate(page.getByRole('switch', { name: 'All workspaces' }))
  await activate(page.getByTestId('today-more'))
  await activate(page.getByTestId('today-all'))
}

export async function expectAllWorkspaces(page: Page, on: boolean) {
  if (!isPhone(page)) return expect(page.getByRole('switch', { name: 'All workspaces' })).toBeChecked({ checked: on })
  const before = await page.evaluateHandle(() => document.activeElement)
  await activate(page.getByTestId('today-more'))
  await expect(page.getByTestId('today-all')).toBeChecked({ checked: on })
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('today-all')).toHaveCount(0)
  await before.evaluate((el) => (el as HTMLElement | null)?.focus())
}

/** Makes a project's title filter reachable: a phone keeps it in the Filter sheet. */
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

/** Shows the open issue's attributes: a phone has them in a sheet of the "⋯" menu. */
export async function openAttributes(page: Page) {
  if (!isPhone(page) || (await page.getByRole('dialog', { name: 'Attributes' }).isVisible())) return
  await activate(page.getByTestId('item-more'))
  await activate(page.getByRole('menuitem', { name: 'Attributes' }))
  await expect(page.getByRole('dialog', { name: 'Attributes' })).toBeVisible()
}

/** Shows the issue's empty fields, which fold behind one line (FEN-328). */
export async function openEmptyFields(page: Page) {
  await openAttributes(page)
  const fold = page.getByTestId('empty-fields')
  await activate(fold)
  await expect(fold).toHaveAttribute('aria-expanded', 'true')
}
