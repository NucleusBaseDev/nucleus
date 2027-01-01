import type { MouseEvent } from 'react'
import { buttonLook } from './buttonLook'
import { classes } from './classes'
import { ChevronUpIcon } from './icons'
import srOnly from './srOnly.module.css'

/** The pictures the server takes: logos, covers and backgrounds. */
export const IMAGE_TYPES = 'image/png,image/jpeg,image/webp,image/gif,image/avif'

/**
 * A file input drawn as a normal button (DESIGN Actions & inputs → Fields). The
 * browser's input stays, unseen, for keyboards and screen readers.
 */
export function FileButton({ label, text = 'Choose file', accept, disabled, busy, className, 'aria-describedby': describedBy, onChoose }: {
  /** What the file is, for its name: "Logo" gives "Logo: choose file". */
  label: string
  /** What the button says. */
  text?: string
  /** The types of file to offer, as an input's accept. */
  accept?: string
  disabled?: boolean
  /** The file is being sent: dimmed, and a press does nothing. It keeps the focus. */
  busy?: boolean
  /** For its place only. */
  className?: string
  /** What is wrong with the file, or help: an id. */
  'aria-describedby'?: string
  onChoose: (file: File) => void
}) {
  return (
    <label className={classes(buttonLook(), className)} data-focus-ring="within" aria-busy={busy || undefined}>
      <ChevronUpIcon size={15} />
      {text}
      <input
        className={srOnly.srOnly}
        type="file"
        accept={accept}
        aria-label={`${label}: ${text[0].toLowerCase()}${text.slice(1)}`}
        aria-describedby={describedBy}
        aria-disabled={busy || undefined}
        aria-busy={busy || undefined}
        data-focus-ring="none"
        disabled={disabled}
        onClick={busy ? (e: MouseEvent) => e.preventDefault() : undefined}
        onChange={(e) => {
          const file = e.target.files?.[0]
          // The same file can be chosen again.
          e.target.value = ''
          if (file && !busy) onChoose(file)
        }}
      />
    </label>
  )
}
