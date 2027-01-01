import { useNavigate } from '@tanstack/react-router'
import { useKbContext } from '../../data/kbContext'
import { useKb } from '../../data/kbHooks'
import type { TemplateEntry, TreeModel } from '../../data/kbHooks'
import { announce } from '../../ui/announce'
import { useOfferUndo } from '../undo'
import { expand, requestTitleFocus, uniqueName, updateTreeUi } from './treeUi'

/** Create, move and name actions shared by the rail, the tree and the empty state. */
export function useKbActions(model: TreeModel | undefined) {
  const { orgId } = useKbContext()
  const kb = useKb()
  const offerUndo = useOfferUndo()
  const navigate = useNavigate()
  const siblings = (folderId: string, kind: 'folder' | 'page') =>
    (model?.children(folderId) ?? []).filter((n) => n.kind === kind).map((n) => n.name)
  const folderName = (id: string) => (id === model?.homeId ? 'Home' : (model?.folders.get(id)?.name ?? 'folder'))

  const opened = (folderId: string, id: string) => {
    if (folderId !== model?.homeId) expand(orgId, folderId)
    updateTreeUi(orgId, () => ({ focus: id }))
    void navigate({ to: '/o/$orgId/page/$pageId', params: { orgId, pageId: id } })
  }

  return {
    newPage(folderId: string) {
      const name = uniqueName('Untitled', siblings(folderId, 'page'))
      const id = kb.createPage(orgId, folderId, name, { autoName: true })
      requestTitleFocus(id)
      opened(folderId, id)
      return id
    },
    /** A page copying a template (FR-36), named after it; the next free name when that one is taken. */
    newPageFrom(folderId: string, template: TemplateEntry) {
      const name = uniqueName(template.name, siblings(folderId, 'page'))
      const id = kb.createPage(orgId, folderId, name, { autoName: true, templateId: template.id })
      opened(folderId, id)
      announce(`Created ${name} from the ${template.name} template`)
      return id
    },
    /** The workspace's templates; when there are any, "New page" offers them. */
    templates: () => model?.templates() ?? [],
    newFolder(parentId: string) {
      const name = uniqueName('New folder', siblings(parentId, 'folder'))
      const id = kb.createFolder(orgId, parentId, name, { autoName: true })
      if (parentId !== model?.homeId) expand(orgId, parentId)
      updateTreeUi(orgId, () => ({ renaming: id, focus: id, collapsed: false }))
      return id
    },
    move(kind: 'folder' | 'page', id: string, name: string, folderId: string) {
      const from = kind === 'folder' ? model?.folders.get(id)?.parentId : kb.pageMeta(orgId, id)?.folderId
      offerUndo(() => {
        if (kind === 'folder') kb.moveFolder(orgId, id, folderId)
        else kb.movePage(orgId, id, folderId)
      }, {
        text: `${name} moved to ${folderName(folderId)}`,
        onUndone: () => {
          if (from && from !== model?.homeId) expand(orgId, from)
          updateTreeUi(orgId, () => ({ focus: id }))
        },
        find: () => document.querySelector<HTMLElement>(`[data-tree-row][data-id="${CSS.escape(id)}"]`),
      })
    },
    folderName,
  }
}
