import { useId, type ComponentProps, type KeyboardEvent, type MouseEvent } from 'react'
import { buttonLook, iconButtonLook, type ButtonKind, type ButtonSize } from './buttonLook'
import { classes } from './classes'
import srOnly from './srOnly.module.css'
import button from './button.module.css'

type Shared = ComponentProps<'button'> & {
  /** 36px, or 28px in rows, bars and notices; both are 44px on the phone, on a tablet and on touch. */
  size?: ButtonSize
  /** Its action is running: dimmed, and a press does nothing. It keeps the focus. */
  busy?: boolean
  /** Why it can't be used now. It stays focusable, and a screen reader says the reason. */
  unavailable?: string
  /** On, as a filter button while it filters or the button of an open panel. */
  on?: boolean
}

export type ButtonProps = Shared & {
  /** How important it is: one main button per screen area, quiet inside text and rows, delete for what removes something. */
  kind?: ButtonKind
  /** What it says while busy, such as "Saving…". The button is wide enough for both from the start. */
  busyLabel?: string
}

/** The keys that press a button or open the menu of one. */
const PRESS = ['Enter', ' ', 'ArrowDown']

/** What a busy or unavailable button gets on top: its state, its reason, and no press, also not one that opens a menu. It keeps the focus, and no form is sent. */
function useHeld({ busy, unavailable, ...given }: Pick<Shared, 'busy' | 'unavailable' | 'onClick' | 'onPointerDown' | 'onKeyDown' | 'aria-describedby'>) {
  const id = useId()
  if (!busy && !unavailable) return { props: given, reason: null }
  const why = busy ? undefined : unavailable
  const props: Partial<Shared> = {
    'aria-disabled': true,
    'aria-busy': busy || undefined,
    'aria-describedby': [given['aria-describedby'], why && id].filter(Boolean).join(' ') || undefined,
    onClick: (e: MouseEvent) => {
      e.preventDefault()
      e.stopPropagation()
    },
    onPointerDown: undefined,
    onKeyDown: (e: KeyboardEvent<HTMLButtonElement>) => {
      if (!PRESS.includes(e.key)) given.onKeyDown?.(e)
    },
  }
  return { props, reason: why ? <span id={id} className={srOnly.srOnly}>{why}</span> : null }
}

/** A button (DESIGN Actions & inputs → Buttons): four kinds in two sizes. `className` is for its place only. */
export function Button({ kind, size, busy, busyLabel, unavailable, on, className, children, type = 'button', ...rest }: ButtonProps) {
  const held = useHeld({ busy, unavailable, onClick: rest.onClick, onPointerDown: rest.onPointerDown, onKeyDown: rest.onKeyDown, 'aria-describedby': rest['aria-describedby'] })
  return (
    <>
      <button
        {...rest}
        {...held.props}
        type={type}
        className={classes(buttonLook(kind, size), className)}
        data-on={on ? '' : undefined}
      >
        {busyLabel ? (
          <span className={button.words} data-busy-label={busyLabel}>
            {busy && <span className={button.idle} aria-hidden="true">{children}</span>}
            <span>{busy ? busyLabel : children}</span>
          </span>
        ) : children}
      </button>
      {held.reason}
    </>
  )
}

/** A button that is only a glyph (DESIGN Actions & inputs → Icon button). `className` is for its place only. */
export function IconButton({ size, busy, unavailable, on, className, type = 'button', ...rest }: Shared & { 'aria-label': string }) {
  const held = useHeld({ busy, unavailable, onClick: rest.onClick, onPointerDown: rest.onPointerDown, onKeyDown: rest.onKeyDown, 'aria-describedby': rest['aria-describedby'] })
  return (
    <>
      <button {...rest} {...held.props} type={type} className={classes(iconButtonLook(size), className)} data-on={on ? '' : undefined} />
      {held.reason}
    </>
  )
}
