import { classes } from './classes'
import styles from './IssueKey.module.css'

/** An issue's key in a list, a card or a result. Until the server gives it one: its project's prefix, said as "saving". */
export function IssueKey({ issueKey, prefix, className, testId }: { issueKey?: string | null; prefix?: string; className?: string; testId?: string }) {
  return (
    <span className={classes(styles.key, !issueKey && styles.pending, className)} data-testid={testId} aria-label={issueKey ? undefined : 'saving'}>
      {issueKey || `${prefix}-…`}
    </span>
  )
}
