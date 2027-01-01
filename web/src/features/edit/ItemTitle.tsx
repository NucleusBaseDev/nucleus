import { useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from 'react'
import { titleProblem } from '../../data/issues'
import { nameProblem } from '../../data/kb'
import { announce } from '../../ui/announce'
import { useCappedField } from '../../ui/useCappedField'
import { useSaveOnLeave } from '../../ui/useSaveOnLeave'
import displayTitle from '../../ui/displayTitle.module.css'
import styles from './ItemTitle.module.css'

const KINDS = {
  page: { cap: 'name', check: nameProblem, label: 'Page name', headingId: 'page-title-label', heading: `${styles.heading} ${styles.pageHeading}` },
  issue: { cap: 'title', check: titleProblem, label: 'Issue title', headingId: 'issue-title', heading: `${displayTitle.title} ${styles.heading}` },
} as const

/** A title is one line: pasted line breaks become spaces. */
const oneLine = (v: string) => v.replace(/[\r\n]/g, ' ')

/**
 * The title of a page or issue: plain heading text in read mode; in edit mode
 * a capped field that saves when it is left, when edit mode ends, when the
 * screen or tab goes away or is hidden, and when `commitRef` is called (⌘S).
 * A value the server would refuse is not sent: leaving the field shows why and
 * puts the stored one back; ⌘S shows why and leaves it to be corrected. A
 * title the user has not really changed is never sent, so a newer name stays.
 */
export function ItemTitle({
  kind,
  value,
  editing,
  onSave,
  onRefused,
  commitRef,
  headingRef,
  takeSelect,
  onEnter,
  onTyping,
}: {
  kind: keyof typeof KINDS
  value: string
  editing: boolean
  /** `keepalive`: the tab is closing. */
  onSave: (value: string, opts: { keepalive: boolean }) => void
  /** Subscribes to the server refusing a rename (the value has already reverted). Keep it stable. */
  onRefused: (show: (message: string) => void) => () => void
  commitRef: RefObject<() => void>
  headingRef?: RefObject<HTMLHeadingElement | null>
  /** Asked once on opening: whether to focus the field with its text selected (a new page). */
  takeSelect?: () => boolean
  onEnter: (field: HTMLTextAreaElement) => void
  /** Hears what is typed and not saved yet, null for nothing: the header shows it too. Keep it stable. */
  onTyping?: (typed: string | null) => void
}) {
  const k = KINDS[kind]
  // Only what the user has typed: an untouched field follows the stored value.
  const [draft, setDraft] = useState<string | null>(null)
  const typed = useRef<string | null>(null)
  const [error, setError] = useState<string | null>(null)
  const field = useRef<HTMLTextAreaElement>(null)
  // A just-created page's name stays selected until the user touches the field.
  const keepSelected = useRef(false)
  const stored = useRef({ value, onSave })
  useLayoutEffect(() => {
    stored.current = { value, onSave }
  })
  // What the user's draft is a change to: the title when it began, or a stored one it has since matched.
  const began = useRef(value)
  const keep = (v: string | null) => {
    if (typed.current === null) began.current = stored.current.value
    typed.current = v
    setDraft(v)
  }
  const capped = useCappedField(
    k.cap,
    draft ?? value,
    (v) => {
      keepSelected.current = false
      // Back to the stored value, there is nothing of the user's to save.
      keep(v === value ? null : v)
      setError(null)
    },
    oneLine,
  )

  /** Saves what was typed; `report` shows why it cannot be saved. */
  const commit = useCallback(
    (report: boolean, keepalive = false) => {
      if (typed.current === null) return
      const next = typed.current.trim()
      // No real change: never write over a newer name. The draft is kept, so typing carries on.
      if (next === stored.current.value) began.current = next
      if (next === began.current) return
      const problem = k.check(next)
      if (problem) {
        if (report) {
          setError(problem)
          announce(problem, 'assertive')
        }
        return
      }
      setError(null)
      // Sent: the field follows the stored value again, so this draft never overwrites a refusal or a later change.
      typed.current = null
      setDraft(null)
      stored.current.value = next
      stored.current.onSave(next, { keepalive })
    },
    [k],
  )
  const done = () => {
    commit(true)
    keep(null)
  }

  useEffect(() => {
    commitRef.current = () => commit(true)
  }, [commit, commitRef])
  const saveTyped = useCallback((keepalive: boolean) => commit(false, keepalive), [commit])
  useSaveOnLeave(saveTyped)

  const finish = useRef(() => {})
  useLayoutEffect(() => {
    finish.current = () => {
      done()
      capped.clear()
    }
  })
  // Edit mode ended, whether or not the field was told it lost focus.
  useEffect(() => {
    if (!editing) finish.current()
  }, [editing])

  useEffect(() => {
    if (takeSelect?.()) {
      keepSelected.current = true
      field.current?.focus()
      field.current?.select()
    }
    // Asked when the title opens only.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => onRefused(setError), [onRefused])

  useEffect(() => onTyping?.(draft), [draft, onTyping])

  // The server numbers a new page's name if it is taken ("Untitled 2"): that replaces the
  // field's text, so it is selected again and typing still replaces the whole name.
  useLayoutEffect(() => {
    if (keepSelected.current && field.current === document.activeElement) field.current?.select()
  }, [value])

  const message = capped.problem ?? error
  const errorId = `${kind}-title-error`
  return (
    <>
      <h1
        className={k.heading}
        id={k.headingId}
        ref={headingRef}
        tabIndex={headingRef ? -1 : undefined}
        data-testid={kind === 'issue' ? 'issue-title' : 'page-title'}
      >
        {editing ? (
          <>
            <textarea
              ref={field}
              className={styles.titleInput}
              aria-label={k.label}
              rows={1}
              aria-describedby={message ? errorId : undefined}
              {...capped.props}
              onBlur={() => {
                keepSelected.current = false
                done()
              }}
              onPointerDown={() => {
                keepSelected.current = false
              }}
              onKeyDown={(e) => {
                keepSelected.current = false
                if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                  e.preventDefault()
                  onEnter(e.currentTarget)
                }
              }}
            />
            <span className={styles.titleSizer} aria-hidden="true">
              {(draft ?? value) || ' '}
            </span>
          </>
        ) : (
          <span className={styles.titleText}>{value}</span>
        )}
      </h1>
      {message && (
        <p className={styles.titleProblem} id={errorId} data-testid="title-error">
          {message}
        </p>
      )}
    </>
  )
}
