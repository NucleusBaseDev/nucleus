import type { QueryClient } from '@tanstack/react-query'
import {
  Outlet,
  createRootRouteWithContext,
  createRoute,
  createRouter,
  lazyRouteComponent,
  redirect,
  useRouter,
  type RouterHistory,
} from '@tanstack/react-router'
import { orgsQuery, sessionQuery } from './data/queries'
import { LoginPage } from './features/auth/Login'
import { NoOrg } from './features/auth/NoOrg'
import { OrgHome } from './features/auth/OrgHome'
import { Wizard } from './features/auth/Wizard'
import { LoadError } from './ui/LoadError'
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
  notFoundComponent: () => <p data-testid="route">Not found or no access.</p>,
})

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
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

const requireUser = async ({ context }: { context: Ctx }) => {
  const s = await session(context)
  if (s.setupRequired) throw redirect({ to: '/setup' })
  if (!s.user) throw redirect({ to: '/login' })
}

const newOrgRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/new-org',
  beforeLoad: requireUser,
  component: () => <Wizard firstRun={false} />,
})

// Signed-in screens inside the app shell.
const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: 'app',
  beforeLoad: requireUser,
  component: () => (
    <Shell>
      <Outlet />
    </Shell>
  ),
})

// Landing: the first organization, or the no-organization state.
const indexRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/',
  beforeLoad: async ({ context }) => {
    const orgs = await context.queryClient.ensureQueryData(orgsQuery)
    if (orgs.length > 0) throw redirect({ to: '/o/$orgId', params: { orgId: orgs[0].id } })
  },
  component: NoOrg,
})

const orgRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/o/$orgId',
  component: function OrgRoute() {
    const { orgId } = orgRoute.useParams()
    return <OrgHome orgId={orgId} />
  },
})

const pageRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/o/$orgId/page/$pageId',
  component: function PageRoute() {
    const { orgId, pageId } = pageRoute.useParams()
    return (
      <p data-testid="route">
        Page {pageId} in organization {orgId}
      </p>
    )
  },
})

const issueRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/o/$orgId/issue/$issueKey',
  component: function IssueRoute() {
    const { orgId, issueKey } = issueRoute.useParams()
    return (
      <p data-testid="route">
        Issue {issueKey} in organization {orgId}
      </p>
    )
  },
})

// Proof page for the editor until pages exist (story 4; replaced in story 6).
const editorProofRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/editor',
  // The editor bundle loads only on this route.
  component: lazyRouteComponent(() => import('./features/editor-proof/EditorProof'), 'EditorProof'),
})

const routeTree = rootRoute.addChildren([
  loginRoute,
  setupRoute,
  newOrgRoute,
  appRoute.addChildren([indexRoute, orgRoute, pageRoute, issueRoute, editorProofRoute]),
])

export function createAppRouter(queryClient: QueryClient, history?: RouterHistory) {
  return createRouter({ routeTree, history, context: { queryClient } })
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof createAppRouter>
  }
}
