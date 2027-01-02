import { Dialog } from 'radix-ui'
import type { ReactNode } from 'react'
import dialog from './dialog.module.css'
import srOnly from './srOnly.module.css'
import styles from './BottomSheet.module.css'

/** The phone's sheet from the foot of the screen, over everything else (DESIGN, Bottom sheet). Esc or a tap beside it closes it. */
export function BottomSheet({ title, testId, onClose, returnFocus, children }: {
  /** Its name for a screen reader; what it shows says it, too. */
  title: string
  testId?: string
  onClose: () => void
  /** Puts the focus back once it has closed. */
  returnFocus: () => void
  children: ReactNode
}) {
  return (
    <Dialog.Root open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className={`${dialog.scrim} ${styles.scrim}`} />
        <Dialog.Content
          className={styles.sheet}
          aria-describedby={undefined}
          data-testid={testId}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            returnFocus()
          }}
        >
          <span className={styles.grab} aria-hidden="true" />
          <Dialog.Title className={srOnly.srOnly}>{title}</Dialog.Title>
          {children}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
