import { Dialog } from 'radix-ui'
import { useId, useRef, useState, type FormEvent } from 'react'
import { MAX_PURPOSE, purposeProblem } from '../../data/kb'
import { Button, IconButton } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { CloseIcon } from '../../ui/icons'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import styles from './PurposeDialog.module.css'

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
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content
          className={dialog.dialogBox}
          aria-describedby={`${id}-help`}
          data-testid="purpose-dialog"
          // Not autoFocus: on the phone the rail sheet still traps focus while this mounts.
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            input.current?.focus()
          }}
        >
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>Purpose of “{name}”</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <form className={styles.purposeForm} onSubmit={submit} noValidate>
            <label className={field.fieldLabel} htmlFor={id}>
              Purpose
            </label>
            <input
              ref={input}
              id={id}
              className={field.fieldInput}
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
            <p className={field.fieldHelp} id={`${id}-help`}>
              One line saying what this folder holds, such as “ADRs” or “API spec”. Agents see it too.
            </p>
            {error && (
              <p className={field.fieldError} id={`${id}-error`}>
                {error}
              </p>
            )}
            <div className={dialog.dialogActions}>
              <Dialog.Close asChild>
                <Button>
                  Cancel
                </Button>
              </Dialog.Close>
              <Button type="submit" kind="main">
                Save
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
