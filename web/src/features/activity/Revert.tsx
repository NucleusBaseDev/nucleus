import { Link } from '@tanstack/react-router'
import { Tooltip } from 'radix-ui'
import { useRef, useState, type FocusEvent } from 'react'
import type { ActivityEntryJSON } from '../../data/client'
import { iconButtonLook } from '../../ui/buttonLook'
import { classes } from '../../ui/classes'
import { RevertIcon } from '../../ui/icons'
import styles from './Revert.module.css'

/**
 * Opens the item's History on the version before this entry, from where the
 * entry can be undone. An expired version is a note instead.
 */
export function Revert({ e, orgId, onNavigate, className, noteClassName }: {
  e: ActivityEntryJSON
  orgId: string
  onNavigate?: () => void
  /** Their places in the row. */
  className: string
  noteClassName: string
}) {
  const [tip, setTip] = useState(false)
  // Focusing a Revert that is out of view scrolls it into view, and Radix
  // closes a tooltip whose trigger scrolls: keep it through that scroll, whose
  // event comes before the next frames (FEN-218). Escape still closes it.
  const focusing = useRef<HTMLElement | null>(null)
  const onFocus = (ev: FocusEvent<HTMLElement>) => {
    const el = ev.currentTarget
    focusing.current = el
    requestAnimationFrame(() => requestAnimationFrame(() => {
      if (focusing.current === el) focusing.current = null
    }))
  }
  const onTip = (open: boolean) => {
    if (!open && focusing.current && focusing.current === document.activeElement) return
    setTip(open)
  }
  if (!e.versionId || (e.itemKind !== 'page' && e.itemKind !== 'issue')) return null
  if (e.versionExpired) {
    return (
      <span className={noteClassName} data-testid="activity-revert-expired">
        Revert unavailable: this version is past the retention period
      </span>
    )
  }
  if (!e.canRevert || !e.revertVersionId) return null
  // The version before the entry's: restoring it undoes the entry.
  const search = { version: e.revertVersionId }
  return (
    <Tooltip.Root open={tip} onOpenChange={onTip}>
      <Tooltip.Trigger asChild onFocus={onFocus}>
        {e.itemKind === 'page' ? (
          <Link className={classes(iconButtonLook('small'), className)} aria-label="Revert…" to="/o/$orgId/page/$pageId" params={{ orgId, pageId: e.itemId }} search={search} onClick={onNavigate} data-testid="activity-revert">
            <RevertIcon />
          </Link>
        ) : (
          <Link className={classes(iconButtonLook('small'), className)} aria-label="Revert…" to="/o/$orgId/issue/$issueKey" params={{ orgId, issueKey: e.itemKey ?? '' }} search={search} onClick={onNavigate} data-testid="activity-revert">
            <RevertIcon />
          </Link>
        )}
      </Tooltip.Trigger>
      <Tooltip.Portal>
        <Tooltip.Content className={styles.revertTip} side="bottom" align="end" sideOffset={6} onEscapeKeyDown={() => (focusing.current = null)} data-testid="activity-revert-tooltip">
          Revert…
        </Tooltip.Content>
      </Tooltip.Portal>
    </Tooltip.Root>
  )
}
