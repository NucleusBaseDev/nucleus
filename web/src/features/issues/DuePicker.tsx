import { Popover } from 'radix-ui'
import { useId, useState, type FormEvent, type ReactElement } from 'react'
import { Button } from '../../ui/Button'
import { DatePicker } from '../../ui/DatePicker'
import { keepMovedFocus } from '../../ui/focus'
import { isDate, localDayAfter } from '../../ui/dates'
import { MonthGrid } from '../../ui/MonthGrid'
import { useIsPhone } from '../../ui/useIsPhone'
import styles from './DuePicker.module.css'
import field from '../../ui/field.module.css'
import menu from '../../ui/menu.module.css'

/**
 * The due date picker (FR-41): a menu-surface popover with Today, Tomorrow and
 * Clear. On the computer it holds a month, and a day chosen in it is set at
 * once. On the phone it holds the phone's own date picker, which may report
 * every turn of its wheels, so there Set (or Enter) sets the date. Dates are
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
  const phone = useIsPhone()
  const choose = (date: string) => {
    if (date !== value) onChoose(date)
    onOpenChange(false)
  }
  return (
    <Popover.Root open={open} onOpenChange={onOpenChange}>
      <Popover.Trigger asChild>{children}</Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          className={menu.popup}
          align={align}
          sideOffset={4}
          collisionPadding={8}
          data-testid="due-picker"
          aria-label="Due date"
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            ;(e.target as HTMLElement).querySelector<HTMLElement>('input, [data-date][tabindex="0"]')?.focus()
          }}
          onCloseAutoFocus={keepMovedFocus}
        >
          {phone ? <DateForm value={value} onChoose={choose} /> : <MonthGrid autoFocus value={value} onChoose={choose} />}
          <div className={styles.quick}>
            <Button size="small" onClick={() => choose(localDayAfter(0))}>
              Today
            </Button>
            <Button size="small" onClick={() => choose(localDayAfter(1))}>
              Tomorrow
            </Button>
            {value && (
              <Button size="small" kind="quiet" onClick={() => choose('')} data-testid="due-clear">
                Clear
              </Button>
            )}
          </div>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}

function DateForm({ value, onChoose }: { value: string; onChoose: (date: string) => void }) {
  const [date, setDate] = useState(value)
  const [problem, setProblem] = useState(false)
  const id = useId()
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (date && !isDate(date)) setProblem(true)
    else onChoose(date)
  }
  return (
    <form onSubmit={submit} noValidate>
      <label className={menu.menuLabel} htmlFor={`${id}-input`}>
        Due date
      </label>
      <div className={styles.date}>
        <DatePicker
          id={`${id}-input`}
          value={date}
          onChange={(next) => {
            setDate(next)
            setProblem(false)
          }}
          invalid={problem}
          aria-describedby={problem ? `${id}-problem` : undefined}
          data-testid="due-input"
        />
        <Button type="submit" kind="main" data-testid="due-set">
          Set
        </Button>
      </div>
      {problem && (
        <p className={field.fieldError} id={`${id}-problem`} role="alert">
          Use a real date.
        </p>
      )}
    </form>
  )
}
