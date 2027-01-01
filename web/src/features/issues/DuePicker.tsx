import { Popover } from 'radix-ui'
import { useEffect, useId, useRef, useState, type FormEvent, type ReactElement } from 'react'
import { Button } from '../../ui/Button'
import { keepMovedFocus } from '../../ui/focus'
import { isDate, localDayAfter } from '../../ui/dates'
import pickerStyles from '../../ui/FilterPicker.module.css'
import styles from './DuePicker.module.css'
import menu from '../../ui/menu.module.css'

/**
 * The due date picker (FR-41): a menu-surface popover with a date
 * field (Enter or Set saves), Today and Tomorrow, and Clear. Dates are
 * calendar dates, YYYY-MM-DD. Esc closes and focus returns to the trigger.
 */
export function DuePicker({
  value,
  onChoose,
  open,
  onOpenChange,
  children,
  align = 'start',
}: {
  value: string
  onChoose: (date: string) => void
  open: boolean
  onOpenChange: (open: boolean) => void
  children: ReactElement
  align?: 'start' | 'end'
}) {
  return (
    <Popover.Root open={open} onOpenChange={onOpenChange}>
      <Popover.Trigger asChild>{children}</Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          className={`${menu.popup} ${styles.picker}`}
          align={align}
          sideOffset={4}
          collisionPadding={8}
          data-testid="due-picker"
          aria-label="Due date"
          onOpenAutoFocus={(e) => e.preventDefault()}
          onCloseAutoFocus={keepMovedFocus}
        >
          <DueForm
            value={value}
            onChoose={(d) => {
              if (d !== value) onChoose(d)
              onOpenChange(false)
            }}
          />
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}

function DueForm({ value, onChoose }: { value: string; onChoose: (date: string) => void }) {
  const [date, setDate] = useState(value)
  const [problem, setProblem] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const id = useId()
  useEffect(() => {
    input.current?.focus()
    const f = requestAnimationFrame(() => input.current?.focus())
    return () => cancelAnimationFrame(f)
  }, [])
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (date && !isDate(date)) {
      setProblem(true)
      return
    }
    onChoose(date)
  }
  return (
    <form className={styles.form} onSubmit={submit} noValidate>
      <label className={menu.menuLabel} htmlFor={`${id}-input`}>
        Due date
      </label>
      <input
        ref={input}
        id={`${id}-input`}
        className={pickerStyles.input}
        type="date"
        value={date}
        onChange={(e) => {
          setDate(e.target.value)
          setProblem(false)
        }}
        aria-invalid={problem || undefined}
        aria-describedby={problem ? `${id}-problem` : undefined}
        data-testid="due-input"
      />
      {problem && (
        <p className={styles.problem} id={`${id}-problem`} role="alert">
          Use a real date.
        </p>
      )}
      <div className={styles.actions}>
        <Button size="small" onClick={() => onChoose(localDayAfter(0))}>
          Today
        </Button>
        <Button size="small" onClick={() => onChoose(localDayAfter(1))}>
          Tomorrow
        </Button>
        {value && (
          <Button size="small" onClick={() => onChoose('')} data-testid="due-clear">
            Clear
          </Button>
        )}
        <Button type="submit" kind="main" size="small" data-testid="due-set">
          Set
        </Button>
      </div>
    </form>
  )
}
