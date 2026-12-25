import { afterEach, beforeEach, expect, inject, vi } from 'vitest'

// What each story's test checks (vitest.config.ts) besides opening, playing and
// its accessibility: no logged error, no request that .storybook/server.ts
// doesn't answer, nothing from another site, and the theme it was opened in.

declare module 'vitest' {
  interface ProvidedContext {
    storyTheme: 'light' | 'dark'
  }
}

const theme = inject('storyTheme')
let errors: string[] = []
let requests: string[] = []
let outside: string[] = []

// Before the pretend server is installed in front of it (preview.tsx).
globalThis.fetch = async (input) => {
  const url = input instanceof Request ? input.url : String(input)
  requests.push(url)
  throw new Error(`no network in stories: ${url}`)
}

// The browser refuses to load anything from another site, and says so.
const policy = document.createElement('meta')
policy.httpEquiv = 'Content-Security-Policy'
policy.content = "default-src 'self' 'unsafe-inline' 'unsafe-eval' data: blob: ws:"
document.head.append(policy)
document.addEventListener('securitypolicyviolation', (e) => outside.push(e.blockedURI))

beforeEach(() => {
  errors = []
  requests = []
  outside = []
  vi.spyOn(console, 'error').mockImplementation((...args) => void errors.push(args.map(String).join(' ')))
})

afterEach(({ task }) => {
  // The dev tool's report shows the stack, and not which theme's run it is from.
  for (const e of task.result?.errors ?? []) if (e.stack) e.stack = `In ${theme}: ${e.stack}`
  vi.restoreAllMocks()
  localStorage.clear()
  expect(errors, `errors logged in ${theme}`).toEqual([])
  expect(requests, `requests the pretend server does not know, in ${theme}`).toEqual([])
  expect(outside, `loaded from another site in ${theme}`).toEqual([])
  expect(document.documentElement.dataset.theme).toBe(theme)
  // More than the empty element the story is drawn in. Storybook's own page shell
  // and the accessibility add-on's vision filters are there for an empty story too.
  const drawn = [...document.body.querySelectorAll('*')].filter((el) => !el.closest('#storybook-a11y-vision-filters, .sb-wrapper, script'))
  expect(drawn.length, `elements drawn in ${theme}`).toBeGreaterThan(1)
})
