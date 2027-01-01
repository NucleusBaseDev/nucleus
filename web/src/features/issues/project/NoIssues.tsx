import emptyState from '../../../ui/emptyState.module.css'
import styles from './ProjectView.module.css'

/** A project without issues: how to add the first one, with what this screen has for it. */
export function NoIssues({ canEdit, phone }: { canEdit: boolean; phone: boolean }) {
  return (
    <div className={styles.noIssues} data-testid="no-issues">
      <p className={emptyState.emptyTitle}>No issues yet</p>
      {canEdit && <p className={styles.noIssuesText}>Write the first one {phone ? 'with + below' : 'in the field above'}, or let an agent file it.</p>}
    </div>
  )
}
