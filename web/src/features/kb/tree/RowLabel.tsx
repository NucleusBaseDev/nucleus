import type { ReactNode } from 'react'
import { ChevronDownIcon, ChevronRightIcon, FolderIcon, FolderOpenIcon, PageIcon } from '../../../ui/icons'
import { TagBadge } from '../TagBadge'
import { storedOf, type Row } from './visibleRows'
import styles from './RowLabel.module.css'

/** A row's chevron, icon, name (or, in `rename`, the field that changes it) and badges. The badges' ids name them in the row's description. */
export function RowLabel({ row: r, tagId, templateId, rename }: { row: Row; tagId: string | undefined; templateId: string | undefined; rename: ReactNode }) {
  return (
    <>
      <span className={styles.treeChevron} data-testid="tree-chevron" aria-hidden="true">
        {r.kind === 'folder' && (r.expanded ? <ChevronDownIcon size={12} /> : <ChevronRightIcon size={12} />)}
      </span>
      <span className={styles.treeIcon} data-testid="tree-icon" aria-hidden="true">
        {r.kind === 'page' ? <PageIcon size={15} /> : r.expanded ? <FolderOpenIcon size={15} /> : <FolderIcon size={15} />}
      </span>
      {rename || <span className={styles.treeName} data-tree-name="">{r.name}</span>}
      {templateId && (
        <span className={styles.templateBadge} id={templateId} data-testid="template-badge">
          Template
        </span>
      )}
      {r.tag && <TagBadge id={tagId!} tag={r.tag} inherited={!storedOf(r).tag} />}
    </>
  )
}
