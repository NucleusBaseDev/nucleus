import { useEffect, useId, useRef } from 'react'
import { Button } from '../../../ui/Button'
import { classes } from '../../../ui/classes'
import { isRepeat } from './isRepeat'
import type { useSendBack } from './useSendBack'
import field from '../../../ui/field.module.css'
import styles from './SendBackForm.module.css'

/** Asks what is missing. ⌘↵ sends, as in the comment box, and Esc cancels; the text stays for the next time. */
export function SendBackForm({ back, onSend, onCancel }: { back: ReturnType<typeof useSendBack>; onSend: () => void; onCancel: () => void }) {
  const { to, text, setText, busy, error } = back
  const id = useId()
  const input = useRef<HTMLTextAreaElement>(null)
  useEffect(() => input.current?.focus({ preventScroll: true }), [])
  return (
    <form
      className={styles.form}
      data-testid="send-back-form"
      onSubmit={(e) => {
        e.preventDefault()
        onSend()
      }}
      onKeyDown={(e) => {
        if (e.nativeEvent.isComposing) return
        if (e.key === 'Escape') onCancel()
        else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) onSend()
        else return
        e.preventDefault()
        e.stopPropagation()
      }}
    >
      <label className={classes(field.fieldLabel, styles.label)} htmlFor={id}>What is missing?</label>
      <textarea
        ref={input}
        id={id}
        className={classes(field.fieldInput, styles.answer)}
        rows={3}
        value={text}
        onChange={(e) => setText(e.target.value)}
        readOnly={busy}
        aria-describedby={`${id}-help`}
        aria-invalid={error ? true : undefined}
      />
      <p className={field.fieldHelp} id={`${id}-help`}>Saved as a comment. The issue goes back to {to?.name}.</p>
      {error && <p className={field.fieldError} role="alert">{error}</p>}
      <div className={styles.buttons}>
        <Button kind="main" type="submit" onClick={(e) => { if (isRepeat(e)) e.preventDefault() }} className={styles.send} busy={busy} busyLabel="Sending…" unavailable={text.trim() ? undefined : 'Write what is missing first.'}>Send back</Button>
        <Button onClick={onCancel} unavailable={busy ? 'Wait until it is sent.' : undefined}>Cancel</Button>
      </div>
    </form>
  )
}
