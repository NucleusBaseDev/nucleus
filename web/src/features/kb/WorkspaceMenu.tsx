import { Link } from '@tanstack/react-router'
import { DropdownMenu } from 'radix-ui'
import { useRef, useState } from 'react'
import { useCan } from '../../data/access'
import { useKbContext } from '../../data/kbContext'
import { useSession } from '../../data/queries'
import { CheckIcon, SearchIcon, UpDownIcon } from '../../ui/icons'
import { NewWorkspaceDialog } from './workspaces/NewWorkspaceDialog'
import { useWorkspaceGroups } from './workspaces/useWorkspaceGroups'
import { WorkspaceTile } from './workspaces/WorkspaceTile'

/**
 * The rail's context row and switcher (EXPERIENCE Context switcher):
 * the workspace tile, the organization in small caps over the workspace name,
 * and an up-and-down chevron. Its menu finds a workspace by name and lists
 * the workspaces of every organization the user belongs to, grouped under
 * their organization, the current one checked; then "New workspace"
 * (organization admins) and "New organization" (create-organization
 * permission, FR-11). Choosing a workspace opens its Today.
 */
export function ContextSwitcher() {
  const { orgId, org, ws } = useKbContext()
  const admin = useCan(orgId, {}, 'admin')
  const session = useSession()
  // Root and holders of the create-organization permission (FR-11).
  const createsOrgs = !!(session.data?.user?.root || session.data?.user?.createsOrgs)
  const [open, setOpen] = useState(false)
  const [filter, setFilter] = useState('')
  const needle = filter.trim().toLowerCase()
  const groups = useWorkspaceGroups(open, needle)
  const [creating, setCreating] = useState(false)
  const after = useRef<(() => void) | null>(null)
  const find = useRef<HTMLInputElement>(null)
  const list = useRef<HTMLDivElement>(null)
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
