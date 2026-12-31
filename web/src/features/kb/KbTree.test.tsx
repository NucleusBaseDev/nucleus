// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { FolderRow, PageMetaRow } from '../../data/kb'
import { buildTree } from '../../data/kbHooks'
import { KbTree } from './KbTree'

vi.mock('@tanstack/react-router', () => ({ useNavigate: () => vi.fn() }))
vi.mock('../../data/access', () => ({ useCan: () => false }))
vi.mock('../../data/kbHooks', async (orig) => ({
  ...(await orig<typeof import('../../data/kbHooks')>()),
  useKb: () => ({ onEvent: () => () => {}, failedFor: () => undefined }),
  useKbVersion: () => 0,
}))
vi.mock('../../data/kbContext', async (original) => ({ ...(await original<object>()), useKbContext: () => ({ orgId: 'org-tree-tip', ws: { id: 'ws', kbId: 'kb' } }) }))
vi.mock('./actions', () => ({ useKbActions: () => ({}) }))

// jsdom lays nothing out: a name is "cut off" when longer than 20 characters.
const WIDTH = 20
beforeEach(() => {
  vi.useFakeTimers()
  vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(function (this: HTMLElement) {
    return this.textContent?.length ?? 0
  })
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(function (this: HTMLElement) {
    return Math.min(WIDTH, this.textContent?.length ?? 0)
  })
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

const now = '2026-11-27T10:00:00Z'
const folder = (id: string, name: string): FolderRow => ({ id, workspaceId: 'ws', parentId: 'home', name, isHome: false, revision: 1, updatedAt: now })
const page = (id: string, name: string): PageMetaRow => ({ id, workspaceId: 'ws', folderId: 'home', name, revision: 1, contentRevision: 1, updatedAt: now })
const LONG_FOLDER = 'A folder whose name is far too long'
const LONG_PAGE = 'A page whose name is far too long'

function renderTree() {
  const folders = new Map([['home', { ...folder('home', 'Home'), parentId: null, isHome: true }], ['f1', folder('f1', 'Docs')], ['f2', folder('f2', LONG_FOLDER)]])
  const pages = new Map([['p1', page('p1', 'Intro')], ['p2', page('p2', LONG_PAGE)]])
  const model = buildTree(
    { workspaceId: 'ws', homeFolderId: 'home', folderIds: [...folders.keys()], pageIds: [...pages.keys()] },
    (id) => folders.get(id),
    (id) => pages.get(id),
  )
  render(<KbTree model={model} />)
}

const row = (name: string) => screen.getByRole('treeitem', { name })
const settle = () => act(() => vi.advanceTimersByTime(400))
const tip = () => document.querySelector('[role="tooltip"]')?.textContent ?? null

it.each([
  ['folder', 'Docs'],
  ['page', 'Intro'],
])('shows no full name for a %s whose name fits, on focus or hover', async (_kind, name) => {
  renderTree()
  act(() => row(name).focus())
  await settle()
  expect(tip()).toBeNull()
  fireEvent.pointerOver(row(name), { pointerType: 'mouse' })
  await settle()
  expect(tip()).toBeNull()
})

it.each([
  ['folder', LONG_FOLDER],
  ['page', LONG_PAGE],
])('shows the full name of a %s whose name is cut off, on focus and on hover', async (_kind, name) => {
  renderTree()
  act(() => row(name).focus())
  await act(() => vi.advanceTimersByTime(299))
  expect(tip()).toBeNull()
  await act(() => vi.advanceTimersByTime(1))
  expect(tip()).toBe(name)
  act(() => row(name).blur())
  await settle()
  expect(tip()).toBeNull()
  fireEvent.pointerOver(row(name), { pointerType: 'mouse' })
  await settle()
  expect(tip()).toBe(name)
})
