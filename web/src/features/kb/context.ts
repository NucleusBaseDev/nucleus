import { useNavigate } from '@tanstack/react-router'
import { createContext, useContext } from 'react'
import type { OrgDetail, Workspace } from '../../data/client'
import { useKb } from '../../data/kbHooks'
import type { TreeModel } from '../../data/kbHooks'
import { announce } from '../../ui/announce'
import { expand, requestTitleFocus, uniqueName, updateTreeUi } from './treeUi'

/** The organization and workspace the KB screens show. */
export type KbCtx = { orgId: string; org: OrgDetail; ws: Workspace }

export const KbContext = createContext<KbCtx | null>(null)

export function useKbContext(): KbCtx {
  const c = useContext(KbContext)
  if (!c) throw new Error('KB screens render inside KbLayout')
  return c
}

/** Create, move and name actions shared by the rail, the tree and the empty state. */
export function useKbActions(model: TreeModel | undefined) {
  const { orgId } = useKbContext()
  const kb = useKb()
  const navigate = useNavigate()
  const siblings = (folderId: string, kind: 'folder' | 'page') =>
    (model?.children(folderId) ?? []).filter((n) => n.kind === kind).map((n) => n.name)
  const folderName = (id: string) => (id === model?.homeId ? 'Home' : (model?.folders.get(id)?.name ?? 'folder'))

  return {
    newPage(folderId: string) {
      const name = uniqueName('Untitled', siblings(folderId, 'page'))
      const id = kb.createPage(orgId, folderId, name, { autoName: true })
      if (folderId !== model?.homeId) expand(orgId, folderId)
      updateTreeUi(orgId, () => ({ focus: id }))
      requestTitleFocus(id)
      void navigate({ to: '/o/$orgId/page/$pageId', params: { orgId, pageId: id } })
      return id
    },
    newFolder(parentId: string) {
      const name = uniqueName('New folder', siblings(parentId, 'folder'))
      const id = kb.createFolder(orgId, parentId, name, { autoName: true })
      if (parentId !== model?.homeId) expand(orgId, parentId)
      updateTreeUi(orgId, () => ({ renaming: id, focus: id, collapsed: false }))
      return id
    },
    move(kind: 'folder' | 'page', id: string, name: string, folderId: string) {
      if (kind === 'folder') kb.moveFolder(orgId, id, folderId)
      else kb.movePage(orgId, id, folderId)
      announce(`Moved ${name} to ${folderName(folderId)}`)
    },
    folderName,
  }
}
