import { Dialog } from 'radix-ui'
import { useRef } from 'react'
import { IconButton } from './Button'
import { classes } from './classes'
import { closeCopyByHand, useRefusedCopy } from './copyForAgent'
import { CloseIcon } from './icons'
import dialog from './dialog.module.css'
import field from './field.module.css'
import styles from './CopyByHand.module.css'

/** The line for an agent that the browser refused to copy, selected and ready to copy by hand. The frame has one (ui/AppFrame.tsx). */
export function CopyByHand() {
  const line = useRefusedCopy()
  const text = useRef<HTMLTextAreaElement>(null)
  const before = useRef<Element | null>(null)
  return (
    <Dialog.Root open={line !== null} onOpenChange={(open) => !open && closeCopyByHand()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content
          className={dialog.dialogBox}
          data-testid="copy-by-hand"
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            before.current = document.activeElement
            text.current?.focus()
            text.current?.select()
          }}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            if (before.current instanceof HTMLElement) before.current.focus()
          }}
        >
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>Copy for agent</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <Dialog.Description className={dialog.dialogText}>Your browser didn’t allow copying. Copy this line yourself.</Dialog.Description>
          <textarea ref={text} className={classes(field.fieldInput, styles.line)} aria-label="Line for your agent" rows={4} readOnly value={line ?? ''} />
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
