import { useEffect, useState, type InputHTMLAttributes, type ReactNode, type Ref } from 'react'
import { EyeIcon, EyeOffIcon } from '../../ui/icons'
import { watchFieldOverlays } from './fieldOverlays'
import './auth.css'

type FieldProps = Omit<InputHTMLAttributes<HTMLInputElement>, 'id'> & {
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
}

/**
 * A labelled 48px input with a leading icon (DESIGN Login → Fields). Paste
 * and password managers always work: nothing here blocks them, though what they
 * draw on the field is hidden (./fieldOverlays).
 */
export function Field({ id, label, icon, help, errorId, invalid, reveal, mono, inputRef, type, ...rest }: FieldProps) {
  const [shown, setShown] = useState(false)
  useEffect(() => watchFieldOverlays(), [])
  const helpId = help ? `${id}-help` : undefined
  const describedBy = [helpId, invalid ? errorId : undefined].filter(Boolean).join(' ') || undefined
  return (
    <div className="auth-field">
      <label htmlFor={id}>{label}</label>
      <div className={mono ? 'auth-input auth-input-mono' : 'auth-input'} data-invalid={invalid || undefined}>
        {icon}
        <input
          id={id}
          ref={inputRef}
          type={reveal && shown ? 'text' : type}
          aria-invalid={invalid || undefined}
          aria-describedby={describedBy}
          spellCheck={false}
          autoCapitalize="none"
          autoCorrect="off"
          {...rest}
        />
        {reveal && (
          <button
            type="button"
            className="auth-reveal"
            aria-pressed={shown}
            aria-label="Show password"
            onClick={() => setShown((v) => !v)}
          >
            {shown ? <EyeOffIcon /> : <EyeIcon />}
          </button>
        )}
      </div>
      {help && (
        <small id={helpId} className="auth-help">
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
    <p id={id} className="auth-error" data-testid="auth-error">
      {children}
    </p>
  )
}
