import { Popover } from 'radix-ui'
import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { classes } from './classes'
import { PickerList } from './FilterPicker'
import { fold } from './fold'
import { CheckIcon, ChevronDownIcon } from './icons'
import { useIsPhone } from './useIsPhone'
import field from './field.module.css'
import menu from './menu.module.css'
import srOnly from './srOnly.module.css'
import styles from './Select.module.css'

export type SelectOption<T extends string = string> = {
  value: T
  label: string
  /** Shown before the words. The phone's own picker shows only the words. */
  icon?: ReactNode
  disabled?: boolean
}

export type SelectProps<T extends string = string> = {
  options: readonly SelectOption<T>[]
  /** The chosen value. One that no option has, such as '', shows the placeholder. */
  value: T | ''
  onChange: (value: T) => void
  placeholder?: string
  /** For a label's htmlFor. Without a label, give an aria-label. */
  id?: string
  'aria-label'?: string
  'aria-labelledby'?: string
  /** The help or the error under it. */
  'aria-describedby'?: string
  /** Sends the value with the form it stands in. */
  name?: string
  /** The form isn't sent until something is chosen. */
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

/** A longer list has a field to search it. */
const SEARCH_FROM = 9

/**
 * One of a list (DESIGN Actions & inputs → Fields). On the computer a field
 * that opens a listbox: arrows, Home, End and typing move, Enter chooses. A
 * long list has a search field instead, and typing filters it. On the phone it
 * is the phone's own picker behind the same look.
 */
export function Select<T extends string>({ options, value, onChange, placeholder = 'Choose one', name, required, invalid, disabled, busy, className, ...named }: SelectProps<T>) {
  const phone = useIsPhone()
  const [open, setOpen] = useState(false)
  const trigger = useRef<HTMLButtonElement>(null)
  // The letter that opened the list, which already looks for an option, the list's name, and
  // whether it is searched: that stays, also when its options change while it is open.
  const [opened, setOpened] = useState({ letter: '', name: '', search: false })
  const long = options.length >= SEARCH_FROM
  const chosen = options.find((o) => o.value === value)
  const state = { 'aria-invalid': invalid || undefined, 'aria-busy': busy || undefined, 'aria-disabled': busy || undefined, disabled }
  const choose = (next: string) => {
    if (!busy && next !== value) onChange(next as T)
  }
  // Another control on the phone: it must not open by itself when the window is wide again.
  if (phone && open) setOpen(false)
  const choices = (
    <>
      {!chosen && <option value="" disabled hidden>{placeholder}</option>}
      {options.map((o) => <option key={o.value} value={o.value} disabled={o.disabled}>{o.label}</option>)}
    </>
  )

  if (phone) {
    return (
      <span className={classes(styles.select, className)}>
        <select {...named} {...state} name={name} required={required} className={classes(field.fieldInput, field.fieldNative, styles.native)} value={chosen ? value : ''} data-empty={!chosen || undefined} onChange={(e) => choose(e.target.value)}>
          {choices}
        </select>
        <span className={styles.nativeChevron} aria-hidden="true"><ChevronDownIcon size={15} /></span>
      </span>
    )
  }

  const show = (letter = '') => {
    const label = named['aria-labelledby'] ? document.getElementById(named['aria-labelledby']) : trigger.current?.labels[0]
    setOpened({ letter, name: named['aria-label'] ?? label?.textContent ?? '', search: long })
    setOpen(true)
  }
  const pick = (next: string) => {
    setOpen(false)
    choose(next)
  }
  const searched = open ? opened.search : long
  return (
    <span className={classes(styles.select, className)}>
      <Popover.Root modal open={open} onOpenChange={(next) => (next ? !busy && show() : setOpen(false))}>
        <Popover.Trigger asChild>
          <button
            {...named}
            {...state}
            ref={trigger}
            type="button"
            role="combobox"
            aria-haspopup={searched ? 'dialog' : 'listbox'}
            aria-required={required || undefined}
            className={classes(field.fieldInput, field.fieldButton)}
            onKeyDown={(e) => {
              if (busy || open) return
              const letter = isLetter(e)
              if (!letter && !['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) return
              e.preventDefault()
              show(letter ? e.key : '')
            }}
          >
            {chosen?.icon}
            <span className={field.fieldValue} data-empty={!chosen || undefined}>{chosen?.label ?? placeholder}</span>
            <span className={field.fieldGlyph} aria-hidden="true"><ChevronDownIcon size={15} /></span>
          </button>
        </Popover.Trigger>
        <Popover.Portal>
          <Popover.Content
            role={searched ? 'dialog' : 'listbox'}
            aria-label={opened.name || 'Choices'}
            aria-labelledby={named['aria-labelledby']}
            className={classes(menu.popup, styles.list, searched && styles.searched)}
            align="start"
            sideOffset={4}
            collisionPadding={8}
            // A dialog around it takes back what was focused before this.
            onOpenAutoFocus={(e) => {
              e.preventDefault()
              ;(e.target as HTMLElement).querySelector<HTMLElement>(searched ? 'input' : '[data-highlighted]')?.focus()
            }}
          >
            {searched ? (
              <PickerList label={opened.name || 'Choices'} hideLabel options={options.map((o) => ({ ...o, name: o.label }))} selected={[value]} placeholder="Search" typed={opened.letter} tabChooses onLeave={() => setOpen(false)} onChoose={pick} />
            ) : (
              <Options options={options} value={value} typed={opened.letter} onChoose={pick} />
            )}
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
      {/* A form reads and checks the real thing; focus it gets there goes to the field. */}
      {(name || required) && (
        <select className={srOnly.srOnly} name={name} required={required} disabled={disabled} value={chosen ? value : ''} tabIndex={-1} aria-hidden="true" onChange={(e) => choose(e.target.value)} onFocus={() => trigger.current?.focus()}>
          {choices}
        </select>
      )}
    </span>
  )
}

const isLetter = (e: KeyboardEvent) => [...e.key].length === 1 && e.key !== ' ' && !e.ctrlKey && !e.metaKey && !e.altKey

/** How long a pause starts a new word. */
const PAUSE_MS = 700

function Options({ options, value, typed, onChoose }: { options: readonly SelectOption[]; value: string; typed: string; onChoose: (value: string) => void }) {
  const free = options.flatMap((o, i) => (o.disabled ? [] : [i]))
  const match = (text: string, from: number) => {
    // The same letter again goes to the next one that starts with it.
    const same = [...text].every((c) => c === text[0])
    const word = fold(same ? text[0] : text)
    const order = [...options.keys()].map((i) => (from + i + (same ? 1 : 0)) % options.length)
    return order.find((i) => !options[i].disabled && fold(options[i].label).startsWith(word))
  }
  const chosen = options.findIndex((o) => o.value === value && !o.disabled)
  const [wanted, setAt] = useState(() => (typed ? match(typed, chosen) : undefined) ?? chosen)
  // The options may change while the list is open.
  const at = free.includes(wanted) ? wanted : chosen >= 0 ? chosen : free[0] ?? -1
  const current = options[at]?.value
  const list = useRef<HTMLDivElement>(null)
  const word = useRef({ text: typed, at: 0 })
  const id = useId()
  useEffect(() => {
    word.current.at = Date.now()
  }, [])
  // The focus is on the option itself, so every screen reader follows it.
  useEffect(() => {
    list.current?.querySelector<HTMLElement>(`[data-index="${at}"]`)?.focus()
  }, [at, current])

  const onKey = (e: KeyboardEvent) => {
    const now = Date.now()
    const typing = !!word.current.text && now - word.current.at < PAUSE_MS
    const place = free.indexOf(at)
    const go = (to: number) => setAt(free[Math.min(Math.max(to, 0), free.length - 1)] ?? -1)
    if (e.key === 'ArrowDown') go(place + 1)
    else if (e.key === 'ArrowUp') go(place - 1)
    else if (e.key === 'PageDown') go(place + 10)
    else if (e.key === 'PageUp') go(place - 10)
    else if (e.key === 'Home') go(0)
    else if (e.key === 'End') go(free.length - 1)
    else if (e.key === 'Enter' || e.key === 'Tab' || (e.key === ' ' && !typing)) {
      if (at >= 0) onChoose(options[at].value)
    } else if (isLetter(e) || e.key === ' ') {
      word.current = { text: (typing ? word.current.text : '') + e.key, at: now }
      const found = match(word.current.text, at)
      if (found !== undefined) setAt(found)
    } else return
    e.preventDefault()
  }
  return (
    <div ref={list} role="presentation" onKeyDown={onKey}>
      {options.map((o, i) => (
        <div
          key={o.value}
          id={`${id}-${i}`}
          role="option"
          aria-selected={o.value === value}
          aria-disabled={o.disabled || undefined}
          tabIndex={-1}
          data-index={i}
          data-highlighted={i === at ? '' : undefined}
          className={classes(menu.menuItem, styles.option)}
          onPointerMove={() => !o.disabled && i !== at && setAt(i)}
          onClick={() => !o.disabled && onChoose(o.value)}
        >
          {o.icon}
          <span>{o.label}</span>
          {o.value === value && <span className={menu.choiceCheck}><CheckIcon size={14} /></span>}
        </div>
      ))}
    </div>
  )
}
