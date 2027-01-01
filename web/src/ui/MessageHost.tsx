import { useCallback, useEffect, useLayoutEffect, useRef } from 'react'
import { Button, IconButton } from './Button'
import { CheckIcon, CloseIcon } from './icons'
import { dismissMessage, useMessage } from './showMessage'
import { popoverOpen } from './shortcuts'
import styles from './MessageHost.module.css'

/**
 * Draws the message of showMessage(), one at a time (DESIGN Feedback). The
 * frame has one (ui/AppFrame.tsx). The bar never takes the focus: F6 goes to it
 * and back, and Esc in it dismisses it. ui/announce.ts says it to screen readers.
 */
export function MessageHost() {
  const message = useMessage()
  const bar = useRef<HTMLElement>(null)
  // Where the focus was before it came here.
  const before = useRef<HTMLElement | null>(null)
  const inside = useRef(false)
  const shown = !!message

  const goBack = useCallback(() => {
    const to = before.current
    if (to?.isConnected) to.focus()
    else document.getElementById('content')?.focus()
  }, [])

  // The button with the focus may go, with the message or with its action.
  useLayoutEffect(() => {
    if (!inside.current || bar.current?.contains(document.activeElement)) return
    const dismiss = bar.current?.querySelector<HTMLElement>('button:last-of-type')
    if (dismiss) dismiss.focus()
    else {
      inside.current = false
      if (document.activeElement === document.body) goBack()
    }
  }, [message, goBack])

  useEffect(() => {
    if (!shown) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'F6' || e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || popoverOpen(e.target)) return
      e.preventDefault()
      if (bar.current?.contains(document.activeElement)) goBack()
      else bar.current?.querySelector('button')?.focus()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [shown, goBack])

  /** Gone, with the focus back where it was if it is in the bar. */
  const close = () => {
    if (bar.current?.contains(document.activeElement)) goBack()
    dismissMessage()
  }
  if (!message) return null
  const { text, action } = message
  return (
    <section
      ref={bar}
      className={styles.message}
      data-message=""
      data-testid="message"
      aria-label="Message"
      onFocus={(e) => {
        if (!inside.current) before.current = e.relatedTarget as HTMLElement | null
        inside.current = true
      }}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) inside.current = false
      }}
      onKeyDown={(e) => {
        if (e.key !== 'Escape') return
        e.preventDefault()
        e.stopPropagation()
        close()
      }}
    >
      <span className={styles.tick} aria-hidden="true"><CheckIcon size={16} /></span>
      <p className={styles.words}>{text}</p>
      {action && (
        <Button kind="quiet" size="small" className={styles.action} onClick={() => {
          close()
          action.run()
        }}>
          {action.label}
        </Button>
      )}
      <IconButton size="small" aria-label="Dismiss" className={styles.dismiss} onClick={close}><CloseIcon size={15} /></IconButton>
    </section>
  )
}
