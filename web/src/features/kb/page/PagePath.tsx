import type { PageMetaRow } from '../../../data/kb'
import type { TreeModel } from '../../../data/kbHooks'
import styles from './PagePath.module.css'

/** Where the page is: its workspace, then the folders down to it. Home counts only when the page is right in it. */
export function PagePath({ workspace, meta, model }: { workspace: string; meta: PageMetaRow | undefined; model: TreeModel | undefined }) {
  const folders = meta && model ? (meta.folderId === model.homeId ? ['Home'] : model.path(meta.folderId)) : []
  return (
    <p className={styles.pagePath} data-testid="kb-path">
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
