import { Dialog } from 'radix-ui'
import { useId, useRef, useState, type FormEvent } from 'react'
import { MAX_PURPOSE, purposeProblem } from '../../data/kb'
import { announce } from '../../ui/announce'
import { CloseIcon } from '../../ui/icons'
import '../issues/issues.css'

/**
 * "Set purpose…" (FR-35): one short line saying what a folder holds, which
 * people set here and agents read in folder listings. Saving it empty clears
 * it.
 */
export function PurposeDialog({ name, purpose, onSave, onClose }: { name: string; purpose: string; onSave: (purpose: string) => void; onClose: () => void }) {
  const [value, setValue] = useState(purpose)
  const [error, setError] = useState<string | null>(null)
  const id = useId()
  const input = useRef<HTMLInputElement>(null)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const problem = purposeProblem(value)
    if (problem) {
      setError(problem)
      announce(problem, 'assertive')
      return
    }
    if (value.trim() !== purpose) onSave(value.trim())
    onClose()
  }

  return (
    <Dialog.Root open onOpenChange={(o) => !o && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className="sheet-scrim" />
        <Dialog.Content
          className="dialog purpose-dialog"
          aria-describedby={`${id}-help`}
          data-testid="purpose-dialog"
          // Not autoFocus: on the phone the rail sheet still traps focus while this mounts.
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            input.current?.focus()
          }}
        >
          <div className="dialog-head">
            <Dialog.Title className="dialog-title">Purpose of “{name}”</Dialog.Title>
            <Dialog.Close className="icon-btn" aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <form className="purpose-form" onSubmit={submit} noValidate>
            <label className="field-label" htmlFor={id}>
              Purpose
            </label>
            <input
              ref={input}
              id={id}
              className="field-input"
              value={value}
              maxLength={MAX_PURPOSE * 2}
              autoComplete="off"
              aria-invalid={!!error || undefined}
              aria-describedby={`${id}-help${error ? ` ${id}-error` : ''}`}
              onChange={(e) => {
                setValue(e.target.value)
                setError(null)
              }}
            />
            <p className="field-help" id={`${id}-help`}>
              One line saying what this folder holds, such as “ADRs” or “API spec”. Agents see it too.
            </p>
            {error && (
              <p className="field-error" id={`${id}-error`}>
                {error}
              </p>
            )}
            <div className="dialog-actions">
              <Dialog.Close className="btn-ghost" type="button">
                Cancel
              </Dialog.Close>
              <button type="submit" className="btn-primary">
                Save
              </button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
