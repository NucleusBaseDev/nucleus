import { Link } from '@tanstack/react-router'
import { useId, useState, type ReactNode } from 'react'
import { actorName } from '../../data/activity'
import { changeLines, feedWords, sentence } from '../../data/changeWords'
import type { ActivityEntryJSON } from '../../data/client'
import { IconButton } from '../../ui/Button'
import { ChangeLines } from '../../ui/ChangeLines'
import { DateText } from '../../ui/DateText'
import { localToday } from '../../ui/dates'
import { ChevronDownIcon, SparkIcon } from '../../ui/icons'
import { useAddButton } from '../../ui/useAddButton'
import { Revert } from './Revert'
import srOnly from '../../ui/srOnly.module.css'
import styles from './ActivityRow.module.css'

type Place = { orgId: string; onNavigate?: () => void }

/** What one person or agent did to one item in a row, as one line that opens to each change (FEN-306). `entries`: newest first. */
export function ActivityRow({ entries, ...place }: Place & { entries: ActivityEntryJSON[] }) {
  const id = useId()
  const [open, setOpen] = useState(false)
  // A change that joins the first one moves its Revert into the opened lines: the button that opens them gets the focus.
  const { props: keepsFocus } = useAddButton<HTMLLIElement>(entries.length === 1)
  const last = entries[0]
  const oldestFirst = entries.toReversed()
  const said = feedWords(oldestFirst)
  const lines = oldestFirst.flatMap((e) => changeLines(e, true).map((line, i) => ({ e, line, first: i === 0 })))
  // One change opens too where its line had to shorten it.
  const opens = lines.length > 1 || sentence(lines[0].line) !== sentence(said)
  return (
    <li {...keepsFocus} className={styles.row} data-keeps-place="" data-testid="activity-row" data-action={last.action}>
      <span className={styles.who} aria-hidden="true">
        {last.actorKind === 'agent' ? <SparkIcon size={14} /> : [...actorName(last).trim()][0]?.toUpperCase() ?? '?'}
      </span>
      <span className={styles.words}>
        <b>{last.actorLabel}</b> {said.verb} {said.prep} <Item e={last} {...place} /> {said.rest}
      </span>
      {opens && (
        <IconButton size="small" className={styles.action} aria-expanded={open} aria-controls={open ? id : undefined} aria-label={lines.length > 1 ? `Show ${lines.length} changes` : 'Show in full'} onClick={() => setOpen(!open)} data-testid="activity-show">
          <ChevronDownIcon size={14} />
        </IconButton>
      )}
      {entries.length === 1 && <Revert e={last} {...place} className={styles.action} noteClassName={styles.note} />}
      <DateText at={last.updatedAt} clock className={styles.time} />
      {opens && open && (
        <ChangeLines
          id={id}
          className={styles.lines}
          lines={lines.map(({ e, line, first }, i) => ({
            key: `${e.id}.${i}`,
            words: sentence(line),
            end: (
              <>
                {entries.length > 1 && first && <Revert e={e} {...place} className={styles.lineAction} noteClassName={styles.lineNote} />}
                <DateText at={e.updatedAt} clock={localToday(new Date(e.updatedAt)) === localToday(new Date(last.updatedAt))} />
              </>
            ),
          }))}
        />
      )}
    </li>
  )
}

/** The item, which opens when it isn't in the trash. An issue is its key; its title is in the tooltip and for a screen reader. */
function Item({ e, orgId, onNavigate }: Place & { e: ActivityEntryJSON }) {
  const key = e.itemKind === 'issue' ? e.itemKey : undefined
  const name: ReactNode = key ? <><span className={styles.key}>{key}</span><span className={srOnly.srOnly}>, {e.itemName}</span></> : e.itemName
  const look = { className: styles.item, title: key ? e.itemName : undefined, onClick: onNavigate, 'data-date-of-row': '', 'data-testid': 'activity-open' }
  if (e.itemLive && e.itemKind === 'page') return <Link {...look} to="/o/$orgId/page/$pageId" params={{ orgId, pageId: e.itemId }}>{name}</Link>
  if (e.itemLive && e.itemKind === 'project' && e.itemKey) return <Link {...look} to="/o/$orgId/p/$projectKey" params={{ orgId, projectKey: e.itemKey }}>{name}</Link>
  if (e.itemLive && key) return <Link {...look} to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: key }}>{name}</Link>
  return <span className={styles.item} data-gone={!e.itemLive || undefined} title={e.itemLive ? undefined : 'In the trash'}>{name}</span>
}
