import { Dialog } from 'radix-ui'
import { useId, useState, type ReactNode } from 'react'
import { Button, IconButton } from './Button'
import { CloseIcon } from './icons'
import dialog from './dialog.module.css'
import field from './field.module.css'

/** Asks before something is deleted or ended; with `typeToConfirm`, only once that name is typed. */
export function Confirm({
  title,
  testId,
  action,
  children,
  fields,
  unavailable,
  typeToConfirm,
  busy = false,
  busyLabel,
  error,
  returnFocus,
  onCancel,
  onConfirm,
}: {
  title: string
  testId: string
  action: string
  children: ReactNode
  /** What has to be said first, such as where the issues go, under the text. */
  fields?: ReactNode
  /** Why the action can't be pressed yet, such as a field that is empty. */
  unavailable?: string
  typeToConfirm?: string
  /** The action is on its way: a second press does nothing. */
  busy?: boolean
  /** What the action says meanwhile, such as "Deactivating…". */
  busyLabel?: string
  /** Why the action failed; the dialog stays open. */
  error?: string
  /** Puts focus back on what opened the dialog, which has no trigger of its own. */
  returnFocus?: () => void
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
        <Dialog.Content
          className={dialog.dialogBox}
          data-testid={testId}
          onCloseAutoFocus={(e) => {
            if (!returnFocus) return
            e.preventDefault()
            returnFocus()
          }}
        >
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>{title}</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <Dialog.Description className={dialog.dialogText}>{children}</Dialog.Description>
          {fields}
          {typeToConfirm && (
            <>
              <label className={field.fieldLabel} htmlFor={inputId}>
                Type {typeToConfirm} to confirm
              </label>
              <input id={inputId} className={field.fieldInput} value={typed} autoComplete="off" onChange={(e) => setTyped(e.target.value)} data-testid="confirm-name" />
            </>
          )}
          {error && <p className={field.fieldError} data-testid={`${testId}-error`}>{error}</p>}
          <div className={dialog.dialogActions}>
            <Dialog.Close asChild>
              <Button>
                Cancel
              </Button>
            </Dialog.Close>
            <Button kind="delete" busy={busy} busyLabel={busyLabel} unavailable={ready ? unavailable : `Type ${typeToConfirm} first.`} onClick={onConfirm} data-testid={`${testId}-confirm`}>
              {action}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
