import { useId, type ComponentProps, type ReactNode } from 'react'
import { classes } from './classes'
import { CheckIcon } from './icons'
import styles from './CheckBox.module.css'

/** What a check box and a choice of a radio group share: the mark, and the words beside it, which are part of what is pressed. */
type Marked = Omit<ComponentProps<'input'>, 'type' | 'onChange' | 'onClick' | 'className' | 'children' | 'size'> & {
  /** Its name. Without words beside it, give an aria-label. */
  children?: ReactNode
  /** A quieter line under the name; a screen reader reads it after. */
  help?: ReactNode
  /** The danger outline. Say why in a message that aria-describedby names. */
  invalid?: boolean
  /** Its change is being saved: dimmed, and a press does nothing. It keeps the focus. */
  busy?: boolean
  /** For its place only. */
  className?: string
}

export type CheckBoxProps = Marked & { checked: boolean; onChange: (checked: boolean) => void }

/** The browser's own input with the app's look, so forms, keys and screen readers work as they always do. */
function Mark({ type, children, help, invalid, busy, className, checked, onChosen, 'aria-describedby': described, ...rest }: Marked & { type: 'checkbox' | 'radio'; onChosen: (checked: boolean) => void }) {
  const helpId = useId()
  return (
    <label className={classes(styles.choice, className)}>
      <span className={styles.markPlace}>
        <input
          {...rest}
          type={type}
          className={styles.mark}
          checked={checked}
          aria-invalid={invalid || undefined}
          aria-busy={busy || undefined}
          aria-disabled={busy || undefined}
          aria-describedby={classes(help ? helpId : undefined, described) || undefined}
          // Controlled: a press that changes nothing leaves it as it was.
          onChange={(e) => !busy && onChosen(e.target.checked)}
        />
        <span className={styles.tick} aria-hidden="true"><CheckIcon size={14} /></span>
      </span>
      {children && (
        <span className={styles.words}>
          {children}
          {/* Hidden here, so the name stays short: it describes the input. */}
          {help && <span className={styles.help} id={helpId} aria-hidden="true">{help}</span>}
        </span>
      )}
    </label>
  )
}

/** A check box (DESIGN components.check-box): 18px, in a touch area of 44px that includes the words. */
export const CheckBox = ({ onChange, ...rest }: CheckBoxProps) => <Mark {...rest} type="checkbox" onChosen={onChange} />

export type RadioOption<T extends string = string> = {
  value: T
  label: ReactNode
  /** A quieter line under the label. */
  help?: ReactNode
  disabled?: boolean
  testId?: string
}

/** One of a few choices, all in sight. One tab stop; the arrow keys move the choice. */
export function RadioGroup<T extends string>({ label, hideLabel, options, value, onChange, name, required, invalid, disabled, busy, className, 'aria-describedby': described, 'data-testid': testId }: {
  /** Names the group, above it. */
  label: string
  /** The label is for screen readers only. */
  hideLabel?: boolean
  options: readonly RadioOption<T>[]
  /** The chosen value, or '' for none yet. */
  value: T | ''
  onChange: (value: T) => void
  /** Sends the value with the form it stands in. */
  name?: string
  /** The form isn't sent until something is chosen. */
  required?: boolean
  invalid?: boolean
  disabled?: boolean
  /** Its change is being saved: dimmed, and a press does nothing. */
  busy?: boolean
  /** For its place only. */
  className?: string
  'aria-describedby'?: string
  'data-testid'?: string
}) {
  const id = useId()
  return (
    <div className={className} role="radiogroup" aria-label={hideLabel ? label : undefined} aria-labelledby={hideLabel ? undefined : id} aria-required={required || undefined} aria-invalid={invalid || undefined} aria-describedby={described} data-testid={testId}>
      {!hideLabel && <div className={styles.groupLabel} id={id}>{label}</div>}
      {options.map((o) => (
        <Mark key={o.value} type="radio" className={styles.row} name={name ?? id} value={o.value} required={required} checked={o.value === value} disabled={disabled || o.disabled} busy={busy} data-invalid={invalid || undefined} data-testid={o.testId} help={o.help} onChosen={() => onChange(o.value)}>
          {o.label}
        </Mark>
      ))}
    </div>
  )
}
