import { Dialog } from 'radix-ui'
import { useRef, type ReactNode } from 'react'
import { IconButton } from './Button'
import { ChevronRightIcon, CloseIcon } from './icons'
import { useKeyboardView } from './keyboardView'
import dialog from './dialog.module.css'
import srOnly from './srOnly.module.css'
import styles from './BottomSheet.module.css'

/** The phone's sheet from the foot of the screen, over everything else (DESIGN, Bottom sheet). Esc or a tap beside it closes it. */
export function BottomSheet({ title, titled = false, testId, onOpened, onClose, returnFocus, children }: {
  /** Its name for a screen reader; what it shows says it, too. */
  title: string
  /** Shows the title with Close beside it, and opens with the focus there: for a sheet with a text field, which would bring up the keyboard. */
  titled?: boolean
  testId?: string
  /** Runs once it has opened and has the focus. */
  onOpened?: () => void
  onClose: () => void
  /** Puts the focus back once it has closed. */
  returnFocus: () => void
  children: ReactNode
}) {
  const heading = useRef<HTMLHeadingElement>(null)
  // It stands on the on-screen keyboard.
  const keyboard = useKeyboardView()
  return (
    <Dialog.Root open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className={`${dialog.scrim} ${styles.scrim}`} />
        <Dialog.Content
          className={styles.sheet}
          aria-describedby={undefined}
          data-testid={testId}
          style={keyboard && { bottom: keyboard.below, maxHeight: keyboard.height }}
          onOpenAutoFocus={(e) => {
            if (titled) {
              e.preventDefault()
              heading.current?.focus()
            }
            onOpened?.()
          }}
          // Escape that only ends an IME composition leaves the sheet open, and so does one that clears a field.
          onEscapeKeyDown={(e) => {
            if (e.isComposing || (e.target instanceof HTMLInputElement && e.target.type === 'search' && e.target.value)) e.preventDefault()
          }}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            returnFocus()
          }}
        >
          <span className={styles.grab} aria-hidden="true" />
          {titled ? (
            <div className={dialog.dialogHead}>
              <Dialog.Title className={dialog.dialogTitle} ref={heading} tabIndex={-1}>{title}</Dialog.Title>
              <Dialog.Close asChild>
                <IconButton aria-label="Close">
                  <CloseIcon size={18} />
                </IconButton>
              </Dialog.Close>
            </div>
          ) : (
            <Dialog.Title className={srOnly.srOnly}>{title}</Dialog.Title>
          )}
          {children}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

/** A row of a sheet that opens something: its icon, its name, and quieter under it where that is. */
export function SheetRow({ icon, name, detail, onClick, testId }: { icon: ReactNode; name: string; detail?: string; onClick: () => void; testId?: string }) {
  return (
    <button type="button" className={styles.row} data-focus-ring="inset" onClick={onClick} data-testid={testId}>
      {icon}
      <span className={styles.rowWords}>
        <span className={styles.rowName}>{name}</span>
        {/* The space parts the two in the button's name. */}
        {detail && <span className={styles.rowDetail}>{' '}{detail}</span>}
      </span>
      <ChevronRightIcon size={16} />
    </button>
  )
}
