import { Popover } from 'radix-ui'
import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactElement, type ReactNode } from 'react'
import { keepMovedFocus } from './focus'
import { CheckIcon } from './icons'
import styles from './FilterPicker.module.css'
import menu from './menu.module.css'

/** One choice of a filter picker: its value, words and icon. */
export type FilterOption = { value: string; name: string; icon?: ReactNode }

/** Text compared ignoring case and accents, like the page and issue filters. */
const fold = (s: string) => s.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase()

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

function PickerList({ label, options, selected, multiple, placeholder, empty, onChoose }: {
  label: string
  options: FilterOption[]
  selected: string[]
  multiple: boolean
  placeholder: string
  empty: string
  onChoose: (value: string) => void
}) {
  const [query, setQuery] = useState('')
  const q = fold(query.trim())
  const rows = q ? options.filter((o) => fold(o.name).includes(q)) : options
  // Opens on the current choice (single) or the first row.
  const [index, setIndex] = useState(() => Math.max(0, multiple ? 0 : rows.findIndex((o) => selected.includes(o.value))))
  const at = rows.length ? Math.min(index, rows.length - 1) : -1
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
    const n = rows.length
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (n) setIndex(((at < 0 ? 0 : at) + (e.key === 'ArrowDown' ? 1 : -1) + n) % n)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      if (at >= 0 && !e.nativeEvent.isComposing) onChoose(rows[at].value)
    }
  }

  return (
    <>
      <p className={menu.menuLabel} id={`${id}-label`}>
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
          setQuery(e.target.value)
          setIndex(0)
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
              className={`${menu.menuItem} ${menu.choiceItem}`}
              data-highlighted={i === at ? '' : undefined}
              onMouseDown={(e) => e.preventDefault()}
              onMouseMove={() => i !== at && setIndex(i)}
              onClick={() => onChoose(o.value)}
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
