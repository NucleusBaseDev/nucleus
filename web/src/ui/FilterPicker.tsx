import { Popover } from 'radix-ui'
import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactElement, type ReactNode } from 'react'
import { announce } from './announce'
import { keepMovedFocus } from './focus'
import { fold } from './fold'
import { CheckIcon } from './icons'
import styles from './FilterPicker.module.css'
import menu from './menu.module.css'
import srOnly from './srOnly.module.css'

/** One choice of a filter picker: its value, words and icon. */
export type FilterOption = { value: string; name: string; icon?: ReactNode; disabled?: boolean }

function matching(options: FilterOption[], query: string) {
  const q = fold(query.trim())
  return q ? options.filter((o) => fold(o.name).includes(q)) : options
}

/**
 * An attribute picker with a filter field (FR-41; EXPERIENCE Attribute
 * sidebar): a menu-surface popover holding a combobox and its listbox.
 * Typing filters; ↑/↓ move; Enter chooses; Esc closes and focus returns.
 * Single choice (assignee, priority on a list row) closes on a choice;
 * multiple choice (labels) toggles and stays open. It opens from its
 * trigger (the child button) or, with `anchor`, beside that element (a list
 * row, by key only).
 */
export function FilterPicker({
  label,
  testId,
  options,
  selected,
  multiple = false,
  onChoose,
  open,
  onOpenChange,
  children,
  anchor,
  returnFocus,
  align = 'start',
  placeholder,
  empty = 'Nothing matches.',
}: {
  label: string
  testId: string
  options: FilterOption[]
  selected: string[]
  multiple?: boolean
  onChoose: (value: string) => void
  open: boolean
  onOpenChange: (open: boolean) => void
  /** The trigger: a button, which gets aria-haspopup and aria-expanded. */
  children?: ReactElement
  /** Instead of a trigger, the element the picker opens beside. */
  anchor?: ReactElement
  /** Where focus goes on close when there is no trigger. */
  returnFocus?: () => HTMLElement | null | undefined
  align?: 'start' | 'end'
  placeholder: string
  empty?: string
}) {
  return (
    <Popover.Root open={open} onOpenChange={onOpenChange}>
      {children ? <Popover.Trigger asChild>{children}</Popover.Trigger> : anchor && <Popover.Anchor asChild>{anchor}</Popover.Anchor>}
      <Popover.Portal>
        <Popover.Content
          className={`${menu.popup} ${styles.picker}`}
          data-filter-picker=""
          align={align}
          sideOffset={4}
          collisionPadding={8}
          data-testid={testId}
          aria-label={label}
          onOpenAutoFocus={(e) => e.preventDefault()}
          onCloseAutoFocus={(e) => {
            keepMovedFocus(e)
            if (children || e.defaultPrevented) return
            e.preventDefault()
            returnFocus?.()?.focus()
          }}
        >
          <PickerList label={label} options={options} selected={selected} multiple={multiple} placeholder={placeholder} empty={empty} onChoose={(v) => {
            onChoose(v)
            if (!multiple) onOpenChange(false)
          }} />
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}

/** The filter field and its list, for a popover: FilterPicker's, and a Select with many options. */
export function PickerList({ label, hideLabel, options, selected, multiple = false, placeholder, empty = 'Nothing matches.', typed = '', tabChooses, onLeave, onChoose }: {
  label: string
  /** The label is for screen readers only: what opened the list shows it already. */
  hideLabel?: boolean
  options: FilterOption[]
  selected: string[]
  multiple?: boolean
  placeholder: string
  empty?: string
  /** What the filter field starts with, such as the letter that opened the list. */
  typed?: string
  /** Tab chooses too, as it does in a select. */
  tabChooses?: boolean
  /** Tab with nothing to choose. */
  onLeave?: () => void
  onChoose: (value: string) => void
}) {
  const [query, setQuery] = useState(typed)
  const rows = matching(options, query)
  // Opens on the current choice (single) or the first row.
  const [index, setIndex] = useState(() => Math.max(0, multiple ? 0 : rows.findIndex((o) => selected.includes(o.value))))
  const free = rows.flatMap((o, i) => (o.disabled ? [] : [i]))
  const at = free.find((i) => i >= index) ?? free.at(-1) ?? -1
  const input = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const id = useId()
  const optionId = (i: number) => `${id}-opt-${i}`

  useEffect(() => {
    input.current?.focus()
    const f = requestAnimationFrame(() => input.current?.focus())
    return () => cancelAnimationFrame(f)
  }, [])
  useEffect(() => {
    list.current?.querySelector('[data-highlighted]')?.scrollIntoView?.({ block: 'nearest' })
  }, [at, rows.length])

  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    const n = free.length
    const place = free.indexOf(at)
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (n) setIndex(free[(place + (e.key === 'ArrowDown' ? 1 : -1) + n) % n])
    } else if (e.key === 'PageDown' || e.key === 'PageUp') {
      e.preventDefault()
      if (n) setIndex(free[Math.min(Math.max(place + (e.key === 'PageDown' ? 10 : -10), 0), n - 1)])
    } else if (e.key === 'Enter' || (tabChooses && e.key === 'Tab')) {
      e.preventDefault()
      if (e.nativeEvent.isComposing) return
      if (at >= 0) onChoose(rows[at].value)
      else if (e.key === 'Tab') onLeave?.()
    }
  }

  return (
    <>
      <p className={hideLabel ? srOnly.srOnly : menu.menuLabel} id={`${id}-label`}>
        {label}
      </p>
      <input
        ref={input}
        className={styles.input}
        role="combobox"
        aria-expanded="true"
        aria-controls={`${id}-list`}
        aria-autocomplete="list"
        aria-activedescendant={at >= 0 ? optionId(at) : undefined}
        aria-labelledby={`${id}-label`}
        placeholder={placeholder}
        value={query}
        onChange={(e) => {
          const next = e.target.value
          setQuery(next)
          setIndex(0)
          if (!next.trim()) return
          const found = matching(options, next).length
          announce(found ? `${found} ${found === 1 ? 'match' : 'matches'}` : empty)
        }}
        onKeyDown={onKey}
        autoComplete="off"
        spellCheck={false}
      />
      <div ref={list} className={styles.list} role="listbox" id={`${id}-list`} aria-labelledby={`${id}-label`} aria-multiselectable={multiple || undefined}>
        {rows.map((o, i) => {
          const on = selected.includes(o.value)
          return (
            <div
              key={o.value}
              id={optionId(i)}
              role="option"
              aria-selected={on}
              aria-disabled={o.disabled || undefined}
              className={`${menu.menuItem} ${menu.choiceItem}`}
              data-highlighted={i === at ? '' : undefined}
              onMouseDown={(e) => e.preventDefault()}
              onMouseMove={() => !o.disabled && i !== at && setIndex(i)}
              onClick={() => !o.disabled && onChoose(o.value)}
            >
              {o.icon}
              <span className={styles.name} data-testid="option-name">{o.name}</span>
              {on && (
                <span className={menu.choiceCheck}>
                  <CheckIcon size={14} />
                </span>
              )}
            </div>
          )
        })}
      </div>
      {/* Outside the listbox, which holds only options. */}
      {rows.length === 0 && <p className={styles.empty}>{empty}</p>}
    </>
  )
}
