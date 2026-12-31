import type { Appearance, EffectiveSetting, LevelSettings, SessionUser, SingleKeyShortcuts } from '../src/data/api.gen'

/** What the pretend server knows about the open story. */
export type ServerState = {
  user: SessionUser
  appearance: Appearance
  singleKeys: SingleKeyShortcuts
  settings: LevelSettings
  healthy: boolean
}

export const USER: SessionUser = { id: 'story-user', username: 'ada', root: false, managesUsers: false, createsOrgs: false }

export const logoSetting = (value: string): EffectiveSetting => ({
  key: 'logo', type: 'logo', value, state: 'overridden', source: 'workspace', locked: false, settable: true,
  levels: ['org', 'workspace', 'project'], inherited: '', inheritedSource: 'default',
})

let state: ServerState | undefined

/** Answers the requests of the story that opens now; without a state, as a healthy server nobody is signed in to. */
export function serve(next?: ServerState) {
  state = next
}

/** The response to a request of the app, or undefined for one it doesn't know. */
function answer(path: string, body: unknown): Response | undefined {
  if (path === '/healthz') return state?.healthy === false ? new Response(null, { status: 503 }) : Response.json({ status: 'ok' })
  if (!state || !path.startsWith('/api/')) return undefined
  const payload = (JSON.parse(typeof body === 'string' ? body : '{}') as { payload?: object }).payload
  switch (path) {
    case '/api/v1/session':
      return Response.json({ setupRequired: false, user: state.user })
    case '/api/v1/settings/appearance':
      return Response.json(state.appearance)
    case '/api/v1/cmd/settings.SetAppearance':
      state.appearance = { ...state.appearance, ...payload }
      return Response.json({ result: state.appearance })
    case '/api/v1/settings/single-key-shortcuts':
      return Response.json(state.singleKeys)
    case '/api/v1/cmd/settings.SetSingleKeyShortcuts':
      state.singleKeys = { ...state.singleKeys, ...payload }
      return Response.json({ result: state.singleKeys })
    case '/api/v1/settings':
      return Response.json(state.settings)
    case '/api/v1/o/story-org/w/story-workspace/trash':
      return Response.json({ items: [{ trashUnitId: 'story-unit' }] })
  }
  return undefined
}

/**
 * Puts the pretend server between the stories and the network. A request it
 * doesn't know goes on, and fails the story's test (storyChecks.ts).
 */
export function installServer() {
  const network = globalThis.fetch
  globalThis.fetch = async (input, init) => {
    const url = new URL(input instanceof Request ? input.url : input, location.href)
    return (url.origin === location.origin && answer(url.pathname, init?.body)) || network(input, init)
  }
}
