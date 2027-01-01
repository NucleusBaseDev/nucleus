// React bindings of the KB data layer. Components read server state only
// through these and the queries in this folder (AD-16: never fetch).

import { skipToken, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useSyncExternalStore } from 'react'
import { markedKey, type MarkedChoices } from './choiceMarks'
import type { Tag } from './client'
import { kbFor, kbKeys, type FolderRow, type KbData, type PageAi, type PageMetaRow, type TreeIds } from './kb'
import { byName, comparePaths } from './nameOrder'

export function useKb(): KbData {
  return kbFor(useQueryClient())
}

/** Re-renders on every change of the queue or of local KB state (save status, stale pages). */
export function useKbVersion() {
  const kb = useKb()
  return useSyncExternalStore(
    (fn) => kb.subscribe(fn),
    () => kb.snapshot(),
  )
}

/** A cached row, kept up to date; never fetched on its own (lists and reads seed it). */
export function useRow<T>(key: readonly unknown[]): T | undefined {
  return useQuery<T>({ queryKey: key, queryFn: skipToken, staleTime: Infinity }).data
}

export const useFolder = (orgId: string, id: string | undefined) => useRow<FolderRow>(kbKeys.folder(orgId, id ?? ''))
export const usePageMeta = (orgId: string, id: string | undefined) => useRow<PageMetaRow>(kbKeys.pageMeta(orgId, id ?? ''))

/** What is known about the page's AI tag; it comes with the page. */
export const usePageAi = (orgId: string, id: string) => useRow<PageAi>(kbKeys.pageAi(orgId, id))

/** Who finished the choices on a page or in a description; it comes with the item. */
export const useMarkedChoices = (orgId: string, kind: 'page' | 'issue', id: string) => useRow<MarkedChoices>(markedKey(kind, orgId, id))

/** Re-renders whenever any cached KB row of the org changes. */
function useOrgCacheVersion(orgId: string) {
  const qc = useQueryClient()
  return useSyncExternalStore(
    (fn) =>
      qc.getQueryCache().subscribe((ev) => {
        const k = ev.query.queryKey
        if (k[0] === 'kb' && k[1] === orgId && ev.type === 'updated') fn()
      }),
    () => cacheVersion(qc, orgId),
  )
}

// A cheap fingerprint of the org's KB rows: their dataUpdatedAt values.
function cacheVersion(qc: ReturnType<typeof useQueryClient>, orgId: string) {
  let v = 0
  for (const q of qc.getQueryCache().findAll({ queryKey: kbKeys.all(orgId) })) v = (v * 31 + q.state.dataUpdatedAt + q.state.dataUpdateCount) % 1_000_000_007
  return v
}

export type TreeNode = {
  kind: 'folder' | 'page'
  id: string
  name: string
  parentId: string
  depth: number
  /** The tag in force: its own, else the nearest one up the folders; '' for none. */
  tag: Tag
  row: FolderRow | PageMetaRow
}

export type TreeModel = {
  homeId: string
  workspaceId: string
  folders: Map<string, FolderRow>
  pages: Map<string, PageMetaRow>
  /** A folder's children: folders first, then pages, each by name (nameOrder.ts). */
  children(folderId: string): TreeNode[]
  /** Folder names from Home (excluded) down to folderId. */
  path(folderId: string): string[]
  /** The tag a folder passes on: its own, else the nearest one above it; '' for none. */
  tagOf(folderId: string): Tag
  /** The workspace's templates (FR-36), by folder path then name: confirmed pages only. */
  templates(): TemplateEntry[]
}

/** A template page and the names of its folder from Home (excluded) down. */
export type TemplateEntry = { id: string; name: string; folderId: string; path: string[] }

/** Builds the tree model from the cached rows (pure; tested). */
export function buildTree(ids: TreeIds, folder: (id: string) => FolderRow | undefined, page: (id: string) => PageMetaRow | undefined): TreeModel {
  const folders = new Map<string, FolderRow>()
  const pages = new Map<string, PageMetaRow>()
  for (const id of ids.folderIds) {
    const f = folder(id)
    if (f) folders.set(id, f)
  }
  for (const id of ids.pageIds) {
    const p = page(id)
    if (p) pages.set(id, p)
  }
  const kidsF = new Map<string, FolderRow[]>()
  const kidsP = new Map<string, PageMetaRow[]>()
  for (const f of folders.values()) if (f.parentId) kidsF.set(f.parentId, [...(kidsF.get(f.parentId) ?? []), f])
  for (const p of pages.values()) kidsP.set(p.folderId, [...(kidsP.get(p.folderId) ?? []), p])
  const depthOf = (id: string): number => {
    let d = 0
    const seen = new Set<string>()
    for (let cur = folders.get(id); cur?.parentId && !seen.has(cur.id); cur = folders.get(cur.parentId)) {
      seen.add(cur.id)
      d++
    }
    return d
  }
  /** The nearest tag of the folder and the folders above it. */
  const tagOf = (id: string): Tag => {
    const seen = new Set<string>()
    for (let cur = folders.get(id) ?? folder(id); cur && !seen.has(cur.id); cur = cur.parentId ? (folders.get(cur.parentId) ?? folder(cur.parentId)) : undefined) {
      if (cur.tag) return cur.tag
      seen.add(cur.id)
    }
    return ''
  }
  const pathOf = (folderId: string): string[] => {
    const out: string[] = []
    const seen = new Set<string>()
    for (let cur = folders.get(folderId); cur && cur.parentId && !seen.has(cur.id); cur = folders.get(cur.parentId)) {
      seen.add(cur.id)
      out.unshift(cur.name)
    }
    return out
  }
  return {
    homeId: ids.homeFolderId,
    workspaceId: ids.workspaceId,
    folders,
    pages,
    tagOf,
    children(folderId) {
      const depth = folderId === ids.homeFolderId ? 0 : depthOf(folderId)
      const inherited = tagOf(folderId)
      const fs = [...(kidsF.get(folderId) ?? [])].sort(byName).map(
        (f): TreeNode => ({ kind: 'folder', id: f.id, name: f.name, parentId: folderId, depth, tag: f.tag || inherited, row: f }),
      )
      const ps = [...(kidsP.get(folderId) ?? [])].sort(byName).map(
        (p): TreeNode => ({ kind: 'page', id: p.id, name: p.name, parentId: folderId, depth, tag: p.tag || inherited, row: p }),
      )
      return [...fs, ...ps]
    },
    templates() {
      const out: TemplateEntry[] = []
      for (const p of pages.values()) {
        if (!p.isTemplate || p.pending || p.failed) continue
        out.push({ id: p.id, name: p.name, folderId: p.folderId, path: pathOf(p.folderId) })
      }
      return out.sort((a, b) => comparePaths(a.path, b.path) || byName(a, b))
    },
    path: pathOf,
  }
}

/** The workspace's KB tree, kept up to date with every cached row. */
export function useKbTree(orgId: string, wsId: string | undefined) {
  const kb = useKb()
  const qc = useQueryClient()
  const tree = useQuery({ ...kb.treeQuery(orgId, wsId ?? ''), enabled: !!wsId })
  const v = useOrgCacheVersion(orgId)
  const model = useMemo(
    () =>
      // v changes with any cached row of the org, so the model is rebuilt.
      tree.data && v >= 0
        ? buildTree(
            tree.data,
            (id) => qc.getQueryData<FolderRow>(kbKeys.folder(orgId, id)),
            (id) => qc.getQueryData<PageMetaRow>(kbKeys.pageMeta(orgId, id)),
          )
        : undefined,
    [tree.data, v, orgId, qc],
  )
  return { query: tree, model }
}
