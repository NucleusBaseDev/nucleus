import type { PageMetaRow } from '../../../data/kb'
import type { TreeModel } from '../../../data/kbHooks'
import type { Doc } from '../../../editor/schema/model'
import { VersionPreview, type Versioning } from '../../history'

/** The chosen version of the page against its current state, with the folder in both read as its path. */
export function PageVersionPreview({ orgId, pageId, meta, content, model, v }: {
  orgId: string
  pageId: string
  meta: PageMetaRow | undefined
  content: Doc
  model: TreeModel | undefined
  v: Versioning
}) {
  // By path, so folders of the same name read apart; undefined for one that is gone.
  const folderName = (id: string) => (!model ? '…' : id === model.homeId ? 'Home' : model.folders.has(id) ? model.path(id).join(' / ') : undefined)
  return (
    <VersionPreview
      orgId={orgId}
      kind="page"
      itemId={pageId}
      v={v}
      current={{ name: meta?.name ?? '', tree: content, attributes: { name: meta?.name ?? '', folderId: meta?.folderId } }}
      names={{ folder: folderName }}
    />
  )
}
