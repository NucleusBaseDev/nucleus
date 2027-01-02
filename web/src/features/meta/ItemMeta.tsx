import type { ReactNode } from 'react'
import { useSession } from '../../data/queries'
import { DateText } from '../../ui/DateText'
import styles from './ItemMeta.module.css'

/** A row of a page or issue, as far as the meta line needs it. */
type Stamped = { createdBy?: string; createdAt?: string; updatedAt?: string; pending?: boolean; failed?: string }

/** When it happened, after its label; nothing for a missing time. */
function stamp(label: string, iso: string | undefined): ReactNode {
  if (!iso || Number.isNaN(Date.parse(iso))) return undefined
  return <>{label} <DateText at={iso} afterWord tabStop /></>
}

const counted = (n: number | undefined, one: string) => (n ? `${n} ${one}${n === 1 ? '' : 's'}` : undefined)

/**
 * "Created {when} · {author} · Updated {when}" under a title, then an issue's
 * "3 sub-issues · 1 linked page"
 * (EXPERIENCE Item meta line). "Updated" is the server's last change, so it
 * moves when a save is confirmed. What the server has not confirmed is left
 * out: all of it for an item whose create is still waiting or was refused.
 */
export function ItemMeta({ row, counts = {}, testId }: {
  row: Stamped | undefined
  /** How many sub-issues and linked pages an issue has; zero doesn't show (FEN-268). */
  counts?: { subIssues?: number; pages?: number }
  testId: string
}) {
  const user = useSession().data?.user
  if (!row || row.pending || row.failed) return null
  const author = row.createdBy ? (user && row.createdBy === user.id ? `@${user.username}` : 'someone') : undefined
  const parts = [
    { key: 'created', node: stamp('Created', row.createdAt) },
    { key: 'author', node: author },
    { key: 'updated', node: stamp('Updated', row.updatedAt) },
    { key: 'sub-issues', node: counted(counts.subIssues, 'sub-issue') },
    { key: 'pages', node: counted(counts.pages, 'linked page') },
  ].filter((p) => p.node)
  if (!parts.length) return null
  return (
    <p className={styles.itemMeta} data-testid={testId}>
      {parts.map((p, i) => (
        <span key={p.key}>
          {p.node}
          {i < parts.length - 1 && ' · '}
        </span>
      ))}
    </p>
  )
}
