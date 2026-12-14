import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { DropdownMenu, Dialog } from 'radix-ui'
import { useId, useRef, useState, type CSSProperties, type FormEvent, type ReactNode } from 'react'
import { useCan } from '../../data/access'
import { ApiError, command, newId, type Workspace } from '../../data/client'
import { useThemeValue } from '../../data/settings'
import { themeTokens, type ContextTheme } from '../../ui/contextTheme'
import { announce } from '../../ui/announce'
import { useHeadingFocus } from '../../ui/focus'
import { CheckIcon, ChevronDownIcon, CloseIcon, PlusIcon } from '../../ui/icons'
import { useKbContext } from './context'

const MAX_NAME = 80

const initial = (name: string) => [...name.trim()][0]?.toUpperCase() ?? 'W'

/**
 * The workspace card (EXPERIENCE Workspace card, FEN-44): the current
 * workspace, opening the switcher: this organization's workspaces with the
 * current one checked, then "New workspace" for organization admins
 * (FEN-55). Choosing a workspace opens its home.
 */
export function WorkspaceMenu({ pages }: { pages?: number }) {
  const { orgId, org, ws } = useKbContext()
  const admin = useCan(orgId, {}, 'admin')
  const theme = useThemeValue({ orgId, workspaceId: ws.id }) as ContextTheme | undefined
  const light = theme && themeTokens(theme, 'light')['--theme-cover']
  const dark = theme && themeTokens(theme, 'dark')['--theme-cover']
  const [creating, setCreating] = useState(false)
  const after = useRef<(() => void) | null>(null)
  return (
    <>
      <DropdownMenu.Root>
        <DropdownMenu.Trigger
          className="ws-card"
          data-light-cover={!!light || undefined}
          data-dark-cover={!!dark || undefined}
          style={{ '--ws-light': light, '--ws-dark': dark } as CSSProperties}
          aria-label={`Workspace: ${ws.name}, switch workspace`} data-testid="workspace-card">
          <span className="ws-logo" aria-hidden="true">
            {initial(ws.name)}
          </span>
          <span className="ws-text">
            <span className="ws-name" data-testid="workspace-name">
              {ws.name}
            </span>
            <span className="ws-meta">
              {pages === undefined ? 'Switch workspace' : `${pages} ${pages === 1 ? 'page' : 'pages'}`}
            </span>
          </span>
          <ChevronDownIcon size={12} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className="menu project-menu"
            align="start"
            sideOffset={4}
            collisionPadding={8}
            data-testid="workspace-menu"
            onCloseAutoFocus={(e) => {
              const fn = after.current
              after.current = null
              if (fn) {
                e.preventDefault()
                fn()
              }
            }}
          >
            <DropdownMenu.Label className="menu-label">Workspaces</DropdownMenu.Label>
            <div className="project-menu-list">
              {org.workspaces.map((w) => (
                <DropdownMenu.Item key={w.id} className="menu-item project-item" asChild>
                  <Link to="/o/$orgId/w/$wsId/today" params={{ orgId, wsId: w.id }} aria-current={w.id === ws.id ? 'true' : undefined}>
                    <WorkspaceTile name={w.name} />
                    <span className="project-item-name">{w.name}</span>
                    {w.id === ws.id && (
                      <span className="project-item-check">
                        <CheckIcon size={14} />
                      </span>
                    )}
                  </Link>
                </DropdownMenu.Item>
              ))}
            </div>
            {admin && (
              <>
                <DropdownMenu.Separator className="menu-sep" />
                <DropdownMenu.Item className="menu-item project-item" data-testid="new-workspace" onSelect={() => (after.current = () => setCreating(true))}>
                  <WorkspaceTile name="" dashed />
                  <span className="project-item-name">New workspace</span>
                  <PlusIcon size={14} />
                </DropdownMenu.Item>
              </>
            )}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      {creating && <NewWorkspaceDialog onClose={() => setCreating(false)} />}
    </>
  )
}

function WorkspaceTile({ name, dashed = false }: { name: string; dashed?: boolean }) {
  return (
    <span className="org-tile" data-dashed={dashed || undefined} style={{ width: 18, height: 18, fontSize: 9 }} aria-hidden="true">
      {dashed ? null : initial(name)}
    </span>
  )
}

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

/** New workspace (FEN-55): a name, validated in place; the new workspace opens once created. */
function NewWorkspaceDialog({ onClose }: { onClose: () => void }) {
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
        <Dialog.Overlay className="sheet-scrim" />
        <Dialog.Content className="dialog" aria-describedby={`${nameId}-help`} data-testid="new-workspace-dialog">
          <div className="dialog-head">
            <Dialog.Title className="dialog-title">New workspace</Dialog.Title>
            <Dialog.Close className="icon-btn" aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <form onSubmit={(e) => void submit(e)} noValidate>
            <label className="field-label" htmlFor={nameId}>
              Name
            </label>
            <input
              id={nameId}
              className="field-input"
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
            <p className="field-help" id={`${nameId}-help`}>
              A workspace has its own projects and knowledge base. Its knowledge base starts off unless {org.name}’s settings turn it on.
            </p>
            {shown && (
              <p className="field-error" id={`${nameId}-error`} data-testid="workspace-name-error">
                {shown}
              </p>
            )}
            <div className="dialog-actions">
              <Dialog.Close className="btn-ghost" type="button">
                Cancel
              </Dialog.Close>
              <button type="submit" className="btn-primary" aria-disabled={busy || undefined} data-testid="create-workspace">
                {busy ? 'Creating…' : 'Create workspace'}
              </button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

/** /o/<orgId>/w/<wsId>: a workspace's home. Its knowledge base's landing, or why there is none. */
export function WorkspaceHome({ landing }: { landing: ReactNode }) {
  const { orgId, ws } = useKbContext()
  const canRead = useCan(orgId, { workspaceId: ws.id, kbId: ws.kbId }, 'read_only')
  if (ws.kbEnabled && canRead) return landing
  return <WorkspaceEmpty />
}

function WorkspaceEmpty() {
  const { ws } = useKbContext()
  const ref = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(ref)
  return (
    <section className="empty-state" data-testid="workspace-home">
      <h1 className="empty-state-title" ref={ref} tabIndex={-1}>
        {ws.name}
      </h1>
      <p className="empty-state-text">
        {ws.kbEnabled ? 'Its projects are in the rail.' : `Knowledge is off for ${ws.name}. Its projects are in the rail; an admin turns Knowledge on in the workspace’s settings.`}
      </p>
    </section>
  )
}
