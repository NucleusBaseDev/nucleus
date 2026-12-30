import { useEffect, useRef, useState } from 'react'
import { classes } from '../../ui/classes'
import field from '../../ui/field.module.css'

/** How long typing in the title filter waits before the view follows (FR-47: ≤ 150 ms). */
const TEXT_DEBOUNCE_MS = 120

/** The title filter: the view follows typing after a short pause; the view's own changes (Clear) come back into the field. */
export function TitleFilter({ value, onChange, className, sendOnBlur }: {
  value: string
  onChange: (q: string) => void
  className?: string
  /** Leaving the field sends what the pause still holds, where leaving can also close it. */
  sendOnBlur?: boolean
}) {
  const [text, setText] = useState(value)
  const sent = useRef(value)
  const change = useRef(onChange)
  useEffect(() => {
    change.current = onChange
  })
  useEffect(() => {
    if (value !== sent.current) {
      sent.current = value
      setText(value)
    }
  }, [value])
  const send = (q: string) => {
    if (q === sent.current) return
    sent.current = q
    onChange(q)
  }
  useEffect(() => {
    if (text === sent.current) return
    const t = setTimeout(() => {
      sent.current = text
      change.current(text)
    }, TEXT_DEBOUNCE_MS)
    return () => clearTimeout(t)
  }, [text])
  return (
    <input
      type="search"
      className={classes(field.fieldInput, className)}
      placeholder="Filter by title"
      aria-label="Filter issues by title"
      value={text}
      maxLength={200}
      onChange={(e) => setText(e.target.value)}
      onBlur={sendOnBlur ? () => send(text) : undefined}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && text) {
          e.preventDefault()
          e.stopPropagation()
          setText('')
          send('')
        }
      }}
      autoComplete="off"
      spellCheck={false}
      data-testid="filter-text"
    />
  )
}
