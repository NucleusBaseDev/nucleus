import { Tooltip } from 'radix-ui'
import { useEffect, useRef } from 'react'
import { useRuns } from '../../data/changeRuns'
import type { ActivityEntryJSON } from '../../data/client'
import { useKbContext } from '../../data/kbContext'
import { Button } from '../../ui/Button'
import { DateText } from '../../ui/DateText'
import { localToday } from '../../ui/dates'
import { KeepPlace } from '../../ui/KeepPlace'
import { ActivityRow } from './ActivityRow'
import type { Feed } from './useFeed'
import listScreen from '../../ui/listScreen.module.css'
import styles from './ActivityFeed.module.css'

type Run = { key: string; entries: ActivityEntryJSON[] }

/** The runs by the day of their last change, newest first. */
function byDay(runs: Run[]) {
  const days: { day: string; runs: Run[] }[] = []
  for (const run of runs) {
    const day = localToday(new Date(run.entries[0].updatedAt))
    const at = days.at(-1)
    if (at && at.day === day) at.runs.push(run)
    else days.push({ day, runs: [run] })
  }
  return days
}

/**
 * The workspace activity feed (FR-70; DESIGN Activity): newest first under its
 * days, more on scroll. What one person or agent does to one item in a row is
 * one line (FEN-306). Each opens its item; an entry that wrote a version offers
 * Revert, which opens the item's History on that version.
 */
export function ActivityFeed({ feed: { query, entries }, filtered, onNavigate }: { feed: Feed; filtered: boolean; onNavigate?: () => void }) {
  const { orgId } = useKbContext()
  const runs = useRuns(entries)
  return (
    <>
      {query.isPending && <p className={styles.note}>Loading…</p>}
      {query.isError && <p className={styles.note}>Activity could not be loaded.</p>}
      {query.data && entries.length === 0 && (
        <p className={styles.note} data-testid="activity-empty">
          {filtered ? 'Nothing matches these filters.' : 'Nothing has changed here yet.'}
        </p>
      )}
      <Tooltip.Provider delayDuration={300}>
        <KeepPlace rows={entries.map((e) => `${e.id} ${e.updatedAt}`).join()}>
          {byDay(runs).map(({ day, runs: ofDay }) => (
            <section key={day} className={styles.day} aria-labelledby={`activity-${day}`}>
              <h2 className={styles.dayName} id={`activity-${day}`}><DateText date={day} /></h2>
              <ol className={listScreen.entryList} aria-labelledby={`activity-${day}`}>
                {ofDay.map(({ key, entries: inRun }) => <ActivityRow key={key} entries={inRun} orgId={orgId} onNavigate={onNavigate} />)}
              </ol>
            </section>
          ))}
        </KeepPlace>
      </Tooltip.Provider>
      <MoreOnScroll q={query} />
    </>
  )
}

/** Loads the next page when the end of the list scrolls into view; a button does the same. */
function MoreOnScroll({ q }: { q: Feed['query'] }) {
  const end = useRef<HTMLDivElement>(null)
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = q
  useEffect(() => {
    const el = end.current
    if (!el || !hasNextPage || typeof IntersectionObserver === 'undefined') return
    const o = new IntersectionObserver((seen) => {
      if (seen.some((s) => s.isIntersecting) && !isFetchingNextPage) void fetchNextPage()
    })
    o.observe(el)
    return () => o.disconnect()
  }, [hasNextPage, isFetchingNextPage, fetchNextPage])
  if (!hasNextPage) return null
  return (
    <div ref={end} className={styles.moreEntries}>
      <Button kind="quiet" size="small" busy={isFetchingNextPage} busyLabel="Loading…" onClick={() => void fetchNextPage()}>
        Show older
      </Button>
    </div>
  )
}
