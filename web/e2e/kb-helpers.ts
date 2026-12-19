import { activate } from './test.ts'
import { expect, type APIRequestContext, type Page } from '@playwright/test'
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

/** Enters edit mode on the open page or issue (they open read-only); focus goes to the body. */
export async function enterEdit(page: Page) {
  const toggle = page.getByTestId('edit-toggle')
  await expect(toggle).toHaveAccessibleName('Edit')
  await activate(toggle)
  await expect(page.getByTestId('editor')).toHaveAttribute('data-mode', 'edit')
  await expect(page.getByTestId('editor')).toBeFocused()
}
