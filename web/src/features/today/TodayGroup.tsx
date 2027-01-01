import { useEffect, useRef, type ReactNode } from 'react'
import { useMoreToday } from '../../data/todayHooks'
import type { PagedGroup } from '../../data/today'
import { Button } from '../../ui/Button'
import { GroupHeader } from '../../ui/GroupHeader'
import rowList from '../../ui/rows.module.css'
import styles from './TodayGroup.module.css'

/** A group of Today: its header, which folds it, its rows, and the button for more of them. Without rows it isn't there. */
export function TodayGroup({ id, name, count, note, open, onToggle, rows, more }: {
  id: string
  name: string
  count: string | number
  note?: ReactNode
  open: boolean
  onToggle: (open: boolean) => void
  rows: ReactNode[]
  /** Below the rows. */
  more?: ReactNode
}) {
  if (!rows.length) return null
  return (
    <section className={styles.group} aria-label={name} data-issue-group={id} data-testid="today-group">
      <GroupHeader name={name} count={count} note={note} open={open} onToggle={onToggle} />
      {open && <ul className={rowList.rows}>{rows}</ul>}
      {open && more}
    </section>
  )
}

/**
 * Reads the next page of a group while there is one; `shown` is how many rows it
 * has. The focus goes on from the button to the first new row, also after the
 * last page, when the button is gone: so this stays as long as the group.
 */
export function ShowMore({ group, name, workspaceId, shown, hasMore }: { group: PagedGroup; name: string; workspaceId: string; shown: number; hasMore: boolean }) {
  const more = useMoreToday(workspaceId, group)
  const place = useRef<HTMLDivElement>(null)
  const asked = useRef<number | null>(null)
  useEffect(() => {
    const from = asked.current
    if (from === null || shown <= from) return
    asked.current = null
    const at = document.activeElement
    if (at !== document.body && !place.current?.contains(at)) return
    place.current?.closest('section')?.querySelectorAll('[data-today-item]')[from]?.querySelector<HTMLElement>('[data-issue-opener]')?.focus({ preventScroll: true })
  }, [shown])
  return (
    <div ref={place}>
      {hasMore && (
        <p className={styles.more}>
          <Button
            kind="quiet"
            size="small"
            busy={more.isPending}
            busyLabel="Loading…"
            aria-label={`Show more in ${name}`}
            onClick={() => {
              asked.current = shown
              more.mutate()
            }}
          >
            Show more
          </Button>
          {more.isError && <span role="alert">Couldn’t load more. Try again.</span>}
        </p>
      )}
    </div>
  )
}
