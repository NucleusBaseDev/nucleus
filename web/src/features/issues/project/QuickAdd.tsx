import { useState, type FormEvent, type RefObject } from 'react'
import { titleProblem, type ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'
import { useSingleKeysOn } from '../../../data/preferences'
import { announce } from '../../../ui/announce'
import { PlusIcon } from '../../../ui/icons'
import { useCappedField } from '../../../ui/useCappedField'

/** The new-issue field above the list or board. Enter creates the issue and keeps focus for the next one. */
export function QuickAdd({ ref, project }: { ref: RefObject<HTMLInputElement | null>; project: ProjectRow }) {
  const singleKeys = useSingleKeysOn()
  const { orgId } = useKbContext()
  const issues = useIssues()
  const [title, setTitle] = useState('')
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
    issues.createIssue(orgId, project.id, title)
    setTitle('')
    setProblem(null)
    capped.clear()
    ref.current?.focus()
  }
  return (
    <form noValidate className="quick-add" onSubmit={submit} data-testid="quick-add-form">
      <PlusIcon size={16} />
      <input
        ref={ref}
        className="quick-add-input"
        {...capped.props}
        onKeyDown={(e) => {
          if (e.key === 'Escape' && !e.nativeEvent.isComposing) {
            e.preventDefault()
            e.currentTarget.blur()
          }
        }}
        placeholder="New issue"
        aria-label={`New issue title, in ${project.name}`}
        aria-keyshortcuts={singleKeys ? 'C' : undefined}
        aria-describedby={message ? 'quick-add-error' : undefined}
        autoComplete="off"
        enterKeyHint="done"
        data-testid="quick-add"
      />
      <span className="quick-add-caps" aria-hidden="true">
        {singleKeys && <kbd>C</kbd>}
        <kbd>↵</kbd>
      </span>
      {message && (
        <p className="quick-add-error" id="quick-add-error" data-testid="quick-add-error">
          {message}
        </p>
      )}
    </form>
  )
}
