import type { QueryClient } from '@tanstack/react-query'
import {
  Outlet,
  createRootRouteWithContext,
  createRoute,
  createRouter,
  redirect,
  useRouter,
  type RouterHistory,
} from '@tanstack/react-router'
import { orgsQuery, sessionQuery } from './data/queries'
import { LoginPage } from './features/auth/Login'
import { safeDestination } from './features/auth/destination'
import { TodayEntry } from './features/today/TodayScreen'
import { MembersScreen } from './features/settings/MembersScreen'
import { UsersScreen } from './features/settings/UsersScreen'
import { NoOrg } from './features/auth/NoOrg'
import { Wizard } from './features/auth/Wizard'
import { AuditScreen } from './features/audit/AuditScreen'
import { WorkspaceTrashScreen } from './features/trash/WorkspaceTrashScreen'
import { ActivityScreen } from './features/activity/ActivityScreen'
import { validateActivitySearch } from './features/activity/filters'
import { IssueScreen } from './features/issues/IssueScreen'
import { ProjectScreen } from './features/issues/ProjectScreen'
import { validateViewSearch } from './data/issueView'
import { KbLanding, KbLayout, NotFoundScreen } from './features/kb/KbLayout'
import { PageScreen } from './features/kb/PageScreen'
import { SettingsFrame } from './features/settings/SettingsFrame'
import { AccessibilityScreen } from './features/settings/AccessibilityScreen'
import { TokensScreen } from './features/settings/TokensScreen'
import { PasswordScreen } from './features/settings/PasswordScreen'
import { WorkspaceHome } from './features/kb/WorkspaceHome'
import { SearchScreen } from './features/search/SearchScreen'
import { Palette } from './features/palette/Palette'
import { validateSearchParams } from './features/search/searchParams'
import { LevelSettingsScreen } from './features/settings/LevelSettingsScreen'
import type { SettingLevel } from './data/settings'
import { LoadError } from './ui/LoadError'
import { NotFound } from './ui/NotFound'
import { SafeModeProvider } from './ui/AccountAppearance'
import { AppearanceBinding } from './ui/ThemeSwitch'
import { ThemeBinding } from './ui/ThemeBinding'
import { Shell } from './ui/Shell'

type Ctx = { queryClient: QueryClient }

// Guards (AD-33 gate): before root exists every route goes to root setup;
// without a session, to the login; signed in, the login and setup screens
// send you into the app.
const session = (ctx: Ctx) => ctx.queryClient.ensureQueryData(sessionQuery)

const rootRoute = createRootRouteWithContext<Ctx>()({
  component: Outlet,
  // The session or organizations failed to load: branded error with Retry.
  errorComponent: function RouteError() {
    const router = useRouter()
    return <LoadError onRetry={() => void router.invalidate()} />
  },
})

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  validateSearch: (s: Record<string, unknown>): { redirect?: string } => ({ redirect: safeDestination(s.redirect) }),
  beforeLoad: async ({ context }) => {
    const s = await session(context)
    if (s.setupRequired) throw redirect({ to: '/setup' })
    if (s.user) throw redirect({ to: '/' })
  },
  component: LoginPage,
})

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/setup',
  beforeLoad: async ({ context }) => {
    const s = await session(context)
    if (!s.setupRequired) throw redirect({ to: s.user ? '/' : '/login' })
  },
  component: () => <Wizard firstRun />,
})

const requireUser = async ({ context, location }: { context: Ctx; location: { href: string } }) => {
  const s = await session(context)
  if (s.setupRequired) throw redirect({ to: '/setup' })
  if (!s.user) throw redirect({ to: '/login', search: { redirect: location.href === '/' ? undefined : safeDestination(location.href) } })
}

const newOrgRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/new-org',
  beforeLoad: requireUser,
  component: () => <SafeModeProvider><ThemeBinding /><Palette /><Wizard firstRun={false} /></SafeModeProvider>,
})

// Signed-in screens.
const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: 'app',
  beforeLoad: requireUser,
  component: () => <SafeModeProvider><AppearanceBinding /><Outlet /></SafeModeProvider>,
})

// Screens outside an organization keep the branded shell.
const shellRoute = createRoute({
  getParentRoute: () => appRoute,
  id: 'shell',
  component: () => (
    <Shell palette={<Palette />}>
      <ThemeBinding />
      <Outlet />
    </Shell>
  ),
})

// Landing: the first organization, or the no-organization state.
const indexRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: '/',
  beforeLoad: async ({ context }) => {
    const orgs = await context.queryClient.ensureQueryData(orgsQuery)
    if (orgs.length > 0) throw redirect({ to: '/o/$orgId', params: { orgId: orgs[0].id } })
  },
  component: NoOrg,
})

// The story 4 proof page is gone: pages live in the KB now.
const editorRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/editor',
  beforeLoad: async ({ context }) => {
    const orgs = await context.queryClient.ensureQueryData(orgsQuery)
    if (orgs.length > 0) throw redirect({ to: '/o/$orgId', params: { orgId: orgs[0].id }, replace: true })
    throw redirect({ to: '/', replace: true })
  },
})

// Personal access tokens. ?org=<id> is the organization whose rail the
// avatar menu was opened in.
const tokensRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/settings/tokens',
  validateSearch: (s: Record<string, unknown>): { org?: string } => (typeof s.org === 'string' ? { org: s.org } : {}),
  component: function TokensRoute() {
    const { org } = tokensRoute.useSearch()
    return (
      <SettingsFrame orgId={org}>
        <TokensScreen />
      </SettingsFrame>
    )
  },
})

// Instance settings › Users (root and admins) and the organization's Members.
const usersRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/settings/users',
  validateSearch: (s: Record<string, unknown>): { org?: string } => (typeof s.org === 'string' ? { org: s.org } : {}),
  component: function UsersRoute() {
    const { org } = usersRoute.useSearch()
    return (
      <SettingsFrame orgId={org}>
        <UsersScreen />
      </SettingsFrame>
    )
  },
})

const membersRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/settings/members',
  validateSearch: (s: Record<string, unknown>): { org?: string } => (typeof s.org === 'string' ? { org: s.org } : {}),
  component: function MembersRoute() {
    const { org } = membersRoute.useSearch()
    return (
      <SettingsFrame orgId={org}>
        <MembersScreen orgId={org} />
      </SettingsFrame>
    )
  },
})

// Profile & password (FR-9): change your own password.
const passwordRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/settings/password',
  validateSearch: (s: Record<string, unknown>): { org?: string } => (typeof s.org === 'string' ? { org: s.org } : {}),
  component: function PasswordRoute() {
    const { org } = passwordRoute.useSearch()
    return (
      <SettingsFrame orgId={org}>
        <PasswordScreen />
      </SettingsFrame>
    )
  },
})

// Level settings (FR-17..FR-19): ?org=<id>&level=instance|org|workspace|project&id=<workspace or project id>.
const levelSettingsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/settings/level',
  validateSearch: (s: Record<string, unknown>): { org?: string; level?: SettingLevel; id?: string } => ({
    ...(typeof s.org === 'string' ? { org: s.org } : {}),
    ...(s.level === 'instance' || s.level === 'org' || s.level === 'workspace' || s.level === 'project' ? { level: s.level } : {}),
    ...(typeof s.id === 'string' ? { id: s.id } : {}),
  }),
  component: function LevelSettingsRoute() {
    const { org, level, id } = levelSettingsRoute.useSearch()
    return (
      <SettingsFrame orgId={org} levelSettings>
        <LevelSettingsScreen orgId={org} level={level} id={id} />
      </SettingsFrame>
    )
  },
})

const accessibilityRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/settings/accessibility',
  validateSearch: (s: Record<string, unknown>): { org?: string } => (typeof s.org === 'string' ? { org: s.org } : {}),
  component: function AccessibilityRoute() {
    const { org } = accessibilityRoute.useSearch()
    return <SettingsFrame orgId={org}><AccessibilityScreen /></SettingsFrame>
  },
})

const auditRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/audit',
  validateSearch: (s: Record<string, unknown>): { org?: string } => (typeof s.org === 'string' ? { org: s.org } : {}),
  component: function AuditRoute() {
    const { org } = auditRoute.useSearch()
    return <SettingsFrame orgId={org}><AuditScreen /></SettingsFrame>
  },
})

// Inside an organization: the rail with the KB tree beside the content box.
const orgRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/o/$orgId',
  component: function OrgRoute() {
    const { orgId } = orgRoute.useParams()
    return (
      <KbLayout orgId={orgId}>
        <Outlet />
      </KbLayout>
    )
  },
})

// /o/<orgId>: Today in the first visible workspace.
const orgIndexRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: '/',
  component: TodayEntry,
})

const pageRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: 'page/$pageId',
  // ?heading=<block id>: a section link's heading to scroll to.
  // ?version=<id>: open History on that version (revert from an activity entry).
  validateSearch: (s: Record<string, unknown>): { heading?: string; version?: string } => ({
    ...(typeof s.heading === 'string' ? { heading: s.heading } : {}),
    ...(typeof s.version === 'string' ? { version: s.version } : {}),
  }),
  component: function PageRoute() {
    const { pageId } = pageRoute.useParams()
    const { heading, version } = pageRoute.useSearch()
    // A new screen per page: autosave state never crosses pages.
    return <PageScreen key={pageId} pageId={pageId} heading={heading} version={version} />
  },
})

// A project's issue list, by key prefix (case-insensitive).
const projectRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: 'p/$projectKey',
  // The list or board's filters, sort and grouping (FR-47); unknown values are dropped.
  validateSearch: validateViewSearch,
  component: function ProjectRoute() {
    const { projectKey } = projectRoute.useParams()
    const search = projectRoute.useSearch()
    return <ProjectScreen key={projectKey.toUpperCase()} projectKey={projectKey} search={search} />
  },
})

// The full-screen issue view, by key (case-insensitive).
const issueRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: 'issue/$issueKey',
  validateSearch: (s: Record<string, unknown>): { version?: string } => (typeof s.version === 'string' ? { version: s.version } : {}),
  component: function IssueRoute() {
    const { issueKey } = issueRoute.useParams()
    const { version } = issueRoute.useSearch()
    return <IssueScreen issueKey={issueKey} version={version} />
  },
})

// A workspace's activity feed (FR-70).
// /o/<orgId>/w/<wsId>: a workspace's home, where the workspace switcher lands.
const workspaceRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: 'w/$wsId',
  component: function WorkspaceRoute() {
    return <WorkspaceHome landing={<KbLanding />} />
  },
})

// Search the organization (FR-52, FR-53).
const searchRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: 'search',
  validateSearch: validateSearchParams,
  component: function SearchRoute() {
    return <SearchScreen params={searchRoute.useSearch()} />
  },
})

const activityRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: 'w/$wsId/activity',
  // The filters; unknown values are dropped.
  validateSearch: validateActivitySearch,
  component: function ActivityRoute() {
    return <ActivityScreen choice={activityRoute.useSearch()} />
  },
})

const workspaceTrashRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: 'w/$wsId/trash',
  component: WorkspaceTrashScreen,
})

const todayRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: 'w/$wsId/today',
  component: TodayEntry,
})

// Any other address: sign-in first, as everywhere, then a way back.
const unknownRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '$',
  component: () => <NotFoundScreen />,
})

const unknownInOrgRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: '$',
  component: () => <NotFound />,
})

const routeTree = rootRoute.addChildren([
  loginRoute,
  setupRoute,
  newOrgRoute,
  appRoute.addChildren([
    shellRoute.addChildren([indexRoute]),
    editorRoute,
    tokensRoute,
    usersRoute,
    membersRoute,
    accessibilityRoute,
    levelSettingsRoute,
    passwordRoute,
    auditRoute,
    orgRoute.addChildren([orgIndexRoute, workspaceRoute, pageRoute, projectRoute, issueRoute, activityRoute, searchRoute, todayRoute, workspaceTrashRoute, unknownInOrgRoute]),
    unknownRoute,
  ]),
])

export function createAppRouter(queryClient: QueryClient, history?: RouterHistory) {
  return createRouter({ routeTree, history, context: { queryClient } })
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof createAppRouter>
  }
}
