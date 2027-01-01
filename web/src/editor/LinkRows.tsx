import { StatusIcon } from '../ui/StatusIcon'
import { PageIcon } from './icons'
import type { LinkIssue, LinkPage } from './links'
import styles from './linkList.module.css'

/** What a page's option shows: its icon, name and folder path. */
export function PageRow({ page }: { page: LinkPage }) {
  return (
    <>
      <PageIcon />
      <span className={styles.label}>{page.name}</span>
      <span className={styles.note}>{page.path}</span>
    </>
  )
}

/** What an issue's option shows: its status icon, key and title, and a note at the end. */
export function IssueRow({ issue, note }: { issue: LinkIssue; note: string }) {
  return (
    <>
      <StatusIcon category={issue.category} label={null} size={14} />
      <code className={styles.key}>{issue.key}</code>
      <span className={styles.label}>{issue.title}</span>
      <span className={styles.note}>{note}</span>
    </>
  )
}
