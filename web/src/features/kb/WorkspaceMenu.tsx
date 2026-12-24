import { useQueries, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { DropdownMenu, Dialog } from 'radix-ui'
import { useId, useMemo, useRef, useState, type CSSProperties, type FormEvent, type ReactNode } from 'react'
import { useCan } from '../../data/access'
import { ApiError, command, newId, type Workspace } from '../../data/client'
import { orgQuery, useOrgs, useSession } from '../../data/queries'
import { announce } from '../../ui/announce'
import { useHeadingFocus } from '../../ui/focus'
import { CheckIcon, CloseIcon, PlusIcon, SearchIcon, UpDownIcon } from '../../ui/icons'
import { paletteOf } from '../../ui/paletteOf'
import { useKbContext } from '../../data/kbContext'

const MAX_NAME = 80

const initial = (name: string) => [...name.trim()][0]?.toUpperCase() ?? 'W'

/**
 * The rail's context row and switcher (FEN-176, EXPERIENCE Context switcher):
 * the workspace tile, the organization in small caps over the workspace name,
 * and an up-and-down chevron. Its menu finds a workspace by name and lists
 * the workspaces of every organization the user belongs to, grouped under
 * their organization, the current one checked; then "New workspace"
 * (organization admins, FEN-55) and "New organization" (create-organization
 * permission, FR-11). Choosing a workspace opens its Today.
 */
export function ContextSwitcher() {
  const { orgId, org, ws } = useKbContext()
  const admin = useCan(orgId, {}, 'admin')
  const session = useSession()
  // Root and holders of the create-organization permission (FR-11).
  const createsOrgs = !!(session.data?.user?.root || session.data?.user?.createsOrgs)
  const orgList = useOrgs().data
  // Every organization the user belongs to, the current one from its loaded detail.
  const others = useMemo(() => (orgList ?? []).filter((o) => o.id !== orgId), [orgList, orgId])
  const [open, setOpen] = useState(false)
  // Other organizations' workspaces load once the menu opens.
  const details = useQueries({ queries: others.map((o) => ({ ...orgQuery(o.id), enabled: open })) })
  const [filter, setFilter] = useState('')
  const [creating, setCreating] = useState(false)
  const after = useRef<(() => void) | null>(null)
  const find = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const needle = filter.trim().toLowerCase()
  const order = orgList?.length ? orgList : [{ id: orgId, name: org.name }]
  const groups = order.map((o) => {
    const q = o.id === orgId ? undefined : details[others.findIndex((x) => x.id === o.id)]
    const detail = o.id === orgId ? org : q?.data
    const workspaces = (detail?.workspaces ?? []).filter((w) => !needle || w.name.toLowerCase().includes(needle))
    return { id: o.id, name: detail?.name ?? o.name, workspaces, loading: !detail && !q?.isError, failed: !detail && !!q?.isError }
  }).filter((g) => g.workspaces.length || (!needle && (g.loading || g.failed)))
  const items = () => [...(list.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])]
  return (
    <>
      <DropdownMenu.Root open={open} onOpenChange={(o) => {
        setOpen(o)
        if (!o) setFilter('')
      }}>
        <DropdownMenu.Trigger className="ctx-row" aria-label={`Workspace: ${ws.name} in ${org.name}, switch workspace`} data-testid="context-row">
          <WorkspaceTile id={ws.id} name={ws.name} size={28} />
          <span className="ctx-text">
            <span className="ctx-org" data-testid="context-org">{org.name}</span>
            <span className="ctx-ws" data-testid="workspace-name">{ws.name}</span>
          </span>
          <UpDownIcon size={15} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className="menu ctx-menu"
            align="start"
            sideOffset={4}
            collisionPadding={8}
            data-testid="workspace-menu"
            // Typing goes to the field, so the menu's own type-ahead stays out of it.
            // Radix focuses the item under the pointer on pointer move. Keep the
            // find field focused until the user chooses an item or moves by keyboard.
            onPointerMoveCapture={(e) => {
              if (document.activeElement === find.current) e.stopPropagation()
            }}
            onFocus={(e) => {
              if (e.target === e.currentTarget) {
                e.preventDefault()
                find.current?.focus()
              }
            }}
            onCloseAutoFocus={(e) => {
              const fn = after.current
              after.current = null
              if (fn) {
                e.preventDefault()
                fn()
              }
            }}
          >
            <label className="ctx-find">
              <SearchIcon size={14} />
              <span className="sr-only">Find a workspace</span>
              <input
                ref={find}
                value={filter}
                placeholder="Find a workspace"
                autoComplete="off"
                data-testid="workspace-find"
                onChange={(e) => setFilter(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'ArrowDown' || (e.key === 'Enter' && filter)) {
                    e.preventDefault()
                    const first = items()[0]
                    if (e.key === 'Enter') first?.click()
                    else first?.focus()
                  }
                  // Esc closes the menu (Radix); Tab stays in the menu; everything else is typing.
                  if (e.key !== 'Escape' && e.key !== 'Tab') e.stopPropagation()
                }}
              />
            </label>
            <div
              className="ctx-list"
              ref={list}
              onKeyDown={(e) => {
                if (e.key === 'ArrowUp' && items()[0] === document.activeElement) {
                  e.preventDefault()
                  e.stopPropagation()
                  find.current?.focus()
                }
              }}
            >
              {groups.map((g) => (
                <DropdownMenu.Group key={g.id} aria-label={g.name}>
                  <DropdownMenu.Label className="menu-label ctx-group" aria-hidden="true">{g.name}</DropdownMenu.Label>
                  {g.loading && <p className="ctx-note">Loading…</p>}
                  {g.failed && <p className="ctx-note" role="status">Couldn't load workspaces</p>}
                  {g.workspaces.map((w) => (
                    <DropdownMenu.Item key={w.id} className="menu-item ctx-item" onPointerLeave={(e) => e.preventDefault()} asChild>
                      <Link to="/o/$orgId/w/$wsId/today" params={{ orgId: g.id, wsId: w.id }} aria-current={w.id === ws.id ? 'true' : undefined}
                        aria-label={g.id === orgId ? w.name : `${w.name} in ${g.name}`}>
                        <WorkspaceTile id={w.id} name={w.name} />
                        <span className="project-item-name">{w.name}</span>
                        {w.id === ws.id && (
                          <span className="project-item-check">
                            <CheckIcon size={15} />
                          </span>
                        )}
                      </Link>
                    </DropdownMenu.Item>
                  ))}
                </DropdownMenu.Group>
              ))}
              {needle && !groups.length && <p className="ctx-note" role="status">No workspace matches “{filter.trim()}”</p>}
            </div>
            {(admin || createsOrgs) && <DropdownMenu.Separator className="menu-sep" />}
            {admin && (
              <DropdownMenu.Item className="menu-item ctx-item ctx-new" onPointerLeave={(e) => e.preventDefault()} data-testid="new-workspace" onSelect={() => (after.current = () => setCreating(true))}>
                <WorkspaceTile id="" name="" dashed />
                <span className="project-item-name">New workspace</span>
              </DropdownMenu.Item>
            )}
            {createsOrgs && (
              <DropdownMenu.Item className="menu-item ctx-item ctx-new" onPointerLeave={(e) => e.preventDefault()} asChild>
                <Link to="/new-org" data-testid="new-org">
                  <WorkspaceTile id="" name="" dashed />
                  <span className="project-item-name">New organization</span>
                </Link>
              </DropdownMenu.Item>
            )}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      {creating && <NewWorkspaceDialog onClose={() => setCreating(false)} />}
    </>
  )
}

/** A workspace's tile: its initial in white on its palette color; dashed (with a plus) for the "New" rows. */
function WorkspaceTile({ id, name, size = 22, dashed = false }: { id: string; name: string; size?: number; dashed?: boolean }) {
  const style = { width: size, height: size, fontSize: Math.round(size * 0.46), '--wc': dashed ? undefined : `var(--palette-${paletteOf(id)})` } as CSSProperties
  return (
    <span className="ws-tile" data-dashed={dashed || undefined} style={style} aria-hidden="true">
      {dashed ? <PlusIcon size={12} /> : initial(name)}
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
