import { Link } from '@tanstack/react-router'
import { DropdownMenu } from 'radix-ui'
import { useRef, useState } from 'react'
import { useCan } from '../../data/access'
import { useKbContext } from '../../data/kbContext'
import { useSession } from '../../data/queries'
import { keepMovedFocus } from '../../ui/focus'
import { CheckIcon, SearchIcon, UpDownIcon } from '../../ui/icons'
import { NewWorkspaceDialog } from './workspaces/NewWorkspaceDialog'
import { useWorkspaceGroups } from './workspaces/useWorkspaceGroups'
import { WorkspaceTile } from './workspaces/WorkspaceTile'
import menu from '../../ui/menu.module.css'
import srOnly from '../../ui/srOnly.module.css'
import styles from './WorkspaceMenu.module.css'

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
        <DropdownMenu.Trigger className={styles.contextRow} data-focus-ring="inset" aria-label={`Workspace: ${ws.name} in ${org.name}, switch workspace`} data-testid="context-row">
          <WorkspaceTile className={styles.contextTile} id={ws.id} name={ws.name} size={28} />
          <span className={styles.contextText}>
            <span className={styles.contextOrg} data-testid="context-org">{org.name}</span>
            <span className={styles.contextWorkspace} data-testid="workspace-name">{ws.name}</span>
          </span>
          <UpDownIcon size={15} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className={`${menu.popup} ${styles.switcherMenu}`}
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
              // A chosen dialog takes focus when it opens.
              if (!fn) return keepMovedFocus(e)
              e.preventDefault()
              fn()
            }}
          >
            <label className={styles.findField} data-focus-ring="within">
              <SearchIcon size={14} />
              <span className={srOnly.srOnly}>Find a workspace</span>
              <input
                ref={find}
                data-focus-ring="none"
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
              className={styles.workspaceList}
              data-testid="ctx-list"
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
                  <DropdownMenu.Label className={menu.menuLabel} aria-hidden="true">{g.name}</DropdownMenu.Label>
                  {g.loading && <p className={styles.listNote}>Loading…</p>}
                  {g.failed && <p className={styles.listNote} role="status">Couldn't load workspaces</p>}
                  {g.workspaces.map((w) => (
                    <DropdownMenu.Item key={w.id} className={`${menu.menuItem} ${styles.workspaceItem}`} onPointerLeave={(e) => e.preventDefault()} asChild>
                      <Link to="/o/$orgId/w/$wsId/today" params={{ orgId: g.id, wsId: w.id }} aria-current={w.id === ws.id ? 'true' : undefined}
                        aria-label={g.id === orgId ? w.name : `${w.name} in ${g.name}`}>
                        <WorkspaceTile id={w.id} name={w.name} />
                        <span className={styles.name}>{w.name}</span>
                        {w.id === ws.id && (
                          <span className={styles.check}>
                            <CheckIcon size={15} />
                          </span>
                        )}
                      </Link>
                    </DropdownMenu.Item>
                  ))}
                </DropdownMenu.Group>
              ))}
              {needle && !groups.length && <p className={styles.listNote} role="status">No workspace matches “{filter.trim()}”</p>}
            </div>
            {(admin || createsOrgs) && <DropdownMenu.Separator className={menu.separator} />}
            {admin && (
              <DropdownMenu.Item className={menu.menuItem} onPointerLeave={(e) => e.preventDefault()} data-testid="new-workspace" onSelect={() => (after.current = () => setCreating(true))}>
                <WorkspaceTile id="" name="" dashed />
                <span className={styles.name}>New workspace</span>
              </DropdownMenu.Item>
            )}
            {createsOrgs && (
              <DropdownMenu.Item className={menu.menuItem} onPointerLeave={(e) => e.preventDefault()} asChild>
                <Link to="/new-org" data-testid="new-org">
                  <WorkspaceTile id="" name="" dashed />
                  <span className={styles.name}>New organization</span>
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
