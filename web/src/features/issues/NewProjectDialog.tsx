import { useNavigate } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useEffect, useId, useState, type FormEvent } from 'react'
import { ApiError } from '../../data/client'
import { issuesErrorCopy, prefixProblem, suggestPrefix } from '../../data/issues'
import { useIssues, useIssuesVersion, useOrgProjects } from '../../data/issuesHooks'
import { Button, IconButton } from '../../ui/Button'
import { announce } from '../../ui/announce'
import { CloseIcon } from '../../ui/icons'
import { useKbContext } from '../../data/kbContext'
import { ProjectTile } from '../../ui/ProjectTile'
import dialog from '../../ui/dialog.module.css'
import field from '../../ui/field.module.css'
import styles from './NewProjectDialog.module.css'

/**
 * New project (EXPERIENCE Project dropdown, FR-15): a name and a key
 * prefix, suggested from the name until edited, validated as you type. The
 * prefix never changes after creation, so the dialog says so.
 */
export function NewProjectDialog({ projectId, onClose }: { projectId: string; onClose: (used: boolean) => void }) {
  const { orgId, org, ws } = useKbContext()
  const issues = useIssues()
  useIssuesVersion()
  const navigate = useNavigate()
  const { projects } = useOrgProjects(orgId, org.workspaces)
  const [name, setName] = useState('')
  const [prefix, setPrefix] = useState('')
  const [edited, setEdited] = useState(false)
  const [error, setError] = useState<{ field: 'name' | 'prefix'; text: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const [tried, setTried] = useState(false)
  const nameId = useId()
  const prefixId = useId()
  // Held by the queue on network retries: say so, and let Try again send it now.
  const held = issues.projectCreate(projectId)
  const offline = busy && held.offline
  // A late answer after the dialog is gone neither announces nor navigates.
  useEffect(() => () => issues.forgetProjectCreate(projectId), [issues, projectId])
  // The id is spent once its create is with the queue.
  const close = () => onClose(issues.projectCreate(projectId).queued)

  const shownPrefix = edited ? prefix : suggestPrefix(name)
  const taken = projects.some((p) => p.keyPrefix === shownPrefix)
  const prefixLive = shownPrefix ? (prefixProblem(shownPrefix) ?? (taken ? `${shownPrefix} is already used in ${org.name}.` : null)) : null
  const nameProblem = name.trim() ? ([...name.trim()].length > 200 ? 'Names can be up to 200 characters.' : null) : 'Give the project a name.'
  // A suggestion is checked quietly until it is edited or submitted; a taken prefix shows at once.
  const shownLive = edited || tried || taken ? prefixLive : null
  const prefixError = error?.field === 'prefix' ? error.text : (shownLive ?? (tried && !shownPrefix ? 'Give it a key prefix.' : null))
  const nameError = error?.field === 'name' ? error.text : tried ? nameProblem : null

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (offline) {
      issues.retryNow()
      return
    }
    if (busy || nameProblem || !shownPrefix || prefixLive) {
      announce(nameProblem ?? prefixLive ?? 'Give it a key prefix.', 'assertive')
      return
    }
    setBusy(true)
    setError(null)
    try {
      const p = await issues.createProject(orgId, ws.id, name, shownPrefix, projectId)
      announce(`Created project ${p.name} (${p.keyPrefix})`)
      onClose(true)
      void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: p.keyPrefix } })
    } catch (err) {
      const text = err instanceof ApiError ? issuesErrorCopy(err) : 'Couldn’t create the project. Try again.'
      const reason = err instanceof ApiError ? err.details?.reason : undefined
      setError({ field: typeof reason === 'string' && reason.startsWith('name') ? 'name' : 'prefix', text })
      announce(text, 'assertive')
      setBusy(false)
    }
  }

  return (
    <Dialog.Root open onOpenChange={(o) => !o && close()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content className={dialog.dialogBox} aria-describedby={`${prefixId}-help`} data-testid="new-project-dialog">
          <div className={dialog.dialogHead}>
            <Dialog.Title className={`${dialog.dialogTitle} ${styles.title}`}>
              <ProjectTile projectId={projectId} size={20} /> New project
            </Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <form className={styles.form} onSubmit={(e) => void submit(e)} noValidate>
            <label className={field.fieldLabel} htmlFor={nameId}>
              Name
            </label>
            <input
              id={nameId}
              className={field.fieldInput}
              value={name}
              autoFocus
              readOnly={busy}
              maxLength={400}
              autoComplete="off"
              aria-invalid={!!nameError || undefined}
              aria-describedby={nameError ? `${nameId}-error` : undefined}
              onChange={(e) => {
                setName(e.target.value)
                if (error?.field === 'name') setError(null)
              }}
              data-testid="project-name"
            />
            {nameError && (
              <p className={field.fieldError} id={`${nameId}-error`}>
                {nameError}
              </p>
            )}
            <label className={field.fieldLabel} htmlFor={prefixId}>
              Key prefix
            </label>
            <input
              id={prefixId}
              className={`${field.fieldInput} ${field.monoField}`}
              value={shownPrefix}
              maxLength={10}
              readOnly={busy}
              autoComplete="off"
              spellCheck={false}
              aria-invalid={!!prefixError || undefined}
              aria-describedby={`${prefixId}-help${prefixError ? ` ${prefixId}-error` : ''}`}
              onChange={(e) => {
                setEdited(true)
                setPrefix(e.target.value.toUpperCase().replace(/\s/g, ''))
                if (error?.field === 'prefix') setError(null)
              }}
              data-testid="project-prefix"
            />
            <p className={field.fieldHelp} id={`${prefixId}-help`}>
              Issues get keys like {shownPrefix || 'KEY'}-1. The prefix can’t change later.
            </p>
            {prefixError && (
              <p className={field.fieldError} id={`${prefixId}-error`} data-testid="prefix-error">
                {prefixError}
              </p>
            )}
            {offline && (
              <p className={field.fieldHelp} role="status" data-testid="project-offline">
                Offline — will retry. The project is kept and is created when the connection is back.
              </p>
            )}
            <div className={dialog.dialogActions}>
              <Dialog.Close asChild>
                <Button>
                  Cancel
                </Button>
              </Dialog.Close>
              <Button type="submit" kind="main" busy={busy && !offline} busyLabel="Creating…" data-testid="create-project">
                {offline ? 'Try again' : busy ? 'Creating…' : 'Create project'}
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
