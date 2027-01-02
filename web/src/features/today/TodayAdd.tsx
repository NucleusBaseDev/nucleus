import { useId, useState, type FormEvent, type RefObject } from 'react'
import { titleProblem } from '../../data/issues'
import { useIssues } from '../../data/issuesHooks'
import { useKbContext } from '../../data/kbContext'
import { Button } from '../../ui/Button'
import { ProjectPicker } from '../issues'
import type { useAddTargets } from './useAddTargets'
import addField from '../../ui/addField.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './TodayAdd.module.css'

/** The field that adds an issue due today, for the user. */
export function TodayAdd({ targets: { choices, first, undecided }, draft: [title, setTitle], today, input }: {
  targets: ReturnType<typeof useAddTargets>
  /** The title typed so far, held by the screen. */
  draft: [string, (title: string) => void]
  /** The day as the server names it; undefined until it did. */
  today: string | undefined
  input: RefObject<HTMLInputElement | null>
}) {
  const { orgId, org } = useKbContext()
  const issues = useIssues()
  const [projectId, setProjectId] = useState('')
  const [pickerOpen, setPickerOpen] = useState(false)
  const projectDescription = useId()
  const project = choices.find((p) => p.id === projectId) ?? first
  const problem = title.trim() ? titleProblem(title) : null
  // The field keeps its place, so nothing below it moves.
  if (!project) return undecided ? <div className={styles.addPlace} /> : null
  const create = (e: FormEvent) => {
    e.preventDefault()
    if (!title.trim() || problem || !today) return
    issues.createIssue(orgId, project.id, title, undefined, today, project.workspaceId)
    setTitle('')
    input.current?.focus()
  }
  return (
    <>
      <form
        className={`${styles.add} ${addField.field}`}
        data-focus-ring="within"
        onSubmit={create}
        onBlur={(e) => { if (!pickerOpen && !e.currentTarget.contains(e.relatedTarget as Node | null)) setProjectId('') }}
      >
        <span aria-hidden="true" className={styles.plus}>+</span>
        <input
          ref={input}
          data-focus-ring="none"
          aria-label="New issue title, due today"
          aria-describedby={projectDescription}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Escape') e.currentTarget.blur() }}
          placeholder="Add an issue for today"
        />
        <span id={projectDescription} className={srOnly.srOnly}>in {project.name}</span>
        <ProjectPicker orgId={orgId} projects={choices} workspaces={org.workspaces} selected={project} open={pickerOpen} onOpenChange={setPickerOpen} onChoose={setProjectId} onLeave={() => setProjectId('')} titleRef={input} />
        <span className={styles.dueChip}>due today</span>
        <Button type="submit" kind="main" onPointerDown={(e) => e.preventDefault()} unavailable={problem ? 'Not possible now: the reason is below.' : !today ? 'Today’s issues aren’t loaded.' : title.trim() ? undefined : 'Type a title first.'}>Add issue</Button>
      </form>
      {problem && <p role="alert">{problem}</p>}
    </>
  )
}
