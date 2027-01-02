import { useLayoutEffect, useRef, useState, type FormEvent, type ReactNode, type RefObject } from 'react'
import { Button } from '../../ui/Button'
import { PlusIcon } from '../../ui/icons'
import { nameProblem } from './nameProblem'
import { useUnsaved } from './unsaved'
import editableRow from './editableRow.module.css'
import field from '../../ui/field.module.css'

/**
 * "New status" under a list: it opens the fields of a new entry in its place.
 * `onAdd` answers why it was refused, or null. Escape or Cancel closes them.
 */
export function NewEntry({ noun, others, button, full, busy, testId, onAdd, children }: {
  /** What is added, such as "status". */
  noun: string
  /** The names it may not repeat. */
  others: readonly string[]
  /** The button, which also takes the focus of a row that goes away. */
  button: RefObject<HTMLButtonElement | null>
  /** Why no more can be added. */
  full?: string
  busy: boolean
  /** The test ids are `new-${testId}`, `new-${testId}-name` and `add-${testId}`. */
  testId: string
  onAdd: (name: string) => Promise<string | null>
  /** What else is chosen for it. */
  children?: ReactNode
}) {
  const [open, setOpen] = useState(false)
  const back = useRef(false)
  useLayoutEffect(() => {
    if (open || !back.current) return
    back.current = false
    button.current?.focus()
  }, [open, button])
  const close = () => {
    back.current = true
    setOpen(false)
  }
  if (open) return <NewFields {...{ noun, others, busy, testId, onAdd, children }} onClose={close} />
  return (
    <Button ref={button} className={editableRow.newButton} unavailable={full} onClick={() => setOpen(true)} data-testid={`new-${testId}`}>
      <PlusIcon size={14} /> New {noun}
    </Button>
  )
}

function NewFields({ noun, others, busy, testId, onAdd, onClose, children }: {
  noun: string
  others: readonly string[]
  busy: boolean
  testId: string
  onAdd: (name: string) => Promise<string | null>
  onClose: () => void
  children?: ReactNode
}) {
  const input = useRef<HTMLInputElement>(null)
  const [name, setName] = useState('')
  const [problem, setProblem] = useState<string | null>(null)
  useUnsaved(!!name.trim())
  useLayoutEffect(() => input.current?.focus(), [])
  const add = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    const why = nameProblem(name.trim(), others) ?? (await onAdd(name.trim()))
    if (why === null) return onClose()
    setProblem(why)
    input.current?.focus()
  }
  return (
    <form className={editableRow.addForm} onSubmit={(e) => void add(e)}
      onKeyDown={(e) => {
        if (e.key === 'Escape' && !e.defaultPrevented) {
          e.stopPropagation()
          onClose()
        }
      }}>
      <input ref={input} className={`${field.fieldInput} ${editableRow.nameInput}`} value={name} maxLength={30} placeholder="Name" aria-label={`New ${noun} name`} autoComplete="off"
        aria-invalid={!!problem || undefined} aria-describedby={problem ? `new-${testId}-problem` : undefined}
        onChange={(e) => {
          setName(e.target.value)
          setProblem(null)
        }} data-testid={`new-${testId}-name`} />
      {children}
      <span className={editableRow.addButtons}>
        <Button type="submit" busy={busy} busyLabel="Adding…" data-testid={`add-${testId}`}>Add</Button>
        <Button kind="quiet" onClick={onClose}>Cancel</Button>
      </span>
      {problem && <p id={`new-${testId}-problem`} className={`${field.fieldError} ${editableRow.addProblem}`} role="alert" data-testid="name-problem">{problem}</p>}
    </form>
  )
}
