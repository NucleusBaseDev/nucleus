import { useEffect, useId, useLayoutEffect, useRef, useState, type ButtonHTMLAttributes, type KeyboardEvent, type ReactNode } from 'react'
import { classes } from '../ui/classes'
import styles from './ActionMenu.module.css'

export interface MenuAction {
  label: string
  onSelect: () => void
  disabled?: boolean
}

/**
 * A small non-modal menu (EXPERIENCE Focus management): opens on click,
 * Enter, Space or ↓ with focus on the first item; ↑/↓ move, Enter
 * chooses, Esc closes back to the trigger, Tab leaves and closes.
 */
export function ActionMenu({
  label,
  actions,
  children,
  className,
  align,
  testId,
  triggerProps,
}: {
  label: string
  /** Evaluated when the menu renders open, so enabled states are current. */
  actions: () => MenuAction[]
  children: ReactNode
  className?: string
  /** The menu's edge that stays at the trigger: "end" opens it leftward. */
  align?: 'end'
  testId?: string
  triggerProps?: ButtonHTMLAttributes<HTMLButtonElement> & Record<`data-${string}`, string | boolean | undefined>
}) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLSpanElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const items = useRef<(HTMLButtonElement | null)[]>([])
  const menuId = useId()
  const list = open ? actions() : []

  // Before the menu is drawn: a key pressed as soon as it shows must reach it,
  // not the editor (FEN-200).
  useLayoutEffect(() => {
    if (open) items.current[0]?.focus()
  }, [open])

  useEffect(() => {
    if (!open) return
    const away = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', away, true)
    return () => document.removeEventListener('pointerdown', away, true)
  }, [open])

  // Shift+F10 on the block opens its menu (dispatched by the editor).
  useEffect(() => {
    const el = root.current
    const openMenu = () => setOpen(true)
    el?.addEventListener('nucleus-open-menu', openMenu)
    return () => el?.removeEventListener('nucleus-open-menu', openMenu)
  }, [])

  const close = (refocus: boolean) => {
    setOpen(false)
    if (refocus) trigger.current?.focus()
  }

  const onMenuKey = (e: KeyboardEvent) => {
    const els = items.current.filter((x): x is HTMLButtonElement => !!x)
    const i = els.indexOf(document.activeElement as HTMLButtonElement)
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      els[(i + (e.key === 'ArrowDown' ? 1 : -1) + els.length) % els.length]?.focus()
    } else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault()
      els[e.key === 'Home' ? 0 : els.length - 1]?.focus()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      close(true)
    } else if (e.key === 'Tab') {
      close(false)
    }
  }

  return (
    <span ref={root} className={classes(styles.actionMenu, className)} contentEditable={false} data-open={open || undefined} data-action-menu="" data-testid={testId}>
      <button
        {...triggerProps}
        ref={trigger}
        type="button"
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((o) => !o)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown') {
            e.preventDefault()
            setOpen(true)
          }
        }}
      >
        {children}
      </button>
      {open && (
        <span className={styles.actionList} role="menu" data-align={align} id={menuId} aria-label={label} onKeyDown={onMenuKey}>
          {list.map((a, i) => (
            <button
              key={a.label}
              ref={(el) => {
                items.current[i] = el
              }}
              type="button"
              role="menuitem"
              tabIndex={-1}
              aria-disabled={a.disabled || undefined}
              className={styles.actionItem}
              onClick={() => {
                if (a.disabled) return
                setOpen(false)
                a.onSelect()
              }}
            >
              {a.label}
            </button>
          ))}
        </span>
      )}
    </span>
  )
}
