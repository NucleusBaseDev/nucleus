import type { Decorator } from '@storybook/react-vite'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RouterContextProvider, createMemoryHistory, createRootRoute, createRouter } from '@tanstack/react-router'
import { useState, type ReactNode } from 'react'
import { appearanceKey, singleKeyShortcutsKey } from '../src/data/preferences'
import { sessionQuery } from '../src/data/queries'
import { settingsKey, type SettingsAt } from '../src/data/settings'
import { SafeModeProvider } from '../src/ui/AccountAppearance'
import type { Theme } from '../src/ui/theme'
import { USER, serve, type ServerState } from './server'

/** The theme chosen in the toolbar. */
export const themeOf = (context: { globals: Record<string, unknown> }): Theme => (context.globals.theme === 'light' ? 'light' : 'dark')

/**
 * For stories that open a menu or dialog or fill the screen: on the docs page
 * each gets a frame of its own, so they don't cover the page or each other.
 */
export const framedInDocs = (height: number) => ({ docs: { story: { inline: false, height: `${height}px` } } })

/** Where a story reads settings (HeaderLogo). */
export const AT: SettingsAt = { orgId: 'story-org', workspaceId: 'story-workspace' }

function SignedIn({ state, children }: { state: ServerState; children: ReactNode }) {
  const [qc] = useState(() => {
    serve(state)
    // Already read, so the story doesn't start with its loading state.
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    client.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: state.user })
    client.setQueryData(appearanceKey(state.user.id), state.appearance)
    client.setQueryData(singleKeyShortcutsKey(state.user.id), state.singleKeys)
    client.setQueryData(settingsKey(AT), state.settings)
    return client
  })
  return (
    <QueryClientProvider client={qc}>
      <SafeModeProvider>{children}</SafeModeProvider>
    </QueryClientProvider>
  )
}

/**
 * A signed-in user with their preferences, as the app's screens have them.
 * Changes are kept until the story or the theme changes. The user's
 * appearance is the toolbar's theme unless `over` sets another.
 */
export const signedIn = (over: Partial<ServerState> = {}): Decorator =>
  function WithSession(Story, context) {
    const theme = themeOf(context)
    const state: ServerState = {
      user: USER,
      appearance: { appearance: theme, safeMode: false },
      singleKeys: { enabled: true },
      settings: { level: 'workspace', canEdit: true, settings: [] },
      healthy: true,
      ...over,
    }
    return (
      <SignedIn key={theme} state={state}>
        <Story />
      </SignedIn>
    )
  }

function Router({ children }: { children: ReactNode }) {
  const [router] = useState(() => createRouter({ routeTree: createRootRoute(), history: createMemoryHistory() }))
  return <RouterContextProvider router={router}>{children}</RouterContextProvider>
}

/** A router with no screens: links are drawn, and following one shows nothing new. */
export const withRouter: Decorator = (Story) => (
  <Router>
    <Story />
  </Router>
)
