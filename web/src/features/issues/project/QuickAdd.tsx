import { useState, type FormEvent, type RefObject } from 'react'
import { titleProblem, type ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'
import { useSingleKeysOn } from '../../../data/preferences'
import { announce } from '../../../ui/announce'
import { PlusIcon } from '../../../ui/icons'
import { useCappedField } from '../../../ui/useCappedField'
import { Kbd } from '../../../ui/Kbd'
import { GroupMark } from '../GroupMark'
import { createIssueIn, type NewIssuePlace } from '../newIssuePlace'
import addField from '../../../ui/addField.module.css'
import styles from './QuickAdd.module.css'

/** The new-issue field: above the list or board, and in the phone's sheet. Enter creates the issue and keeps focus for the next one. */
export function QuickAdd({ ref, project, draft: [title, setTitle], place, onAdded, onLeave }: {
  ref: RefObject<HTMLInputElement | null>
  project: ProjectRow
  /** The unsent title, held by the screen so that closing the sheet or turning the phone keeps it. */
  draft: [string, (title: string) => void]
  /** The board column the next issue goes in, when its + was pressed. */
  place?: NewIssuePlace
  onAdded?: (issueId: string, title: string) => void
  /** The focus left it with nothing typed. */
  onLeave?: () => void
}) {
  const singleKeys = useSingleKeysOn()
  const { orgId } = useKbContext()
  const issues = useIssues()
  const [problem, setProblem] = useState<string | null>(null)
  const capped = useCappedField('title', title, (v) => {
    setTitle(v)
    setProblem(null)
  })
  const message = capped.problem ?? problem
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!title.trim()) return
    const p = titleProblem(title)
    if (p) {
      setProblem(p)
      announce(p, 'assertive')
      return
    }
    onAdded?.(createIssueIn(issues, orgId, project.id, title, place), title.trim())
    setTitle('')
    setProblem(null)
    capped.clear()
    ref.current?.focus()
  }
  return (
    <form noValidate className={addField.field} data-focus-ring="within" onSubmit={submit} data-testid="quick-add-form">
      <PlusIcon size={16} />
      <input
        ref={ref}
        className={addField.input}
        data-focus-ring="none"
        {...capped.props}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && !e.nativeEvent.isComposing) {
            e.preventDefault()
            e.currentTarget.blur()
          }
        }}
        // A window that loses the focus leaves it on the field.
        onBlur={(e) => { if (e.currentTarget !== document.activeElement && !title.trim()) onLeave?.() }}
        placeholder="New issue"
        aria-label={`New issue title, ${place ? place.words : `in ${project.name}`}`}
        aria-keyshortcuts={singleKeys ? 'C' : undefined}
        aria-describedby={message ? 'quick-add-error' : undefined}
        autoComplete="off"
        enterKeyHint="done"
        data-testid="quick-add"
      />
      {place && (
        <span className={styles.place} data-testid="quick-add-place" aria-hidden="true">
          <GroupMark group={place.group} field={place.field} />
          <span>{place.group.name}</span>
        </span>
      )}
      <span className={styles.caps} data-testid="quick-add-caps" aria-hidden="true">
        {singleKeys && <Kbd>C</Kbd>}
        <Kbd>↵</Kbd>
      </span>
      {message && (
        <p className={styles.error} id="quick-add-error" data-testid="quick-add-error">
          {message}
        </p>
      )}
    </form>
  )
}
