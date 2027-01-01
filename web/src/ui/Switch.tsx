import type { ComponentProps } from 'react'
import { classes } from './classes'
import styles from './Switch.module.css'

/**
 * Only the drawing of a switch, for a row that is the switch itself, such as a
 * menu item: it follows the aria-checked of the element right around it.
 */
export const SwitchTrack = ({ className }: {
  /** For its place only. */
  className?: string
}) => <span className={classes(styles.track, className)} aria-hidden="true" />

export type SwitchProps = Omit<ComponentProps<'button'>, 'onChange' | 'onClick' | 'role' | 'type' | 'disabled'> & {
  checked: boolean
  onChange: (checked: boolean) => void
  /** It can't be changed here, such as a setting locked by a higher level: dimmed. It stays focusable; aria-describedby says why. */
  locked?: boolean
  /** Its change is being saved: a press does nothing. */
  busy?: boolean
}

/**
 * On or off, at once (DESIGN Actions & inputs → Switch). Words given as children
 * stand beside it and are its name; without them, give aria-label or aria-labelledby.
 */
export function Switch({ checked, onChange, locked, busy, className, children, ...rest }: SwitchProps) {
  return (
    <button
      {...rest}
      type="button"
      role="switch"
      aria-checked={checked}
      aria-disabled={locked || busy || undefined}
      aria-busy={busy || undefined}
      className={classes(styles.switch, className)}
      onClick={() => !locked && !busy && onChange(!checked)}
    >
      <SwitchTrack />
      {children && <span>{children}</span>}
    </button>
  )
}
