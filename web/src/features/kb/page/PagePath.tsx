import type { PageMetaRow } from '../../../data/kb'
import type { TreeModel } from '../../../data/kbHooks'
import { ItemPath } from '../../../ui/ItemHeader'

/** Where the page is: its workspace, then the folders down to it. Home counts only when the page is right in it. `short`: only the folder it is in. */
export function PagePath({ workspace, meta, model, short = false }: { workspace: string; meta: PageMetaRow | undefined; model: TreeModel | undefined; short?: boolean }) {
  const folders = meta && model ? (meta.folderId === model.homeId ? ['Home'] : model.path(meta.folderId)) : []
  const steps = [workspace, ...folders]
  return <ItemPath steps={(short ? steps.slice(-1) : steps).map((name) => ({ name }))} testId="kb-path" />
}
