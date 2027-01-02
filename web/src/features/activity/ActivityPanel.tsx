import { Link } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useState } from 'react'
import { IconButton } from '../../ui/Button'
import { buttonLook } from '../../ui/buttonLook'
import { classes } from '../../ui/classes'
import { CloseIcon } from '../../ui/icons'
import { useIsPhone } from '../../ui/useIsPhone'
import { useKbContext } from '../../data/kbContext'
import { ActivityFeed } from './ActivityFeed'
import { ActivityFilters } from './ActivityFilters'
import type { ActivityChoice } from './filters'
import { useActivityPanel } from './panelState'
import { useFeed } from './useFeed'
import sheetTitle from './sheetTitle.module.css'
import dialog from '../../ui/dialog.module.css'
import styles from './ActivityPanel.module.css'

/**
 * The Activity panel (FEN-49): the workspace feed over the current screen,
 * so the screen stays as it is. Non-modal beside the content on wide
 * screens; a full-height sheet on phones, closed when an entry navigates.
 * Esc closes it.
 */
export function ActivityPanel() {
  const [open, setOpen] = useActivityPanel()
  const phone = useIsPhone()
  return (
    <Dialog.Root open={open} onOpenChange={setOpen} modal={phone}>
      <Dialog.Portal>
        {phone && <Dialog.Overlay className={`${dialog.scrim} ${styles.panelScrim}`} />}
        <Dialog.Content
          className={classes(styles.activityPanel, phone && styles.panelPhone)}
          aria-describedby={undefined}
          data-testid="activity-panel"
          // Wide screens: clicking the page behind keeps the panel open.
          onInteractOutside={(e) => {
            if (!phone) e.preventDefault()
          }}
        >
          <PanelFeed phone={phone} onClose={() => setOpen(false)} />
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

/** What the open panel holds. Its filters are its own, for the address is the screen's; "Open full page" takes them along. */
function PanelFeed({ phone, onClose }: { phone: boolean; onClose: () => void }) {
  const { orgId, ws } = useKbContext()
  const [choice, setChoice] = useState<ActivityChoice>({})
  const feed = useFeed(choice)
  return (
    <>
      <div className={styles.panelHead}>
        <Dialog.Title className={`${sheetTitle.sheetTitle} ${styles.panelTitle}`}>Activity</Dialog.Title>
        <Link className={buttonLook('quiet', 'small')} to="/o/$orgId/w/$wsId/activity" params={{ orgId, wsId: ws.id }} search={choice} onClick={onClose}>
          Open full page
        </Link>
        <Dialog.Close asChild>
          <IconButton aria-label="Close activity" data-testid="activity-panel-close">
            <CloseIcon size={16} />
          </IconButton>
        </Dialog.Close>
      </div>
      <div className={styles.panelFilters}>
        <ActivityFilters choice={choice} onChoice={setChoice} entries={feed.entries} />
      </div>
      <ActivityFeed feed={feed} filtered={Object.keys(choice).length > 0} onNavigate={phone ? onClose : undefined} />
    </>
  )
}
