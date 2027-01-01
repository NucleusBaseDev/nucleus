import { Dialog } from 'radix-ui'
import { useRef, type ComponentProps } from 'react'
import type { ProjectRow } from '../../../data/issues'
import { IconButton } from '../../../ui/Button'
import { CloseIcon } from '../../../ui/icons'
import { QuickAdd } from './QuickAdd'
import dialog from '../../../ui/dialog.module.css'
import styles from './QuickAddSheet.module.css'

/**
 * The phone's new-issue field (FEN-259), which the + button opens over the
 * list or board, and a column's + for that column. It stays for the next issue until closed; focus then goes
 * back to where it was, else to the + button.
 */
export function QuickAddSheet({ project, draft, place, onAdded, onClose }: { project: ProjectRow; onClose: () => void } & Pick<ComponentProps<typeof QuickAdd>, 'draft' | 'place' | 'onAdded'>) {
  const input = useRef<HTMLInputElement>(null)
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
            const from = opener.current
            const back = from instanceof HTMLElement && from !== document.body && from.isConnected ? from : document.querySelector<HTMLElement>('[data-floating-action]')
            back?.focus()
          }}
        >
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>New issue {place ? place.words : `in ${project.name}`}</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={18} />
              </IconButton>
            </Dialog.Close>
          </div>
          <QuickAdd ref={input} project={project} draft={draft} place={place} onAdded={onAdded} />
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
