import { Dialog } from 'radix-ui'
import { useId, useState, type ReactNode } from 'react'
import { CloseIcon } from './icons'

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
        <Dialog.Overlay className="sheet-scrim" />
        <Dialog.Content className="dialog" data-testid={testId}>
          <div className="dialog-head">
            <Dialog.Title className="dialog-title">{title}</Dialog.Title>
            <Dialog.Close className="icon-btn" aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <Dialog.Description className="dialog-text">{children}</Dialog.Description>
          {typeToConfirm && (
            <>
              <label className="field-label" htmlFor={inputId}>
                Type {typeToConfirm} to confirm
              </label>
              <input id={inputId} className="field-input" value={typed} autoComplete="off" onChange={(e) => setTyped(e.target.value)} data-testid="confirm-name" />
            </>
          )}
          <div className="dialog-actions">
            <Dialog.Close className="btn-ghost" type="button">
              Cancel
            </Dialog.Close>
            <button type="button" className="btn-danger" aria-disabled={!ready || undefined} onClick={() => ready && onConfirm()} data-testid={`${testId}-confirm`}>
              {action}
            </button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
