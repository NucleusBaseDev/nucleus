import { Slider as Radix } from 'radix-ui'
import { useRef } from 'react'
import { classes } from './classes'
import styles from './Slider.module.css'

export type SliderProps = {
  /** Its name, for screen readers: write it beside the slider too, with the value. */
  label: string
  value: number
  /** Runs for each step of a drag: what saves should wait for more than this. */
  onChange: (value: number) => void
  min?: number
  max?: number
  step?: number
  /** The value in words, such as "24px". */
  valueText?: string
  /** Sends the value with the form it stands in. */
  name?: string
  disabled?: boolean
  /** Its change is being saved: dimmed, and it stays where it is. It keeps the focus. */
  busy?: boolean
  /** For its place only. */
  className?: string
  'aria-describedby'?: string
  'data-testid'?: string
}

/**
 * A number in a range (DESIGN Actions & inputs → Fields). The arrow keys move
 * it a step, Page Up, Page Down and Shift with an arrow ten, Home and End to the ends.
 */
export function Slider({ label, value, onChange, min = 0, max = 100, step = 1, valueText, name, disabled, busy, className, 'aria-describedby': described, 'data-testid': testId }: SliderProps) {
  const before = useRef(value)
  return (
    <Radix.Root
      className={classes(styles.slider, className)}
      value={[value]}
      onValueChange={([next]) => !busy && onChange(next)}
      // A finger that starts on it may turn out to scroll the page: the browser then cancels the press.
      onPointerDown={() => { before.current = value }}
      onPointerCancel={() => { if (!busy && value !== before.current) onChange(before.current) }}
      min={min}
      max={max}
      step={step}
      name={name}
      disabled={disabled}
      data-busy={busy || undefined}
      data-testid={testId}
    >
      <Radix.Track className={styles.track}>
        <Radix.Range className={styles.range} />
      </Radix.Track>
      <Radix.Thumb
        className={styles.thumb}
        aria-label={label}
        aria-valuetext={valueText}
        aria-describedby={described}
        aria-busy={busy || undefined}
        aria-disabled={disabled || busy || undefined}
      />
    </Radix.Root>
  )
}
