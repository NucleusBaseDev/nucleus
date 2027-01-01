import { useId, useState, type MouseEvent } from 'react'
import { classes } from './classes'
import field from './field.module.css'
import styles from './ColorField.module.css'

/** #RGB or #RRGGBB, also without the #, as the #rrggbb that is saved. */
function parse(text: string): string | undefined {
  const hex = /^#?([\da-f]{3}|[\da-f]{6})$/i.exec(text.trim())?.[1].toLowerCase()
  return hex && '#' + (hex.length === 3 ? hex.replace(/./g, '$&$&') : hex)
}

export type ColorFieldProps = {
  /** What the color is for, as its name: "Light accent". The swatch is then "Light accent: choose a color". */
  label: string
  /** #rrggbb */
  value: string
  /** Gets #rrggbb: for each move in the browser's color window, and for a typed one when it is whole. */
  onChange: (color: string) => void
  /** The typed field's, for a label's htmlFor. */
  id?: string
  disabled?: boolean
  /** Its change is being saved: dimmed, and it can't be changed. It keeps the focus. */
  busy?: boolean
  /** For its place only. */
  className?: string
  'aria-describedby'?: string
}

/**
 * A color (DESIGN Actions & inputs → Fields): a swatch that opens the browser's
 * own color window, which only the browser can draw, and a field for its hex value.
 */
export function ColorField({ label, value, onChange, id, disabled, busy, className, 'aria-describedby': described }: ColorFieldProps) {
  const problemId = useId()
  const [text, setText] = useState(value.toUpperCase())
  const [last, setLast] = useState(value)
  const [problem, setProblem] = useState(false)
  if (value !== last) {
    setLast(value)
    setProblem(false)
    // What was typed stays as it is when it means this color, and the caret with it.
    if (parse(text) !== value.toLowerCase()) setText(value.toUpperCase())
  }
  const send = (color: string) => {
    if (!busy && color !== value.toLowerCase()) onChange(color)
  }
  const leave = () => {
    const color = parse(text)
    setProblem(!color)
    if (!color) return
    setText(color.toUpperCase())
    send(color)
  }
  const shared = { disabled, 'aria-busy': busy || undefined, 'aria-disabled': busy || undefined }
  return (
    <div className={className}>
      <div className={styles.color}>
        <input
          {...shared}
          type="color"
          className={classes(field.fieldInput, styles.swatch)}
          aria-label={`${label}: choose a color`}
          value={value}
          onClick={busy ? (e: MouseEvent) => e.preventDefault() : undefined}
          onChange={(e) => send(e.target.value.toLowerCase())}
        />
        <input
          {...shared}
          id={id}
          type="text"
          className={classes(field.fieldInput, field.monoField, styles.hex)}
          aria-label={label}
          aria-invalid={problem || undefined}
          aria-describedby={classes(problem && problemId, described) || undefined}
          autoComplete="off"
          spellCheck={false}
          maxLength={20}
          readOnly={busy}
          value={text}
          onChange={(e) => {
            setText(e.target.value)
            setProblem(false)
            const color = parse(e.target.value)
            // Three digits may be the first half of six: they wait until the field is left.
            if (color && e.target.value.trim().length >= 6) send(color)
          }}
          onBlur={leave}
          onKeyDown={(e) => {
            if (e.key === 'Enter') leave()
          }}
        />
      </div>
      {problem && <p className={field.fieldError} id={problemId} role="alert">Use a hex color, such as #0E9F8C. The last one stays until then.</p>}
    </div>
  )
}
