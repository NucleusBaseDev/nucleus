import { useId, type ReactNode } from 'react'
import { classes } from './classes'
import styles from './RadioTiles.module.css'

export type RadioTile<T extends string = string> = {
  value: T
  /** What is drawn. Its words are the name, unless `name` is given. */
  content: ReactNode
  /** The name of a tile that shows no words, such as a color; it also shows on hover. */
  name?: string
  testId?: string
}

/**
 * One of a few choices that are drawn in another way than a list with marks
 * (RadioGroup), such as cards or colors. The whole tile is pressed; one tab
 * stop, and the arrow keys move the choice. The chosen tile has data-checked,
 * for the look that the place gives it.
 */
export function RadioTiles<T extends string>({ label, tiles, value, onChange, name, busy, className, tileClassName, 'aria-describedby': described, 'data-testid': testId }: {
  /** Names the group, for screen readers. */
  label: string
  tiles: readonly RadioTile<T>[]
  value: T
  onChange: (value: T) => void
  /** Sends the value with the form it stands in. */
  name?: string
  /** Its change is being saved: a press does nothing. It keeps the focus. */
  busy?: boolean
  className?: string
  /** The look of a tile. */
  tileClassName?: string
  'aria-describedby'?: string
  'data-testid'?: string
}) {
  const id = useId()
  return (
    <div className={className} role="radiogroup" aria-label={label} aria-describedby={described} data-testid={testId}>
      {tiles.map((t) => (
        <label key={t.value} className={classes(styles.tile, tileClassName)} title={t.name} data-checked={t.value === value || undefined} data-focus-ring="within" data-testid={t.testId}>
          {/* Unseen over the whole tile: a finger that explores the screen finds all of it. */}
          <input
            type="radio"
            className={styles.input}
            name={name ?? id}
            value={t.value}
            checked={t.value === value}
            aria-label={t.name}
            aria-busy={busy || undefined}
            aria-disabled={busy || undefined}
            data-focus-ring="none"
            onChange={() => !busy && onChange(t.value)}
          />
          {t.content}
        </label>
      ))}
    </div>
  )
}
