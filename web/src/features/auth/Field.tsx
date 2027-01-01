import { useEffect, useState, type InputHTMLAttributes, type ReactNode, type Ref } from 'react'
import { classes } from '../../ui/classes'
import { EyeIcon, EyeOffIcon } from '../../ui/icons'
import { watchFieldOverlays } from './fieldOverlays'
import { IconButton } from '../../ui/Button'
import styles from './Field.module.css'

type FieldProps = Omit<InputHTMLAttributes<HTMLInputElement>, 'id' | 'className'> & {
  id: string
  label: string
  icon: ReactNode
  /** Help line under the field. */
  help?: string
  /** Error slot ids this field is described by. */
  errorId?: string
  invalid?: boolean
  /** Password field with a reveal toggle. */
  reveal?: boolean
  mono?: boolean
  inputRef?: Ref<HTMLInputElement>
  /** The field's own class, for its margin. */
  className?: string
}

/**
 * A labelled 48px input with a leading icon (DESIGN Login → Fields). Paste
 * and password managers always work: nothing here blocks them, though what they
 * draw on the field is hidden (./fieldOverlays).
 */
export function Field({ id, label, icon, help, errorId, invalid, reveal, mono, inputRef, className, type, ...rest }: FieldProps) {
  const [shown, setShown] = useState(false)
  useEffect(() => watchFieldOverlays(), [])
  const helpId = help ? `${id}-help` : undefined
  const describedBy = [helpId, invalid ? errorId : undefined].filter(Boolean).join(' ') || undefined
  return (
    <div className={classes(styles.authField, className)}>
      <label htmlFor={id}>{label}</label>
      <div className={classes(styles.inputBox, mono && styles.monoInput)} data-invalid={invalid || undefined} data-auth-input="" data-focus-ring="within">
        {icon}
        <input
          id={id}
          ref={inputRef}
          data-focus-ring="none"
          type={reveal && shown ? 'text' : type}
          aria-invalid={invalid || undefined}
          aria-describedby={describedBy}
          spellCheck={false}
          autoCapitalize="none"
          autoCorrect="off"
          {...rest}
        />
        {reveal && (
          <IconButton
            size="small"
            className={styles.revealButton}
            data-field-part=""
            aria-pressed={shown}
            aria-label="Show password"
            onClick={() => setShown((v) => !v)}
          >
            {shown ? <EyeOffIcon /> : <EyeIcon />}
          </IconButton>
        )}
      </div>
      {help && (
        <small id={helpId} className={styles.fieldHelp}>
          {help}
        </small>
      )}
    </div>
  )
}

/** The one quiet inline error slot under the fields (DESIGN Login → Errors). */
export function ErrorSlot({ id, children }: { id: string; children?: ReactNode }) {
  if (!children) return null
  return (
    <p id={id} className={styles.errorSlot} data-testid="auth-error">
      {children}
    </p>
  )
}
