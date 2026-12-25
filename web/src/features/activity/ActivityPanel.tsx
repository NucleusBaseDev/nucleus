import { Link } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { classes } from '../../ui/classes'
import { CloseIcon } from '../../ui/icons'
import { useIsPhone } from '../../ui/useIsPhone'
import { useKbContext } from '../../data/kbContext'
import { ActivityFeed } from './ActivityFeed'
import { useActivityPanel } from './panelState'
import sheetTitle from './sheetTitle.module.css'
import button from '../../ui/button.module.css'
import dialog from '../../ui/dialog.module.css'
import styles from './ActivityPanel.module.css'

/**
 * The Activity panel (FEN-49): the workspace feed over the current screen,
 * so the screen stays as it is. Non-modal beside the content on wide
 * screens; a full-height sheet on phones, closed when an entry navigates.
 * Esc closes it.
 */
export function ActivityPanel() {
  const { orgId, ws } = useKbContext()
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
          <div className={styles.panelHead}>
            <Dialog.Title className={`${sheetTitle.sheetTitle} ${styles.panelTitle}`}>Activity</Dialog.Title>
            <Link className={button.quietButton} to="/o/$orgId/w/$wsId/activity" params={{ orgId, wsId: ws.id }} onClick={() => setOpen(false)}>
              Open full page
            </Link>
            <Dialog.Close className={button.iconButton} aria-label="Close activity" data-testid="activity-panel-close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <ActivityFeed compact onNavigate={phone ? () => setOpen(false) : undefined} />
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
