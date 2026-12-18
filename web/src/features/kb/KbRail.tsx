import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useRouterState } from '@tanstack/react-router'
import { DropdownMenu, Slot } from 'radix-ui'
import { useEffect, useRef, useState } from 'react'
import { atLeast, roleFor, useAccess, useCan } from '../../data/access'
import { useOrgProjects } from '../../data/issuesHooks'
import { useCurrentPrefix } from '../issues/route'
import { useKb, useKbTree, useKbVersion } from '../../data/kbHooks'
import { signOut, useOrgs, useSession } from '../../data/queries'
import { useActiveTokenCount } from '../../data/tokens'
import { announce } from '../../ui/announce'
import { requestHeadingFocus } from '../../ui/focus'
import { ActivityIcon, CheckIcon, ChevronDownIcon, ChevronRightIcon, KeyIcon, MoreIcon, PlusIcon, SignOutIcon, TrashIcon } from '../../ui/icons'
import { Lockup } from '../../ui/Logo'
import { AccountSheet, AppearanceMenu, RailThemeButton } from '../../ui/AccountAppearance'
import { ActivityNav } from '../activity/ActivityNav'
import { openPalette } from '../palette/state'
import { SearchNav } from '../search/SearchNav'
import { ProjectDropdown } from '../issues/ProjectDropdown'
import { useKbActions, useKbContext } from './context'
import { KbTree } from './KbTree'
import { PurposeDialog } from './PurposeDialog'
import { TemplatePicker } from './TemplatePicker'
import { WorkspaceMenu } from './WorkspaceMenu'
import { updateTreeUi, useTreeUi } from './treeUi'

/** The floating rail (DESIGN Frame & navigation): left-aligned lockup (a link to Today), org dropdown below it, workspace card, Knowledge with the tree, footer. */
export function KbRail() {
  const { orgId, org, ws } = useKbContext()
  const root = useSession().data?.user?.root
  const scope = { workspaceId: ws.id, kbId: ws.kbId }
  // Knowledge shows only to those who may read it (a project-only grant does not reach it).
  const canRead = useCan(orgId, scope, 'read_only')
  const canEdit = useCan(orgId, scope)
  const { model } = useKbTree(orgId, ws.kbEnabled && canRead ? ws.id : undefined)
  const ui = useTreeUi(orgId)
  const actions = useKbActions(model)
  const pageId = useRouterState({ select: (s) => (s.location.pathname.match(/\/page\/([^/]+)/) ?? [])[1] })
  const onToday = useRouterState({ select: (s) => s.location.pathname.endsWith('/today') || s.location.pathname.replace(/\/$/, '') === `/o/${orgId}` })
  const pages = model?.pages.size ?? 0
  const after = useRef<(() => void) | null>(null)
  const kb = useKb()
  useKbVersion()
  const homeId = model?.homeId
  // Home's purpose (FR-35): shown to every reader, edited from Home's "⋯" menu.
  const purpose = homeId ? (model?.folders.get(homeId)?.purpose ?? '') : ''
  const [editingPurpose, setEditingPurpose] = useState(false)
  const [picking, setPicking] = useState(false)
  // Kept with the Home it is about: another workspace's Home shows none.
  const [homeRefusal, setHomeError] = useState<{ homeId: string; message: string } | null>(null)
  const homeError = homeRefusal && homeRefusal.homeId === homeId ? homeRefusal.message : null
  const homeMore = useRef<HTMLButtonElement>(null)
  const addBtn = useRef<HTMLButtonElement>(null)
  const homeFailed = homeId ? kb.failedFor(homeId) : undefined
  // The tree leaves Home's refusals to the rail.
  useEffect(() => {
    return kb.onEvent((e) => {
        if (e.kind !== 'rejected' || e.orgId !== orgId || e.id !== homeId) return
        setHomeError({ homeId: e.id, message: e.message })
        announce(`Couldn’t save the purpose of Home. ${e.message}`, 'assertive')
      })
  }, [kb, orgId, homeId])
  // "New page" in Home: the picker when the workspace has templates (FR-36).
  const newHomePage = () => {
    if (!model) return
    if (actions.templates().length) setPicking(true)
    else actions.newPage(model.homeId)
  }

  return (
    <>
      <div className="rail-head">
        {/* The lockup opens Today of this workspace (FEN-167); it looks the same as before. */}
        <Link className="brand" to="/o/$orgId/w/$wsId/today" params={{ orgId, wsId: ws.id }} aria-label="Today" data-testid="rail-logo" onClick={requestHeadingFocus}>
          <Lockup size={36} />
        </Link>
        <OrgPill orgId={orgId} name={org.name} />
      </div>

      <WorkspaceMenu pages={pages} />

      <ProjectDropdown />

      <div className="nav-row"><Link className="nav-item" to="/o/$orgId/w/$wsId/today" params={{ orgId, wsId: ws.id }} aria-current={onToday ? 'page' : undefined} onClick={requestHeadingFocus}>Today</Link></div>

      <SearchNav />

      <ActivityNav />

      {root && (
        <div className="nav-row">
          <Link className="nav-item" to="/audit" search={{ org: orgId }} onClick={requestHeadingFocus}>Audit log</Link>
        </div>
      )}

      {canRead && <section className="kb-section" aria-label="Knowledge">
        <div className="kb-head">
          <button
            type="button"
            className="kb-head-toggle"
            aria-expanded={!ui.collapsed}
            aria-label={`Knowledge — ${ui.collapsed ? 'expand' : 'collapse'}`}
            onClick={() => updateTreeUi(orgId, (s) => ({ collapsed: !s.collapsed }))}
          >
            {ui.collapsed ? <ChevronRightIcon size={12} /> : <ChevronDownIcon size={12} />}
            <span>Knowledge</span>
          </button>
          {model && canEdit && (
            <span className="kb-head-actions">
            <DropdownMenu.Root>
              <DropdownMenu.Trigger className="tree-more" aria-label="More actions for Home" ref={homeMore}>
                <MoreIcon size={14} />
              </DropdownMenu.Trigger>
              <DropdownMenu.Portal>
                <DropdownMenu.Content
                  className="menu"
                  align="end"
                  sideOffset={4}
                  onCloseAutoFocus={(e) => {
                    const fn = after.current
                    after.current = null
                    if (fn) {
                      e.preventDefault()
                      fn()
                    }
                  }}
                >
                  <DropdownMenu.Item className="menu-item" onSelect={() => (after.current = () => setEditingPurpose(true))}>
                    Edit purpose…
                  </DropdownMenu.Item>
                </DropdownMenu.Content>
              </DropdownMenu.Portal>
            </DropdownMenu.Root>
            <DropdownMenu.Root>
              <DropdownMenu.Trigger className="kb-add" aria-label="New in Knowledge" ref={addBtn}>
                <PlusIcon size={13} />
              </DropdownMenu.Trigger>
              <DropdownMenu.Portal>
                <DropdownMenu.Content
                  className="menu"
                  align="end"
                  sideOffset={4}
                  // The chosen action runs once the menu has closed, so the rename field or page title keeps focus.
                  onCloseAutoFocus={(e) => {
                    const fn = after.current
                    after.current = null
                    if (fn) {
                      e.preventDefault()
                      fn()
                    }
                  }}
                >
                  <DropdownMenu.Item className="menu-item" onSelect={() => (after.current = newHomePage)}>
                    New page
                  </DropdownMenu.Item>
                  <DropdownMenu.Item className="menu-item" onSelect={() => (after.current = () => actions.newFolder(model.homeId))}>
                    New folder
                  </DropdownMenu.Item>
                </DropdownMenu.Content>
              </DropdownMenu.Portal>
            </DropdownMenu.Root>
            </span>
          )}
        </div>
        {purpose && !ui.collapsed && (
          <p className="kb-purpose" data-testid="home-purpose">
            {purpose}
          </p>
        )}
        {(homeError || homeFailed) && (
          <div className="tree-note tree-failed kb-purpose-failed" data-testid="home-purpose-error">
            <span>Couldn’t save the purpose of Home.{homeError ? ` ${homeError}` : ''}</span>
            {homeFailed && (
              <>
                <button type="button" className="tree-note-btn" onClick={() => (setHomeError(null), kb.retry(homeFailed.commandId))}>
                  Retry
                </button>
                <button type="button" className="tree-note-btn" onClick={() => (setHomeError(null), kb.discard(homeFailed.commandId))}>
                  Discard
                </button>
              </>
            )}
            {!homeFailed && (
              <button type="button" className="tree-note-btn" onClick={() => setHomeError(null)}>
                Dismiss
              </button>
            )}
          </div>
        )}
        {editingPurpose && model && (
          <PurposeDialog
            name="Home"
            purpose={purpose}
            onClose={() => {
              setEditingPurpose(false)
              requestAnimationFrame(() => homeMore.current?.focus())
            }}
            onSave={(next) => {
              setHomeError(null)
              kb.setFolderPurpose(orgId, model.homeId, next)
              announce(next ? 'Saved the purpose of Home' : 'Cleared the purpose of Home')
            }}
          />
        )}
        {picking && model && (
          <TemplatePicker
            folder="Home"
            templates={actions.templates()}
            onPick={(t) => {
              setPicking(false)
              if (t) actions.newPageFrom(model.homeId, t)
              else actions.newPage(model.homeId)
            }}
            onClose={() => {
              setPicking(false)
              requestAnimationFrame(() => addBtn.current?.focus())
            }}
          />
        )}
        {!ui.collapsed && (
          <div className="kb-tree-scroll">
            {!ws.kbEnabled ? (
              <p className="kb-empty">Knowledge is off</p>
            ) : model ? (
              model.children(model.homeId).length ? (
                <KbTree model={model} activePageId={pageId} />
              ) : (
                <div className="kb-empty" data-testid="rail-home-empty">
                  <p className="kb-empty-title">Home is empty</p>
                  <p className="kb-empty-text">{canEdit ? 'Add a page or folder with + above.' : 'Pages and folders added to Home show up here.'}</p>
                  {canEdit && (
                    <button type="button" className="tree-note-btn kb-empty-action" onClick={newHomePage}>
                      <PlusIcon size={13} /> New page
                    </button>
                  )}
                </div>
              )
            ) : (
              <p className="kb-empty">Loading…</p>
            )}
          </div>
        )}
      </section>}

      <WorkspaceAccount />
    </>
  )
}

/** The organization dropdown, built like the project dropdown: tile, a soft "Organization" caption over the name, and chevron on a raised card; its menu lists the user's organizations, current one checked. */
function OrgPill({ orgId, name }: { orgId: string; name: string }) {
  const orgs = useOrgs()
  const session = useSession()
  // Root and holders of the create-organization permission (FR-11).
  const creates = !!(session.data?.user?.root || session.data?.user?.createsOrgs)
  const orgList = orgs.data ?? []
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger className="org-pill" aria-label={`Organization: ${name}, switch organization`} data-testid="org-pill">
        <OrgTile name={name} />
        <span className="org-text">
          <span className="org-caption" aria-hidden="true">Organization</span>
          <span className="org-name">{name}</span>
        </span>
        <ChevronDownIcon size={12} />
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content className="menu project-menu" align="start" sideOffset={4} collisionPadding={8}>
          <DropdownMenu.Label className="menu-label">Organizations</DropdownMenu.Label>
          <div className="project-menu-list">
            {orgList.map((o) => (
              <DropdownMenu.Item key={o.id} className="menu-item project-item" asChild>
                <Link to="/o/$orgId" params={{ orgId: o.id }} aria-current={o.id === orgId ? 'true' : undefined}>
                  <OrgTile name={o.name} size={18} />
                  <span className="project-item-name">{o.name}</span>
                  {o.id === orgId && (
                    <span className="project-item-check">
                      <CheckIcon size={14} />
                    </span>
                  )}
                </Link>
              </DropdownMenu.Item>
            ))}
          </div>
          {creates && orgList.length > 0 && <DropdownMenu.Separator className="menu-sep" />}
          {creates && (
            <DropdownMenu.Item className="menu-item project-item" asChild>
              <Link to="/new-org">
                <OrgTile name="" size={18} dashed />
                <span className="project-item-name">New organization</span>
                <PlusIcon size={14} />
              </Link>
            </DropdownMenu.Item>
          )}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}

/** An organization's tile: its initial on the accent wash, the project tile's shape; dashed for "New organization". */
function OrgTile({ name, size = 22, dashed = false }: { name: string; size?: number; dashed?: boolean }) {
  return (
    <span className="org-tile" data-dashed={dashed || undefined} style={{ width: size, height: size, fontSize: Math.round(size * 0.5) }} aria-hidden="true">
      {dashed ? null : [...name.trim()][0]?.toUpperCase()}
    </span>
  )
}

export function WorkspaceAccount({ sheet = false }: { sheet?: boolean }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const user = useSession().data?.user
  const { orgId } = useKbContext()
  const activeTokens = useActiveTokenCount()
  // Members: those who administer this organization or something in it. Users: root and admins.
  const access = useAccess(user?.root ? undefined : orgId)
  const administers = !!user?.root || (!!access.data && (atLeast(access.data.role, 'admin') || access.data.grants.some((g) => g.role === 'admin')))
  const entry = useRouterState({ select: (s) => s.location.state.__TSR_key ?? s.location.pathname })
  const onTokensScreen = useRouterState({ select: (s) => /^\/settings\/tokens\/?$/.test(s.location.pathname) })
  // Level settings for the current context (FR-19): the levels the user can read.
  const { org, ws } = useKbContext()
  const { projects } = useOrgProjects(orgId, org.workspaces)
  const prefix = useCurrentPrefix()
  const project = prefix ? projects.find((p) => p.workspaceId === ws.id && p.keyPrefix === prefix) : undefined
  const reads = (scope: Parameters<typeof roleFor>[1]) => !!user?.root || (!!access.data && atLeast(roleFor(access.data, scope), 'read_only'))
  const canOpenTrash = !!user?.root || atLeast(roleFor(access.data, { workspaceId: ws.id, kbId: ws.kbId }), 'editor') ||
    projects.some((p) => p.workspaceId === ws.id && atLeast(roleFor(access.data, { projectId: p.id }), 'editor'))
  const readsOrg = reads({})
  const readsWs = reads({ workspaceId: ws.id })
  const readsProject = !!project && reads({ workspaceId: ws.id, projectId: project.id })
  const Item = sheet ? Slot.Root : DropdownMenu.Item
  // A destination chosen in the avatar menu takes focus (its h1), not the avatar.
  const leaving = useRef(false)
  const leave = (e: { button: number; metaKey: boolean; ctrlKey: boolean; shiftKey: boolean; altKey: boolean }) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    leaving.current = true
    requestHeadingFocus()
  }
  const onSignOut = async () => {
    try {
      await signOut(qc)
      void navigate({ to: '/login' })
    } catch {
      announce('Couldn’t sign out. Try again.', 'assertive')
    }
  }
  if (!user) return null
  const itemProps = sheet ? {} : { asChild: true }
  const personal = (
    <>
      <Item
        className="menu-item"
        {...itemProps}
        onClick={onTokensScreen ? undefined : leave}
      >
        <Link to="/settings/tokens" search={{ org: orgId }} aria-label={activeTokens === undefined ? 'Access tokens' : `Access tokens (${activeTokens})`}>
          <KeyIcon size={15} /> Access tokens
          {activeTokens !== undefined && (
            <span className="menu-count" data-testid="token-count">
              {activeTokens}
            </span>
          )}
        </Link>
      </Item>
      <Item className="menu-item" {...itemProps} onClick={leave}>
        <Link to="/settings/accessibility" search={{ org: orgId }}>Accessibility</Link>
      </Item>
      <Item className="menu-item" {...itemProps} onClick={leave}>
        <Link to="/settings/password" search={{ org: orgId }} data-testid="menu-password">Password</Link>
      </Item>
    </>
  )
  const settings = (
    <>
      {user.root && (
        <Item className="menu-item" {...itemProps} onClick={leave}>
          <Link to="/settings/level" search={{ org: orgId, level: 'instance' }} data-testid="menu-settings-instance">Instance</Link>
        </Item>
      )}
      {readsOrg && (
        <Item className="menu-item" {...itemProps} onClick={leave}>
          <Link to="/settings/level" search={{ org: orgId, level: 'org' }} data-testid="menu-settings-org">Organization</Link>
        </Item>
      )}
      {readsWs && (
        <Item className="menu-item" {...itemProps} onClick={leave}>
          <Link to="/settings/level" search={{ org: orgId, level: 'workspace', id: ws.id }} data-testid="menu-settings-workspace">Workspace</Link>
        </Item>
      )}
      {project && readsProject && (
        <Item className="menu-item" {...itemProps} onClick={leave}>
          <Link to="/settings/level" search={{ org: orgId, level: 'project', id: project.id }} data-testid="menu-settings-project">Project {project.keyPrefix}</Link>
        </Item>
      )}
      {administers && (
        <Item className="menu-item" {...itemProps} onClick={leave}>
          <Link to="/settings/members" search={{ org: orgId }}>Members</Link>
        </Item>
      )}
      {(user.root || user.managesUsers) && (
        <Item className="menu-item" {...itemProps} onClick={leave}>
          <Link to="/settings/users" search={{ org: orgId }}>Users</Link>
        </Item>
      )}
    </>
  )
  if (sheet) {
    return (
      <AccountSheet entry={entry} openPalette={openPalette} footer={
        <button type="button" className="menu-item safe-mode" onClick={() => void onSignOut()}>
          <SignOutIcon size={15} /> Sign out
        </button>
      }>
        <div className="menu-label">Switch</div>
        <OrgPill orgId={orgId} name={org.name} />
        <WorkspaceMenu />
        <Link className="menu-item" to="/o/$orgId/w/$wsId/activity" params={{ orgId, wsId: ws.id }} onClick={leave}>
          <ActivityIcon size={16} /> Activity
        </Link>
        {canOpenTrash && (
          <Link className="menu-item" to="/o/$orgId/w/$wsId/trash" params={{ orgId, wsId: ws.id }} onClick={leave}>
            <TrashIcon size={16} /> Trash
          </Link>
        )}
        {user.root && <Link className="menu-item" to="/audit" search={{ org: orgId }} onClick={leave}>Audit log</Link>}
        {(readsOrg || readsWs || readsProject || administers || user.managesUsers) && (
          <>
            <div className="menu-label">Settings</div>
            {settings}
          </>
        )}
        <div className="menu-label">Personal</div>
        {personal}
      </AccountSheet>
    )
  }
  return (
    <div className="rail-foot">
      {canOpenTrash && (
        <Link className="icon-btn" to="/o/$orgId/w/$wsId/trash" params={{ orgId, wsId: ws.id }}
          aria-label="Workspace trash" title="Workspace trash" onClick={requestHeadingFocus}>
          <TrashIcon size={16} />
        </Link>
      )}
      <RailThemeButton />
      {user && (
        <DropdownMenu.Root>
          <DropdownMenu.Trigger className="avatar" aria-label={`${user.username} (@${user.username}), account menu`} data-testid="avatar">
            {[...user.username][0]?.toUpperCase()}
          </DropdownMenu.Trigger>
          <DropdownMenu.Portal>
            <DropdownMenu.Content
              className="menu"
              align="end"
              side="top"
              sideOffset={8}
              onCloseAutoFocus={(e) => {
                if (!leaving.current) return
                leaving.current = false
                e.preventDefault()
              }}
            >
              <DropdownMenu.Label className="menu-label menu-account" data-testid="account-name">
                @{user.username}
              </DropdownMenu.Label>
              {personal}
              <DropdownMenu.Separator className="menu-sep" />
              <DropdownMenu.Label className="menu-label">Settings</DropdownMenu.Label>
              {settings}
              <DropdownMenu.Separator className="menu-sep" />
              <AppearanceMenu />
              <DropdownMenu.Item className="menu-item" onSelect={() => void onSignOut()}>
                <SignOutIcon size={15} /> Sign out
              </DropdownMenu.Item>
            </DropdownMenu.Content>
          </DropdownMenu.Portal>
        </DropdownMenu.Root>
      )}
    </div>
  )
}
