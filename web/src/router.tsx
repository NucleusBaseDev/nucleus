import { Outlet, createRootRoute, createRoute, createRouter, lazyRouteComponent } from '@tanstack/react-router'
import { Shell } from './ui/Shell'

const rootRoute = createRootRoute({
  component: () => (
    <Shell>
      <Outlet />
    </Shell>
  ),
  notFoundComponent: () => <p data-testid="route">Not found or no access.</p>,
})

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  component: () => <p data-testid="route">Welcome to Nucleus.</p>,
})

const pageRoute = createRoute({
  getParentRoute: () => rootRoute,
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
  getParentRoute: () => rootRoute,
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
  getParentRoute: () => rootRoute,
  path: '/editor',
  // The editor bundle loads only on this route.
  component: lazyRouteComponent(() => import('./features/editor-proof/EditorProof'), 'EditorProof'),
})

const routeTree = rootRoute.addChildren([indexRoute, pageRoute, issueRoute, editorProofRoute])

export function createAppRouter(opts?: Parameters<typeof createRouter>[0]['history']) {
  return createRouter({ routeTree, history: opts })
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof createAppRouter>
  }
}
