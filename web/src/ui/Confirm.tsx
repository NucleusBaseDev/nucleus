import { Dialog } from 'radix-ui'
import { useId, useState, type ReactNode } from 'react'
import { CloseIcon } from './icons'
import button from './button.module.css'
import dialog from './dialog.module.css'
import field from './field.module.css'

/** Asks before something is deleted; with `typeToConfirm`, only once that name is typed. */
export function Confirm({
  title,
  testId,
  action,
  children,
  typeToConfirm,
  onCancel,
  onConfirm,
}: {
  title: string
  testId: string
  action: string
  children: ReactNode
  typeToConfirm?: string
  onCancel: () => void
  onConfirm: () => void
}) {
  const [typed, setTyped] = useState('')
  const inputId = useId()
  const ready = !typeToConfirm || typed.trim() === typeToConfirm
  return (
    <Dialog.Root open onOpenChange={(o) => !o && onCancel()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content className={dialog.dialogBox} data-testid={testId}>
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>{title}</Dialog.Title>
            <Dialog.Close className={button.iconButton} aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <Dialog.Description className={dialog.dialogText}>{children}</Dialog.Description>
          {typeToConfirm && (
            <>
              <label className={field.fieldLabel} htmlFor={inputId}>
                Type {typeToConfirm} to confirm
              </label>
              <input id={inputId} className={field.fieldInput} value={typed} autoComplete="off" onChange={(e) => setTyped(e.target.value)} data-testid="confirm-name" />
            </>
          )}
          <div className={dialog.dialogActions}>
            <Dialog.Close className={button.ghostButton} type="button">
              Cancel
            </Dialog.Close>
            <button type="button" className={button.dangerButton} aria-disabled={!ready || undefined} onClick={() => ready && onConfirm()} data-testid={`${testId}-confirm`}>
              {action}
            </button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
