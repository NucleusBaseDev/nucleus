import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useRouterState } from '@tanstack/react-router'
import { DropdownMenu, Slot } from 'radix-ui'
import { useEffect, useRef, useState } from 'react'
import { atLeast, roleFor, useAccess, useCan } from '../../data/access'
import { useOrgProjects } from '../../data/issuesHooks'
import { useKb, useKbTree, useKbVersion } from '../../data/kbHooks'
import { signOut, useSession } from '../../data/queries'
import { useActiveTokenCount } from '../../data/tokens'
import { announce } from '../../ui/announce'
import { requestHeadingFocus } from '../../ui/focus'
import { ActivityIcon, AuditIcon, ChevronDownIcon, ChevronRightIcon, GearIcon, KeyIcon, MoreIcon, PlusIcon, SignOutIcon, SunIcon, TrashIcon, UserIcon } from '../../ui/icons'
import { Lockup } from '../../ui/Logo'
import { SteadyMenuContent } from '../../ui/SteadyMenu'
import { AccountSheet, AppearanceMenu, RailThemeButton } from '../../ui/AccountAppearance'
import { useCurrentPrefix } from '../../ui/currentProject'
import { ActivityNav } from '../activity'
import { openPalette } from '../palette'
import { SearchNav } from '../search'
import { ProjectList } from '../issues'
import { useTodayCount } from '../today'
import { useKbContext } from '../../data/kbContext'
import { useKbActions } from './actions'
import { KbTree } from './KbTree'
import { PurposeDialog } from './PurposeDialog'
import { TemplatePicker } from './TemplatePicker'
import { ContextSwitcher } from './WorkspaceMenu'
import { updateTreeUi, useTreeUi } from './treeUi'

/** The floating rail (DESIGN Frame & navigation): left-aligned lockup (a link to Today), the context row, the nav rows, Projects, Knowledge with the tree, footer. */
export function KbRail() {
  const { orgId, ws } = useKbContext()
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
  const todayCount = useTodayCount(onToday)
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
        <ContextSwitcher />
      </div>

      <div className="rail-nav">
        <div className="nav-row">
          <Link className="nav-item" to="/o/$orgId/w/$wsId/today" params={{ orgId, wsId: ws.id }} aria-current={onToday ? 'page' : undefined}
            aria-label={todayCount === undefined ? 'Today' : `Today, ${todayCount} ${todayCount === 1 ? 'issue' : 'issues'}`} onClick={requestHeadingFocus} data-testid="nav-today">
            <SunIcon size={17} />
            <span>Today</span>
            {todayCount !== undefined && <span className="nav-count" aria-hidden="true" data-testid="today-count">{todayCount}</span>}
          </Link>
        </div>

        <SearchNav />

        <ActivityNav />

        {root && (
          <div className="nav-row">
            <Link className="nav-item" to="/audit" search={{ org: orgId }} onClick={requestHeadingFocus} data-testid="nav-audit">
              <AuditIcon size={17} />
              <span>Audit log</span>
            </Link>
          </div>
        )}
      </div>

      {/* Projects and Knowledge scroll together, the rest of the rail stays put (FEN-176). */}
      <div className="rail-scroll">
      <ProjectList collapsed={ui.projectsCollapsed} onCollapse={(collapsed) => updateTreeUi(orgId, () => ({ projectsCollapsed: collapsed }))} />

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
                <SteadyMenuContent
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
                </SteadyMenuContent>
              </DropdownMenu.Portal>
            </DropdownMenu.Root>
            <DropdownMenu.Root>
              <DropdownMenu.Trigger className="kb-add" aria-label="New in Knowledge" ref={addBtn}>
                <PlusIcon size={13} />
              </DropdownMenu.Trigger>
              <DropdownMenu.Portal>
                <SteadyMenuContent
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
                </SteadyMenuContent>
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
      </div>

      <WorkspaceAccount />
    </>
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
  const avatarRef = useRef<HTMLButtonElement>(null)
  const [place, setPlace] = useState<{ width: number; alignOffset: number; sideOffset: number } | null>(null)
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
  // Account (FEN-178): Profile & password, then Access tokens with its count.
  const account = (
    <>
      <Item className="menu-item" {...itemProps} onClick={leave}>
        <Link to="/settings/password" search={{ org: orgId }} data-testid="menu-password">
          <UserIcon size={16} /> Profile &amp; password
        </Link>
      </Item>
      <Item
        className="menu-item"
        {...itemProps}
        onClick={onTokensScreen ? undefined : leave}
      >
        <Link to="/settings/tokens" search={{ org: orgId }} aria-label={activeTokens === undefined ? 'Access tokens' : `Access tokens (${activeTokens})`}>
          <KeyIcon size={16} /> Access tokens
          {activeTokens !== undefined && (
            <span className="menu-count" data-testid="token-count">
              {activeTokens}
            </span>
          )}
        </Link>
      </Item>
    </>
  )
  // The level settings the user can read (FR-19), Members, Users, and the Accessibility page.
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
      <Item className="menu-item" {...itemProps} onClick={leave}>
        <Link to="/settings/accessibility" search={{ org: orgId }} data-testid="menu-accessibility">Accessibility</Link>
      </Item>
    </>
  )
  if (sheet) {
    return (
      <AccountSheet entry={entry} openPalette={openPalette} account={account} footer={
        <button type="button" className="menu-item safe-mode menu-signout" onClick={() => void onSignOut()}>
          <SignOutIcon size={16} /> Sign out
        </button>
      }>
        <div className="menu-label">Switch</div>
        <ContextSwitcher />
        <Link className="menu-item" to="/o/$orgId/w/$wsId/activity" params={{ orgId, wsId: ws.id }} onClick={leave}>
          <ActivityIcon size={16} /> Activity
        </Link>
        {canOpenTrash && (
          <Link className="menu-item" to="/o/$orgId/w/$wsId/trash" params={{ orgId, wsId: ws.id }} onClick={leave}>
            <TrashIcon size={16} /> Trash
          </Link>
        )}
        {user.root && <Link className="menu-item" to="/audit" search={{ org: orgId }} onClick={leave}><AuditIcon size={16} /> Audit log</Link>}
        <div className="menu-label">Settings</div>
        {settings}
      </AccountSheet>
    )
  }
  const measureAvatarMenu = () => {
    // Measured before the menu opens, so it mounts in place. As wide as the rail, its edges flush with the rail's, just above the footer's hairline (FEN-178).
    const avatar = avatarRef.current
    const rail = avatar?.closest('.rail')
    const foot = avatar?.closest('.rail-foot')
    if (!avatar || !rail || !foot) return
    const a = avatar.getBoundingClientRect()
    const r = rail.getBoundingClientRect()
    const f = foot.getBoundingClientRect()
    const next = { width: r.width, alignOffset: a.right - r.right, sideOffset: a.top - f.top + 6 }
    setPlace((p) => (p && p.width === next.width && p.alignOffset === next.alignOffset && p.sideOffset === next.sideOffset ? p : next))
  }
  return (
    <div className="rail-foot">
      {canOpenTrash && (
        <Link className="icon-btn" to="/o/$orgId/w/$wsId/trash" params={{ orgId, wsId: ws.id }}
          aria-label="Workspace trash" title="Workspace trash" onClick={requestHeadingFocus}>
          <TrashIcon size={16} />
        </Link>
      )}
      <DropdownMenu.Root>
        <DropdownMenu.Trigger className="icon-btn" aria-label="Settings" title="Settings" data-testid="settings-menu">
          <GearIcon size={16} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className="menu"
            align="start"
            side="top"
            sideOffset={8}
            onCloseAutoFocus={(e) => {
              if (!leaving.current) return
              leaving.current = false
              e.preventDefault()
            }}
          >
            <DropdownMenu.Label className="menu-label">Settings</DropdownMenu.Label>
            {settings}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      <RailThemeButton />
      <DropdownMenu.Root>
        <DropdownMenu.Trigger ref={avatarRef} onPointerDownCapture={measureAvatarMenu} onKeyDownCapture={measureAvatarMenu} className="avatar" aria-label={`${user.username} (@${user.username}), account menu`} data-testid="avatar">
          {[...user.username][0]?.toUpperCase()}
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className="menu avatar-menu"
            align="end"
            side="top"
            sideOffset={place?.sideOffset ?? 8}
            alignOffset={place?.alignOffset ?? 0}
            avoidCollisions={false}
            style={place ? { width: place.width } : undefined}
            data-testid="avatar-menu"
            onCloseAutoFocus={(e) => {
              if (!leaving.current) return
              leaving.current = false
              e.preventDefault()
            }}
          >
            <DropdownMenu.Label className="avatar-menu-head" data-testid="account-name">
              <span className="avatar avatar-static" aria-hidden="true">{[...user.username][0]?.toUpperCase()}</span>
              <span className="avatar-menu-who">
                <span className="avatar-menu-name">{user.username}</span>
                <span className="avatar-menu-handle">@{user.username}</span>
              </span>
            </DropdownMenu.Label>
            <DropdownMenu.Separator className="menu-sep" />
            <DropdownMenu.Label className="menu-label">Account</DropdownMenu.Label>
            {account}
            <DropdownMenu.Label className="menu-label">Preferences</DropdownMenu.Label>
            <AppearanceMenu />
            <DropdownMenu.Separator className="menu-sep" />
            <DropdownMenu.Item className="menu-item menu-signout" onSelect={() => void onSignOut()}>
              <SignOutIcon size={16} /> Sign out
            </DropdownMenu.Item>
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
    </div>
  )
}
