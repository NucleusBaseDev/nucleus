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
import { ActivityScreen } from './features/activity/ActivityScreen'
import { validateActivitySearch } from './features/activity/filters'
import { IssueScreen } from './features/issues/IssueScreen'
import { ProjectScreen } from './features/issues/ProjectScreen'
import { validateViewSearch } from './data/issueView'
import { KbLanding, KbLayout, NotFoundScreen } from './features/kb/KbLayout'
import { PageScreen } from './features/kb/PageScreen'
import { SettingsArea } from './features/settings/SettingsArea'
import { SettingsIndex } from './features/settings/SettingsIndex'
import { AppearanceScreen } from './features/settings/AppearanceScreen'
import { BackupsScreen } from './features/settings/BackupsScreen'
import { GeneralScreen } from './features/settings/GeneralScreen'
import { OrganizationsScreen } from './features/settings/OrganizationsScreen'
import { ProjectsScreen } from './features/settings/ProjectsScreen'
import { StatusesScreen } from './features/settings/StatusesScreen'
import { ThemeScreen } from './features/settings/ThemeScreen'
import { TrashScreen } from './features/settings/TrashScreen'
import { AccessibilityScreen } from './features/settings/AccessibilityScreen'
import { TokensScreen } from './features/settings/TokensScreen'
import { PasswordScreen } from './features/settings/PasswordScreen'
import { WorkspaceHome } from './features/kb/WorkspaceHome'
import { SearchScreen } from './features/search/SearchScreen'
import { Palette } from './features/palette/Palette'
import { validateSearchParams } from './features/search/searchParams'
import { settingsFrom, validateSettingsSearch } from './data/settings'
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

// Settings: one area with a menu beside its screens (EXPERIENCE Settings area).
// Every screen is /settings/<entry>, and ?org, level and id name what it is about.
const settingsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/settings',
  validateSearch: validateSettingsSearch,
  component: function SettingsRoute() {
    return (
      <SettingsArea search={settingsRoute.useSearch()}>
        <Outlet />
      </SettingsArea>
    )
  },
})
const inSettings = { getParentRoute: () => settingsRoute }
const settingsRoutes = [
  createRoute({ ...inSettings, path: '/', component: SettingsIndex }),
  // You
  createRoute({ ...inSettings, path: 'password', component: PasswordScreen }),
  createRoute({ ...inSettings, path: 'tokens', component: TokensScreen }),
  createRoute({ ...inSettings, path: 'appearance', component: AppearanceScreen }),
  createRoute({ ...inSettings, path: 'accessibility', component: AccessibilityScreen }),
  // Workspace
  createRoute({ ...inSettings, path: 'general', component: GeneralScreen }),
  createRoute({ ...inSettings, path: 'theme', component: ThemeScreen }),
  createRoute({ ...inSettings, path: 'projects', component: ProjectsScreen }),
  createRoute({ ...inSettings, path: 'statuses', component: StatusesScreen }),
  createRoute({ ...inSettings, path: 'members', component: MembersScreen }),
  createRoute({ ...inSettings, path: 'trash', component: TrashScreen }),
  // Instance
  createRoute({ ...inSettings, path: 'organizations', component: OrganizationsScreen }),
  createRoute({ ...inSettings, path: 'users', component: UsersScreen }),
  createRoute({ ...inSettings, path: 'backups', component: BackupsScreen }),
  createRoute({ ...inSettings, path: 'audit', component: AuditScreen }),
  // The level settings before FEN-311; their sections have screens of their own now.
  createRoute({
    ...inSettings,
    path: 'level',
    beforeLoad: ({ search }) => {
      throw redirect({ to: '/settings/general', search, replace: true })
    },
  }),
] as const

// The addresses of the audit log and a workspace's trash before FEN-311.
const oldAuditRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/audit',
  validateSearch: validateSettingsSearch,
  beforeLoad: ({ search }) => {
    throw redirect({ to: '/settings/audit', search, replace: true })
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

// /o/<orgId>: Today in the first visible workspace. The avatar menu names the one used last instead.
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

const oldTrashRoute = createRoute({
  getParentRoute: () => orgRoute,
  path: 'w/$wsId/trash',
  beforeLoad: ({ params }) => {
    throw redirect({ to: '/settings/trash', search: settingsFrom(params.orgId, params.wsId), replace: true })
  },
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
    settingsRoute.addChildren(settingsRoutes),
    oldAuditRoute,
    orgRoute.addChildren([orgIndexRoute, workspaceRoute, pageRoute, projectRoute, issueRoute, activityRoute, searchRoute, todayRoute, oldTrashRoute, unknownInOrgRoute]),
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
