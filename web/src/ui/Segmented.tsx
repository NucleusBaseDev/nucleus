import type { KeyboardEvent, ReactNode } from 'react'
import { classes } from './classes'
import segmented from './segmented.module.css'

export type Segment<T extends string> = {
  value: T
  /** Its words, or its name when it shows only a glyph. */
  label: string
  icon?: ReactNode
}

/**
 * The segmented control (DESIGN Actions & inputs): one of a few choices, shown
 * as a raised tile. A radio group with one tab stop; the arrow keys move the
 * choice.
 */
export function Segmented<T extends string>({ label, value, segments, onChange, glyphs, className, testId }: {
  /** Names the group. */
  label: string
  value: T
  segments: readonly Segment<T>[]
  onChange: (value: T) => void
  /** Shows only the glyphs. */
  glyphs?: boolean
  /** For its place only. */
  className?: string
  testId?: string
}) {
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key]
    // With a modifier it is the browser's own, such as Back.
    if (!step || e.altKey || e.ctrlKey || e.metaKey) return
    e.preventDefault()
    const at = segments.findIndex((s) => s.value === value)
    const next = segments[(at + step + segments.length) % segments.length]
    onChange(next.value)
    e.currentTarget.querySelector<HTMLButtonElement>(`[data-value="${next.value}"]`)?.focus()
  }
  return (
    <div className={classes(segmented.track, className)} role="radiogroup" aria-label={label} onKeyDown={onKey} data-testid={testId}>
      {segments.map((s) => (
        <button
          key={s.value}
          type="button"
          role="radio"
          className={segmented.segment}
          aria-checked={value === s.value}
          aria-label={glyphs ? s.label : undefined}
          tabIndex={value === s.value ? 0 : -1}
          data-glyph={glyphs || undefined}
          data-value={s.value}
          onClick={() => onChange(s.value)}
        >
          {s.icon}
          {!glyphs && s.label}
        </button>
      ))}
    </div>
  )
}
