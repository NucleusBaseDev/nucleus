import { useId, useState } from 'react'
import { classes } from '../../ui/classes'
import { nameProblem } from './nameProblem'
import { useUnsaved } from './unsaved'
import field from '../../ui/field.module.css'
import styles from './NameField.module.css'

/**
 * A name edited in place: Enter or leaving saves a change, Escape puts it
 * back. A name that can't be saved stays as typed, with the reason under it.
 * `onSave` answers why it was refused, or null.
 */
export function NameField({ value, label, others, max = 30, onSave }: {
  value: string
  label: string
  others: readonly string[]
  max?: number
  onSave: (name: string) => Promise<string | null>
}) {
  const id = useId()
  const [draft, setDraft] = useState(value)
  const [last, setLast] = useState(value)
  const [saving, setSaving] = useState(false)
  const [problem, setProblem] = useState<{ of: string; why: string } | null>(null)
  // Leaving the field for a link saves it: nothing to ask then.
  useUnsaved(draft !== value && !saving)
  if (value !== last) {
    setLast(value)
    // What is being typed over the old name stays.
    if (draft === last || draft.trim() === value) setDraft(value)
  }
  const restore = () => {
    setDraft(value)
    setProblem(null)
  }
  const commit = async (again: boolean) => {
    const name = draft.trim()
    if (saving || (!again && problem?.of === name)) return
    if (name === value) return restore()
    const why = nameProblem(name, others)
    if (why) return setProblem({ of: name, why })
    setSaving(true)
    const refused = await onSave(name)
    setSaving(false)
    setProblem(refused === null ? null : { of: name, why: refused })
  }
  return (
    <>
      <input
        className={classes(field.fieldInput, styles.name)}
        value={draft}
        maxLength={max}
        aria-label={label}
        aria-invalid={!!problem || undefined}
        aria-describedby={problem ? id : undefined}
        readOnly={saving}
        autoComplete="off"
        onChange={(e) => {
          setDraft(e.target.value)
          setProblem(null)
        }}
        onBlur={() => void commit(false)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault()
            void commit(true)
          } else if (e.key === 'Escape' && (draft !== value || problem)) {
            e.stopPropagation()
            restore()
          }
        }}
      />
      {problem && <p id={id} className={classes(field.fieldError, styles.problem)} role="alert" data-testid="name-problem">{problem.why}</p>}
    </>
  )
}
