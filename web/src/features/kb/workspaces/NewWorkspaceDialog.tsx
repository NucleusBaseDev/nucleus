import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useId, useState, type FormEvent } from 'react'
import { ApiError, command, newId, type Workspace } from '../../../data/client'
import { useKbContext } from '../../../data/kbContext'
import { Button, IconButton } from '../../../ui/Button'
import { announce } from '../../../ui/announce'
import { CloseIcon } from '../../../ui/icons'
import dialog from '../../../ui/dialog.module.css'
import field from '../../../ui/field.module.css'

const MAX_NAME = 80

/** What is wrong with a workspace name, checked as you type; duplicates are case-insensitive. */
function workspaceNameProblem(name: string, workspaces: Workspace[]): string | null {
  const n = name.trim()
  if (!n) return 'Give the workspace a name.'
  if ([...n].length > MAX_NAME) return `Names can be up to ${MAX_NAME} characters.`
  if (workspaces.some((w) => w.name.toLowerCase() === n.toLowerCase())) return `${n} is already a workspace here.`
  return null
}

const errorCopy: Record<string, string> = {
  name_taken: 'That name is already a workspace here.',
  name_empty: 'Give the workspace a name.',
  name_long: `Names can be up to ${MAX_NAME} characters.`,
}

/** New workspace: a name, validated in place; the new workspace opens once created. */
export function NewWorkspaceDialog({ onClose }: { onClose: () => void }) {
  const { orgId, org } = useKbContext()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [tried, setTried] = useState(false)
  const [busy, setBusy] = useState(false)
  const [serverError, setServerError] = useState<string | null>(null)
  // One id per dialog: a retry after a lost answer returns the same workspace.
  const [wsId] = useState(newId)
  const [commandId] = useState(newId)
  const nameId = useId()
  const live = workspaceNameProblem(name, org.workspaces)
  // Empty is reported on submit; a taken or long name at once.
  const shown = serverError ?? (tried || (live && name.trim()) ? live : null)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setTried(true)
    if (busy) return
    if (live) {
      announce(live, 'assertive')
      return
    }
    setBusy(true)
    setServerError(null)
    try {
      const res = await command<Workspace>('org.CreateWorkspace', { orgId, workspaceId: wsId, name: name.trim() }, commandId)
      await qc.invalidateQueries({ queryKey: ['org', orgId] })
      announce(`Created workspace ${res.result.name}`)
      onClose()
      void navigate({ to: '/o/$orgId/w/$wsId/today', params: { orgId, wsId: res.result.id } })
    } catch (err) {
      const reason = err instanceof ApiError && typeof err.details?.reason === 'string' ? err.details.reason : ''
      const text = errorCopy[reason] ?? (err instanceof ApiError && err.status === 0 ? 'You’re offline. Try again when the connection is back.' : 'Couldn’t create the workspace. Try again.')
      setServerError(text)
      announce(text, 'assertive')
      setBusy(false)
    }
  }

  return (
    <Dialog.Root open onOpenChange={(o) => !o && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content className={dialog.dialogBox} aria-describedby={`${nameId}-help`} data-testid="new-workspace-dialog">
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>New workspace</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <form onSubmit={(e) => void submit(e)} noValidate>
            <label className={field.fieldLabel} htmlFor={nameId}>
              Name
            </label>
            <input
              id={nameId}
              className={field.fieldInput}
              value={name}
              autoFocus
              readOnly={busy}
              maxLength={200}
              autoComplete="off"
              aria-invalid={!!shown || undefined}
              aria-describedby={`${nameId}-help${shown ? ` ${nameId}-error` : ''}`}
              onChange={(e) => {
                setName(e.target.value)
                setServerError(null)
              }}
              data-testid="workspace-name-input"
            />
            <p className={field.fieldHelp} id={`${nameId}-help`}>
              A workspace has its own projects and knowledge base. Its knowledge base starts off unless {org.name}’s settings turn it on.
            </p>
            {shown && (
              <p className={field.fieldError} id={`${nameId}-error`} data-testid="workspace-name-error">
                {shown}
              </p>
            )}
            <div className={dialog.dialogActions}>
              <Dialog.Close asChild>
                <Button>
                  Cancel
                </Button>
              </Dialog.Close>
              <Button type="submit" kind="main" busy={busy} busyLabel="Creating…" data-testid="create-workspace">
                Create workspace
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
