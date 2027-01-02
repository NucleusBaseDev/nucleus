import { Navigate, useRouterState } from '@tanstack/react-router'
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useCan } from '../../data/access'
import { isNotFound } from '../../data/client'
import { useKb, useKbTree, usePageMeta } from '../../data/kbHooks'
import { useLiveUpdates } from '../../data/live'
import { rememberWorkspace } from '../../data/lastWorkspace'
import { useOrg, useOrgs, useSession } from '../../data/queries'
import { useSingleKeyShortcuts, useSingleKeysOn } from '../../data/preferences'
import { Button } from '../../ui/Button'
import { setSingleKeyShortcuts } from '../../ui/commands/registry'
import { AppFrame } from '../../ui/AppFrame'
import { HeaderLogo } from '../../ui/ContextLogo'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { useHeadingFocus } from '../../ui/focus'
import { FolderIcon, PageIcon } from '../../ui/icons'
import { LoadError } from '../../ui/LoadError'
import { NotFound } from '../../ui/NotFound'
import { useScreenTitle } from '../../ui/screenTitle'
import { ThemeBinding } from '../../ui/ThemeBinding'
import { Shell } from '../../ui/Shell'
import { useOrgProjects } from '../../data/issuesHooks'
import { KbContext, useKbContext } from '../../data/kbContext'
import { useCurrentPrefix } from '../../ui/currentProject'
import { rememberProject, useIssueAnnouncements } from '../issues'
import { ActivityPanel } from '../activity'
import { Palette, ShortcutList } from '../palette'
import { useUndoRefusals } from '../undo'
import { useKbActions } from './actions'
import { AppCommands } from './AppCommands'
import { PhoneNavigation } from './PhoneNavigation'
import { KbRail } from './KbRail'
import { WorkspaceAccount } from './rail/WorkspaceAccount'
import { StorageNotice } from './StorageNotice'
import screenState from '../../ui/screenState.module.css'
import emptyState from '../../ui/emptyState.module.css'

const NO_WORKSPACES: never[] = []

/**
 * Every screen inside an organization: the desktop frame (rail + content
 * box) for its first workspace. A `standalone` screen
 * (personal settings) is not about the organization's content: it shows
 * whatever the KB switch says, and in the plain shell if the organization
 * can't be read. It may name the workspace it is about; the address names it
 * for every other screen.
 */
export function KbLayout({ orgId, standalone, workspaceId: about, children }: { orgId: string; standalone?: boolean; workspaceId?: string; children: ReactNode }) {
  const org = useOrg(orgId)
  const userId = useSession().data?.user?.id
  const shortcuts = useSingleKeyShortcuts(userId)
  // Bind the saved preference before mounting any screen's key handlers.
  const singleKeys = useSingleKeysOn()
  useLayoutEffect(() => setSingleKeyShortcuts(singleKeys), [singleKeys])
  const kb = useKb()
  useLiveUpdates(kb, userId && org.isSuccess ? orgId : undefined)

  // The workspace of the open page; otherwise the first one.
  const pageId = useRouterState({ select: (s) => (s.location.pathname.match(/\/page\/([^/]+)/) ?? [])[1] })
  const pageWs = usePageMeta(orgId, pageId)?.workspaceId
  // Or the workspace of the open project (its list or one of its issues).
  const prefix = useCurrentPrefix()
  const { projects, pending: projectsPending } = useOrgProjects(orgId, org.data?.workspaces ?? NO_WORKSPACES)
  const openedProject = prefix ? projects.find((p) => p.keyPrefix === prefix) : undefined
  useEffect(() => {
    if (openedProject) rememberProject(orgId, openedProject.workspaceId, openedProject.id)
  }, [orgId, openedProject])
  // Or the workspace an activity feed names.
  const routeWs = useRouterState({ select: (s) => (s.location.pathname.match(/\/w\/([^/]+)(?:\/|$)/) ?? [])[1] })
  const pathname = useRouterState({ select: (s) => s.location.pathname })
  const searchWs = useRouterState({ select: (s) => s.location.pathname.endsWith('/search') ? s.location.state.searchWorkspaceId : undefined })
  const named = routeWs ?? pageWs ?? openedProject?.workspaceId ?? searchWs ?? about
  // On the way out of the organization the address already names another screen: this one stays in its workspace until it goes.
  const leaving = !standalone && pathname.split('/')[2] !== orgId
  const [last, setLast] = useState(named)
  if (!leaving && last !== named) setLast(named)
  const workspaceId = leaving ? last : named
  const ws = org.data?.workspaces.find((w) => w.id === workspaceId) ?? org.data?.workspaces[0]
  const atStart = pathname.replace(/\/$/, '') === '/o/' + orgId
  // The workspace in use, for the next time this organization opens; a screen that names none, such as Search, says nothing.
  const used = !standalone && !leaving && (atStart || ws?.id === named) ? ws?.id : undefined
  useEffect(() => {
    if (userId && used) rememberWorkspace(userId, orgId, used)
  }, [userId, orgId, used])
  const orFirst = useRouterState({ select: (s) => !!s.location.state.orFirstWorkspace })
  useIssueAnnouncements(orgId)
  useUndoRefusals(orgId)
  const onToday = pathname.endsWith('/today') || atStart
  const scopeKey = onToday && ws ? pathname.replace(/\/$/, '') + '/' + ws.id : ''
  const [scope, setScope] = useState({ key: scopeKey, all: false })
  if (scope.key !== scopeKey) setScope({ key: scopeKey, all: false })
  const todayAll = !!scopeKey && scope.key === scopeKey && scope.all
  const ctx = useMemo(() => (org.data && ws ? {
    orgId, org: org.data, ws, todayAll,
    setTodayAll: (all: boolean) => setScope({ key: scopeKey, all }),
  } : null), [orgId, org.data, ws, todayAll, scopeKey])

  // A project route cannot use the first workspace while its project lookup
  // is pending: navigation would otherwise remember the wrong workspace.
  if (org.isPending || (!!userId && shortcuts.isPending) || (prefix && !openedProject && projectsPending)) return <BrandedLoader />
  if (!ctx) {
    if (standalone) return <Shell palette={<Palette />} wide>{children}</Shell>
    if (org.isError && !isNotFound(org.error)) return <LoadError onRetry={() => void org.refetch()} />
    return <NotFoundScreen notIn={orgId} />
  }
  // A workspace this user can't see (or that is gone): never another one's content under its address.
  const unknownWorkspace = !leaving && !!routeWs && routeWs !== ctx.ws.id
  // Except for an organization that opened at the workspace used last there, which is gone.
  if (unknownWorkspace && orFirst) return <Navigate to="/o/$orgId/w/$wsId/today" params={{ orgId, wsId: ctx.ws.id }} replace />
  const at = { orgId, workspaceId: ctx.ws.id, projectId: openedProject?.id }
  const showBranding = !standalone && (!prefix || !!openedProject) && (!pageId || !!pageWs) &&
    (!workspaceId || ctx.ws.id === workspaceId)
  return (
    <KbContext.Provider value={ctx}>
      {showBranding && <ThemeBinding at={at} />}
      <AppFrame
        rail={<KbRail />}
        account={<WorkspaceAccount sheet />}
        navigation={PhoneNavigation}
        header={showBranding && <HeaderLogo at={at} name={openedProject?.name ?? ctx.ws.name} />}
      >
        <AppCommands />
        <Palette orgId={orgId} workspaceId={ctx.ws.id} />
        <ShortcutList />
        <StorageNotice />
        <ActivityPanel />
        {unknownWorkspace ? (
          <NotFound item="workspace" id={routeWs} />
        ) : standalone || ctx.ws.kbEnabled || !pageId ? (
          children
        ) : (
          <div className={screenState.screenState} data-testid="kb-off">
            Knowledge is off for {ctx.ws.name}.
          </div>
        )}
      </AppFrame>
    </KbContext.Provider>
  )
}

/**
 * A link that leads nowhere, outside an organization the user can read (`notIn`
 * is the one it named): said in the frame of their first organization, or in the
 * plain shell when they have none.
 */
export function NotFoundScreen({ notIn }: { notIn?: string }) {
  const orgs = useOrgs()
  if (orgs.isPending) return <BrandedLoader />
  const home = orgs.data?.find((o) => o.id !== notIn)
  if (!home) return <Shell palette={<Palette />}><NotFound /></Shell>
  return <KbLayout orgId={home.id} standalone><NotFound /></KbLayout>
}

/**
 * /o/<orgId>: the workspace's most recently updated page, or the empty
 * state with New page.
 */
export function KbLanding() {
  const { orgId, ws } = useKbContext()
  const { model, query } = useKbTree(orgId, ws.id)
  const actions = useKbActions(model)
  const canEdit = useCan(orgId, { workspaceId: ws.id, kbId: ws.kbId })
  const ref = useRef<HTMLHeadingElement>(null)
  useHeadingFocus(ref)
  useScreenTitle('Home')
  if (!model) return query.isError ? <div className={screenState.screenState}>Knowledge could not be loaded.</div> : <BrandedLoader />
  let latest: { id: string; at: number } | undefined
  for (const p of model.pages.values()) {
    const at = Date.parse(p.updatedAt)
    if (!p.failed && !p.pending && !Number.isNaN(at) && (!latest || at > latest.at)) latest = { id: p.id, at }
  }
  if (latest) return <Navigate to="/o/$orgId/page/$pageId" params={{ orgId, pageId: latest.id }} replace />
  return (
    <section className={emptyState.emptyState} data-testid="kb-empty">
      <span className={emptyState.emptyTile} aria-hidden="true">
        <PageIcon size={18} />
      </span>
      <h1 className={emptyState.emptyTitle} ref={ref} tabIndex={-1}>
        Home is empty
      </h1>
      <p className={emptyState.emptyText}>Pages and folders you create in {ws.name} show up here and in the rail.</p>
      {canEdit && <div className={emptyState.emptyActions}>
        <Button kind="main" onClick={() => actions.newPage(model.homeId)}>
          <PageIcon size={16} /> New page
        </Button>
        <Button onClick={() => actions.newFolder(model.homeId)}>
          <FolderIcon size={16} /> New folder
        </Button>
      </div>}
    </section>
  )
}
