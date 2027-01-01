import { Popover } from 'radix-ui'
import { useRef, useState } from 'react'
import { Button } from './Button'
import { classes } from './classes'
import { useToday } from './clock'
import { formatFullDate, isDate } from './dates'
import { CalendarIcon } from './icons'
import { MonthGrid } from './MonthGrid'
import { useIsPhone } from './useIsPhone'
import field from './field.module.css'
import menu from './menu.module.css'
import srOnly from './srOnly.module.css'
import styles from './DatePicker.module.css'

export type DatePickerProps = {
  /** YYYY-MM-DD, without a time zone, or '' for none. */
  value: string
  onChange: (date: string) => void
  placeholder?: string
  /** The first and the last day that can be chosen. */
  min?: string
  max?: string
  /** For a label's htmlFor. Without a label, give an aria-label. */
  id?: string
  'aria-label'?: string
  'aria-labelledby'?: string
  /** The help or the error under it. */
  'aria-describedby'?: string
  /** Sends the date with the form it stands in. */
  name?: string
  /** A date is needed: no Clear, and the form isn't sent without one. */
  required?: boolean
  /** The danger outline. Say why in a message that aria-describedby names. */
  invalid?: boolean
  disabled?: boolean
  /** Its change is being saved: dimmed, and it can't be opened. It keeps the focus. */
  busy?: boolean
  /** For its place only. */
  className?: string
  'data-testid'?: string
}

/**
 * A date (DESIGN Actions & inputs → Fields). On the computer a field that opens
 * a month; on the phone it is the phone's own date picker behind the same look.
 */
export function DatePicker({ value, onChange, placeholder = 'Choose a date', min, max, name, required, invalid, disabled, busy, className, ...named }: DatePickerProps) {
  const phone = useIsPhone()
  const today = useToday()
  const [open, setOpen] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const state = { 'aria-invalid': invalid || undefined, 'aria-busy': busy || undefined, 'aria-disabled': busy || undefined, disabled }
  // Another control on the phone: it must not open by itself when the window is wide again.
  if (phone && open) setOpen(false)
  const choose = (date: string) => {
    if (!busy && date !== value) onChange(date)
  }
  const native = { type: 'date', name, required, min, max, value, disabled }

  if (phone) {
    return (
      <span className={classes(styles.date, className)}>
        <span className={styles.nativeGlyph} aria-hidden="true"><CalendarIcon size={15} /></span>
        <input {...named} {...state} {...native} className={classes(field.fieldInput, field.fieldNative, styles.native)} data-empty={!isDate(value) || undefined} onChange={(e) => choose(e.target.value)} />
      </span>
    )
  }

  const done = (date: string) => {
    setOpen(false)
    choose(date)
  }
  return (
    <span className={classes(styles.date, className)}>
      <Popover.Root modal open={open} onOpenChange={(next) => setOpen(next && !busy)}>
        <Popover.Trigger asChild>
          <button
            {...named}
            {...state}
            ref={trigger}
            type="button"
            role="combobox"
            aria-haspopup="dialog"
            aria-required={required || undefined}
            className={classes(field.fieldInput, field.fieldButton)}
            onKeyDown={(e) => {
              if (busy || open || (e.key !== 'ArrowDown' && e.key !== 'ArrowUp')) return
              e.preventDefault()
              setOpen(true)
            }}
          >
            <span className={field.fieldGlyph} aria-hidden="true"><CalendarIcon size={15} /></span>
            <span className={field.fieldValue} data-empty={!isDate(value) || undefined}>{isDate(value) ? formatFullDate(value) : placeholder}</span>
          </button>
        </Popover.Trigger>
        <Popover.Portal>
          <Popover.Content
            aria-label="Choose a date"
            className={menu.popup}
            align="start"
            sideOffset={4}
            collisionPadding={8}
            // A dialog around it takes back what was focused before this.
            onOpenAutoFocus={(e) => {
              e.preventDefault()
              ;(e.target as HTMLElement).querySelector<HTMLElement>('[data-date][tabindex="0"]')?.focus()
            }}
          >
            <MonthGrid autoFocus value={value} min={min} max={max} onChoose={done} />
            <div className={styles.actions}>
              {!(min && today < min) && !(max && today > max) && <Button size="small" onClick={() => done(today)}>Today</Button>}
              {!required && value && <Button size="small" kind="quiet" onClick={() => done('')}>Clear</Button>}
            </div>
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
      {/* A form reads and checks the real thing; focus it gets there goes to the field. */}
      {(name || required) && (
        <input {...native} className={srOnly.srOnly} tabIndex={-1} aria-hidden="true" onChange={(e) => choose(e.target.value)} onFocus={() => trigger.current?.focus()} />
      )}
    </span>
  )
}
