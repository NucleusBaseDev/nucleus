import type { PageMetaRow } from '../../../data/kb'
import type { TreeModel } from '../../../data/kbHooks'

/** Where the page is: its workspace, then the folders down to it. Home counts only when the page is right in it. */
export function PagePath({ workspace, meta, model }: { workspace: string; meta: PageMetaRow | undefined; model: TreeModel | undefined }) {
  const folders = meta && model ? (meta.folderId === model.homeId ? ['Home'] : model.path(meta.folderId)) : []
  return (
    <p className="kb-path" data-testid="kb-path">
      <span>{workspace}</span>
      {folders.map((n, i) => (
        <span key={i}>
          <span aria-hidden="true"> / </span>
          {n}
        </span>
      ))}
    </p>
  )
}
