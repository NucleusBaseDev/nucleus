import { Dialog } from 'radix-ui'
import { useRef, type ComponentProps, type ReactNode, type RefObject } from 'react'
import type { ProjectRow } from '../../../data/issues'
import { IconButton } from '../../../ui/Button'
import { contentBox } from '../../../ui/contentBox'
import { focusMovedOn } from '../../../ui/focus'
import { CloseIcon } from '../../../ui/icons'
import { QuickAdd } from './QuickAdd'
import dialog from '../../../ui/dialog.module.css'
import styles from './QuickAddSheet.module.css'

/**
 * The phone's new-issue field (FEN-259), which + in the tab bar opens, and on a
 * board a column's + for that column. It stays for the next issue until closed;
 * focus then goes back to where it was.
 */
export function QuickAddSheet({ project, draft, place, onAdded, onClose, input: given, picker, returnFocus }: {
  project: ProjectRow
  onClose: () => void
  /** Given the field, for a picker that hands the focus back to it. */
  input?: RefObject<HTMLInputElement | null>
  /** The project to change, over the field; without it the title names the project. */
  picker?: ReactNode
  /** Puts the focus back, where what opened the sheet is gone by then. */
  returnFocus?: () => void
} & Pick<ComponentProps<typeof QuickAdd>, 'draft' | 'place' | 'onAdded'>) {
  const own = useRef<HTMLInputElement>(null)
  const input = given ?? own
  const opener = useRef<Element | null>(null)
  return (
    <Dialog.Root open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content
          className={styles.sheet}
          aria-describedby={undefined}
          data-testid="quick-add-sheet"
          // Escape that only ends an IME composition leaves the sheet open.
          onEscapeKeyDown={(e) => e.isComposing && e.preventDefault()}
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            opener.current = document.activeElement
            input.current?.focus()
          }}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            // A screen that got wider has the field itself, and the focus is there.
            if (focusMovedOn(e)) return
            if (returnFocus) return returnFocus()
            const from = opener.current
            const back = from instanceof HTMLElement && from !== document.body && from.isConnected ? from : contentBox()
            back?.focus()
          }}
        >
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>New issue {!picker && (place ? place.words : `in ${project.name}`)}</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={18} />
              </IconButton>
            </Dialog.Close>
          </div>
          {picker && <div className={styles.picker}>{picker}</div>}
          <QuickAdd ref={input} project={project} draft={draft} place={place} onAdded={onAdded} />
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
