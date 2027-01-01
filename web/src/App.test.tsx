import { createMemoryHistory } from '@tanstack/react-router'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { offerUpgrade } from './data/build'
import { CommandQueue } from './data/queue'
import { createQueryClient } from './data/queries'
import { formatDay, formatLongDate } from './ui/dates'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

type Routes = Record<string, (init?: RequestInit) => Response>

const ORG = '0198c9a0-0000-7000-8000-000000000001'
const root = { id: 'r', username: 'root', root: true }
const signedIn = { setupRequired: false, user: root, csrfToken: 'csrf-1' }

function serve(routes: Routes) {
  const calls: { url: string; init?: RequestInit }[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init })
      const h = routes[url]
      if (h) return h(init)
      if (url === '/api/v1/settings/single-key-shortcuts') return Response.json({ enabled: true })
      if (url === '/healthz') return Response.json({ status: 'ok' })
      return Response.json({ code: 'not_found', message: url }, { status: 404 })
    }),
  )
  return calls
}

function renderAt(path: string) {
  window.scrollTo = () => {}
  render(<App history={createMemoryHistory({ initialEntries: [path] })} queryClient={createQueryClient()} />)
}

describe('guards', () => {
  it('sends every route to root setup before root exists', async () => {
    serve({ '/api/v1/session': () => Response.json({ setupRequired: true }) })
    renderAt('/o/x/page/y')
    expect(await screen.findByRole('heading', { name: 'Set up the root account' })).toBeTruthy()
    expect(screen.getByLabelText('Setup token')).toBeTruthy()
  })

  it('sends signed-out visits to the login', async () => {
    serve({ '/api/v1/session': () => Response.json({ setupRequired: false }) })
    renderAt('/editor')
    expect(await screen.findByRole('heading', { name: 'Welcome back' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Sign in to Nucleus' })).toBeTruthy()
    expect(screen.getByLabelText('Username').getAttribute('autocomplete')).toBe('username')
    expect(screen.getByLabelText('Password').getAttribute('autocomplete')).toBe('current-password')
  })

  it('lands signed-in root without organizations on the no-org state', async () => {
    serve({ '/api/v1/session': () => Response.json(signedIn), '/api/v1/orgs': () => Response.json({ orgs: [] }) })
    renderAt('/')
    expect(await screen.findByRole('heading', { name: 'No organization yet' })).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Create organization' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Sign out' })).toBeTruthy()
  })

  const orgRoutes = (tree: object): Routes => ({
    '/api/v1/session': () => Response.json(signedIn),
    '/api/v1/orgs': () => Response.json({ orgs: [{ id: ORG, name: "Vipin's space" }] }),
    [`/api/v1/orgs/${ORG}`]: () =>
      Response.json({
        id: ORG,
        name: "Vipin's space",
        mode: 'solo',
        workspaces: [{ id: 'w', name: "Vipin's space", kbEnabled: true, kbId: 'k', homeFolderId: 'h' }],
      }),
    [`/api/v1/o/${ORG}/w/w/tree`]: () => Response.json(tree),
    [`/api/v1/o/${ORG}/today?workspaceId=w`]: () => Response.json({ today: '2026-12-12', timeZone: 'UTC', utcFallback: true, items: [] }),
  })
  const home = { id: 'h', workspaceId: 'w', parentId: null, name: 'Home', isHome: true, revision: 1, createdBy: 'r', createdAt: 'x', updatedAt: 'x' }

  it('lands on Today in the first organization', async () => {
    serve(orgRoutes({ workspaceId: 'w', homeFolderId: 'h', folders: [home], pages: [] }))
    renderAt('/')
    expect(await screen.findByRole('heading', { name: 'Today' })).toBeTruthy()
    expect(await screen.findByRole('heading', { name: 'All clear.' })).toBeTruthy()
    expect(screen.getByRole('navigation', { name: 'Workspace' })).toBeTruthy()
    expect(screen.getByTestId('workspace-name').textContent).toBe("Vipin's space")
  })

  it('shows overdue counts and lets a project group collapse and reopen', async () => {
    const project = { id: 'p', workspaceId: 'w', name: 'Build', keyPrefix: 'BLD', revision: 1, createdBy: 'r', createdAt: 'x', updatedAt: 'x', openCount: 1 }
    const status = { id: 'todo', projectId: 'p', name: 'Todo', category: 'unstarted', rank: 'a' }
    const issue = { id: 'i', projectId: 'p', number: 1, key: 'BLD-1', title: 'Late issue', statusId: 'todo', typeId: 'task', priority: 'high', assigneeId: 'r', dueDate: '2026-12-11', labelIds: [], revision: 1, contentRevision: 1, createdBy: 'r', createdAt: 'x', updatedAt: 'x', statusChangedAt: null, doneAt: null }
    serve({ ...orgRoutes({ workspaceId: 'w', homeFolderId: 'h', folders: [home], pages: [] }),
      [`/api/v1/o/${ORG}/today?workspaceId=w`]: () => Response.json({ today: '2026-12-12', timeZone: 'UTC', utcFallback: true, items: [{ workspace: { id: 'w', name: "Vipin's space" }, project, statuses: [status], issue }, { workspace: { id: 'w', name: "Vipin's space" }, project, statuses: [status], issue: { ...issue, id: 'i2', number: 2, key: 'BLD-2', title: 'Unranked issue', priority: 'none', dueDate: '2026-12-12' } }] }),
      [`/api/v1/o/${ORG}/w/w/projects`]: () => Response.json({ projects: [project] }),
    })
    renderAt(`/o/${ORG}`)
    expect(await screen.findByText('Late issue')).toBeTruthy()
    // FEN-245: the day in words, the workspace after it; that the day is UTC's stays in the tooltip and for a screen reader.
    const eyebrow = screen.getByTestId('today-eyebrow')
    expect(eyebrow.textContent).toBe(`${formatDay('2026-12-12')}${formatLongDate('2026-12-12')} (UTC) · Vipin's space`)
    expect(eyebrow.querySelector('time')?.dataset.fullDate).toBe(`${formatLongDate('2026-12-12')} (UTC)`)
    // Written against the server's day, whatever the browser's, with the calendar glyph.
    const [late, due] = screen.getAllByTestId('due-text')
    expect(late.textContent).toBe(`Yesterday, ${formatLongDate('2026-12-11')}, overdue`)
    expect(late.getAttribute('datetime')).toBe('2026-12-11')
    expect(late.querySelector('svg')).toBeTruthy()
    expect(due.textContent).toBe(`Today, ${formatLongDate('2026-12-12')}`)
    // FEN-246: the priority's icon, and none for No priority.
    const [lateRow, unranked] = screen.getAllByTestId('today-row')
    expect(within(lateRow).getByRole('img', { name: 'Priority: High' })).toBeTruthy()
    expect(within(unranked).queryByRole('img', { name: /Priority/ })).toBeNull()
    const group = screen.getByRole('button', { name: /Build/ })
    expect(group.textContent).toContain('1 overdue')
    // FEN-249: the project's tile, and an icon in place of a text triangle.
    expect(group.querySelector('[style*="--palette-"]')).toBeTruthy()
    expect(group.textContent).not.toMatch(/[▾▸]/)
    // FEN-248: a switch with its state.
    const scope = screen.getByRole('switch', { name: 'All workspaces' })
    expect(scope.getAttribute('aria-checked')).toBe('false')
    fireEvent.click(scope)
    expect(scope.getAttribute('aria-checked')).toBe('true')
    fireEvent.click(scope)
    expect(await screen.findByText('Late issue')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: /Build/ }))
    expect(screen.queryByText('Late issue')).toBeNull()
    fireEvent.keyDown(screen.getByRole('button', { name: /Build/ }), { key: 'ArrowRight' })
    expect(screen.getByText('Late issue')).toBeTruthy()
  })

  it('counts opening Today as a visit, and a refresh as none', async () => {
    const calls = serve({ ...orgRoutes({ workspaceId: 'w', homeFolderId: 'h', folders: [home], pages: [] }), '/api/v1/cmd/issues.OpenToday': () => Response.json({ result: {} }) })
    const sent = (part: string) => calls.filter(({ url }) => url.includes(part)).length
    renderAt(`/o/${ORG}`)
    expect(await screen.findByRole('heading', { name: 'All clear.' })).toBeTruthy()
    await waitFor(() => expect(sent('issues.OpenToday')).toBe(1))
    const reads = sent('/today')
    fireEvent.focus(window)
    await waitFor(() => expect(sent('/today')).toBeGreaterThan(reads))
    expect(sent('issues.OpenToday')).toBe(1)
  })

  it('opens the most recently updated page', async () => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    )
    const page = (id: string, name: string, updatedAt: string) => ({
      id,
      workspaceId: 'w',
      folderId: 'h',
      name,
      revision: 1,
      contentRevision: 1,
      createdBy: 'r',
      createdAt: updatedAt,
      updatedAt,
    })
    const calls = serve({
      ...orgRoutes({
        workspaceId: 'w',
        homeFolderId: 'h',
        folders: [home],
        pages: [page('p-old', 'Older', '2026-11-01T00:00:00.000000000Z'), page('p-new', 'Newer', '2026-11-20T00:00:00.000000000Z')],
      }),
      [`/api/v1/o/${ORG}/pages/p-new`]: () => Response.json({ ...page('p-new', 'Newer', '2026-11-20T00:00:00.000000000Z'), content: { schemaVersion: 1, content: [] } }),
    })
    renderAt(`/o/${ORG}/w/w`)
    // The page opens read-only: its name is a heading, not a field.
    expect((await screen.findByTestId('page-title')).textContent).toBe('Newer')
    expect(screen.queryByRole('textbox', { name: 'Page name' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Edit' })).toBeTruthy()
    expect(screen.getByRole('treeitem', { name: 'Newer' }).getAttribute('aria-current')).toBe('page')
    expect(screen.getByRole('treeitem', { name: 'Older' }).getAttribute('aria-current')).toBeNull()
    expect(calls.some((c) => c.url.endsWith('/pages/p-old'))).toBe(false)
  })

  it('redirects /editor into the organization', async () => {
    serve(orgRoutes({ workspaceId: 'w', homeFolderId: 'h', folders: [home], pages: [] }))
    renderAt('/editor')
    expect(await screen.findByRole('heading', { name: 'Today' })).toBeTruthy()
  })

  describe('a link that leads nowhere', () => {
    const NOWHERE = 'There’s nothing to open here.'
    const PAGE = '0198c9a0-0000-7000-8000-0000000000aa'
    const inFrame = { ...orgRoutes({ workspaceId: 'w', homeFolderId: 'h', folders: [home], pages: [] }), [`/api/v1/o/${ORG}/w/w/projects`]: () => Response.json({ projects: [] }) }
    const refused = (over: Routes = {}) => ({ ...inFrame, [`/api/v1/o/${ORG}/pages/${PAGE}`]: () => Response.json({ code: 'trashed', message: 'page is in the trash', details: { workspaceId: 'w', trashUnitId: 'u' } }, { status: 410 }), ...over })

    it.each([
      ['a page', `/o/${ORG}/page/missing`],
      ['an issue', `/o/${ORG}/issue/BLD-9`],
      ['a project', `/o/${ORG}/p/BLD`],
      ['a workspace', `/o/${ORG}/w/missing`],
      ['a workspace’s activity', `/o/${ORG}/w/missing/activity`],
      ['an organization', '/o/x/page/y'],
      ['a path in an organization', `/o/${ORG}/nothing/here`],
      ['any other path', '/nothing/here'],
    ])('keeps the frame, takes the focus and offers a way on: %s', async (_, path) => {
      serve(inFrame)
      renderAt(path)
      const heading = await screen.findByRole('heading', { name: NOWHERE })
      await waitFor(() => expect(document.activeElement).toBe(heading))
      expect(screen.getByRole('navigation', { name: 'Workspace' })).toBeTruthy()
      const there = within(screen.getByTestId('not-found'))
      expect(there.getByRole('link', { name: 'Go to Today' }).getAttribute('href')).toBe(`/o/${ORG}`)
      expect(there.getByRole('link', { name: 'Search' }).getAttribute('href')).toBe(`/o/${ORG}/search`)
      expect(document.title).toBe("Not found · Vipin's space")
    })

    it('has a way on without an organization', async () => {
      serve({ '/api/v1/session': () => Response.json(signedIn), '/api/v1/orgs': () => Response.json({ orgs: [] }) })
      renderAt('/nothing/here')
      expect(await screen.findByRole('heading', { name: NOWHERE })).toBeTruthy()
      expect(screen.getByRole('link', { name: 'Go to the start' }).getAttribute('href')).toBe('/')
    })

    it('says an item is in the trash only to someone who may restore it', async () => {
      const trash = (items: object[]) => ({ [`/api/v1/o/${ORG}/w/w/trash`]: () => Response.json({ items }) })
      serve(refused(trash([{ trashUnitId: 'u' }])))
      renderAt(`/o/${ORG}/page/${PAGE}`)
      expect(await screen.findByRole('heading', { name: 'This page is in the trash.' })).toBeTruthy()
      expect(screen.getByRole('link', { name: 'Open trash' }).getAttribute('href')).toBe(`/o/${ORG}/w/w/trash`)
      cleanup()
      serve(refused(trash([{ trashUnitId: 'another' }])))
      renderAt(`/o/${ORG}/page/${PAGE}`)
      expect(await screen.findByRole('heading', { name: NOWHERE })).toBeTruthy()
      expect(screen.queryByRole('link', { name: 'Open trash' })).toBeNull()
    })

    it.each([
      ['project', `/o/${ORG}/p/bld`, { itemKind: 'project', itemId: 'p', keyPrefix: 'BLD', workspaceId: 'w' }, 'workspace&id=w'],
      ['workspace', `/o/${ORG}/w/gone/today`, { itemKind: 'workspace', itemId: 'gone', workspaceId: 'gone' }, 'org'],
    ])('leads an admin to the trash that holds a %s', async (kind, path, item, level) => {
      serve({ ...inFrame, [`/api/v1/o/${ORG}/trash`]: () => Response.json({ items: [item] }) })
      renderAt(path)
      expect(await screen.findByRole('heading', { name: `This ${kind} is in the trash.` })).toBeTruthy()
      expect(screen.getByRole('link', { name: 'Open trash' }).getAttribute('href')).toBe(`/settings/level?org=${ORG}&level=${level}`)
    })

    it.each(['level', 'members'])('names the tab, and offers to try again when it isn’t the link: settings/%s', async (page) => {
      serve(inFrame)
      renderAt(`/settings/${page}?org=x`)
      await screen.findByRole('heading', { name: NOWHERE })
      expect(document.title).toMatch(/^Not found · /)
      cleanup()
      serve({ ...inFrame, '/api/v1/orgs/x': () => Response.json({ code: 'unavailable', message: 'no' }, { status: 503 }) })
      renderAt(`/settings/${page}?org=x`)
      expect(await screen.findByRole('button', { name: 'Retry' }, { timeout: 5000 })).toBeTruthy()
      expect(screen.queryByTestId('not-found')).toBeNull()
    })

    it('asks a signed-out visitor to sign in first', async () => {
      serve({ '/api/v1/session': () => Response.json({ setupRequired: false }) })
      renderAt('/nothing/here')
      expect(await screen.findByRole('heading', { name: 'Welcome back' })).toBeTruthy()
    })

    it('offers to try again when the organization could not be loaded', async () => {
      serve({ ...inFrame, [`/api/v1/orgs/${ORG}`]: () => Response.json({ code: 'unavailable', message: 'no' }, { status: 503 }) })
      renderAt(`/o/${ORG}`)
      expect(await screen.findByTestId('load-error', undefined, { timeout: 5000 })).toBeTruthy()
    })
  })
})

describe('login', () => {
  it('shows the invalid-credentials copy, clears the password and keeps the username', async () => {
    const calls = serve({
      '/api/v1/session': () => Response.json({ setupRequired: false }),
      '/api/v1/cmd/org.SignIn': () => Response.json({ code: 'unauthenticated', message: 'no' }, { status: 401 }),
    })
    renderAt('/login')
    const user = (await screen.findByLabelText('Username')) as HTMLInputElement
    const pass = screen.getByLabelText('Password') as HTMLInputElement
    fireEvent.change(user, { target: { value: 'root' } })
    fireEvent.change(pass, { target: { value: 'wrong password!' } })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in to Nucleus' }))
    expect((await screen.findByTestId('auth-error')).textContent).toBe("That username and password don't match.")
    expect(pass.value).toBe('')
    expect(user.value).toBe('root')
    expect(document.activeElement).toBe(pass)
    const body = JSON.parse(String(calls.find((c) => c.url === '/api/v1/cmd/org.SignIn')!.init!.body))
    expect(body.commandId).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-7/)
    expect(body.payload).toEqual({ username: 'root', password: 'wrong password!' })
  })

  it('counts a lockout down and keeps the button focusable but unavailable', async () => {
    serve({
      '/api/v1/session': () => Response.json({ setupRequired: false }),
      '/api/v1/cmd/org.SignIn': () =>
        Response.json({ code: 'rate_limited', message: 'x', details: { retryAfterSeconds: 125 } }, { status: 429 }),
    })
    renderAt('/login')
    fireEvent.change(await screen.findByLabelText('Username'), { target: { value: 'root' } })
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'whatever whatever' } })
    const button = screen.getByRole('button', { name: 'Sign in to Nucleus' })
    fireEvent.click(button)
    await waitFor(() => expect(screen.getByTestId('auth-error').textContent).toBe('Too many attempts. Try again in 3 min.'))
    expect(button.getAttribute('aria-disabled')).toBe('true')
    expect(button.getAttribute('aria-describedby')).toBe('login-message')
    expect(screen.getByTestId('lockout-countdown').getAttribute('aria-live')).toBe('off')
  })
})

describe('lockout end', () => {
  it('ends with "You can sign in again.", lifts aria-disabled and announces it', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    serve({
      '/api/v1/session': () => Response.json({ setupRequired: false }),
      '/api/v1/cmd/org.SignIn': () => Response.json({ code: 'rate_limited', message: 'x', details: { retryAfterSeconds: 'soon' } }, { status: 429 }),
    })
    renderAt('/login')
    fireEvent.change(await screen.findByLabelText('Username'), { target: { value: 'root' } })
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'whatever whatever' } })
    const button = screen.getByRole('button', { name: 'Sign in to Nucleus' })
    fireEvent.click(button)
    // A missing or non-numeric retryAfterSeconds means 15 minutes.
    await waitFor(() => expect(screen.getByTestId('auth-error').textContent).toBe('Too many attempts. Try again in 15 min.'))
    // The countdown's interval is registered by a passive effect after the
    // lockout renders; flush it before advancing, or a slow machine advances
    // the clock before the interval exists.
    await act(async () => {})
    await act(async () => {
      vi.advanceTimersByTime(15 * 60 * 1000 + 1000)
    })
    await waitFor(() => expect(screen.getByTestId('auth-error').textContent).toBe('You can sign in again.'))
    expect(button.getAttribute('aria-disabled')).toBeNull()
    await waitFor(() => expect(screen.getByTestId('announcer').textContent).toBe('You can sign in again.'))
  })
})

describe('session loss and failures', () => {
  it('goes to the login when a read answers unauthenticated', async () => {
    let signedInNow = true
    serve({
      '/api/v1/session': () => Response.json(signedInNow ? signedIn : { setupRequired: false }),
      '/api/v1/orgs': () => {
        signedInNow = false
        return Response.json({ code: 'unauthenticated', message: 'gone' }, { status: 401 })
      },
    })
    renderAt('/')
    expect(await screen.findByRole('heading', { name: 'Welcome back' })).toBeTruthy()
  })

  it('shows a branded error with Retry when the session cannot load', async () => {
    let fail = true
    serve({ '/api/v1/session': () => (fail ? new Response('x', { status: 502 }) : Response.json({ setupRequired: false })) })
    renderAt('/')
    const retry = await screen.findByRole('button', { name: 'Retry' })
    expect(screen.getByTestId('load-error').textContent).toContain("Nucleus can't be reached right now.")
    fail = false
    fireEvent.click(retry)
    expect(await screen.findByRole('heading', { name: 'Welcome back' })).toBeTruthy()
  })

  it('stays signed in with an error when sign-out fails', async () => {
    serve({
      '/api/v1/session': () => Response.json(signedIn),
      '/api/v1/orgs': () => Response.json({ orgs: [] }),
      '/api/v1/cmd/org.SignOut': () => new Response('x', { status: 503 }),
    })
    renderAt('/')
    fireEvent.click(await screen.findByRole('button', { name: 'Sign out' }))
    expect((await screen.findByTestId('sign-out-error')).textContent).toBe("Couldn't sign out. Try again.")
    expect(screen.getByRole('heading', { name: 'No organization yet' })).toBeTruthy()
  })
})

it('explains a stale Reload click and waits for another choice after the queue settles', async () => {
  serve({ '/api/v1/session': () => Response.json(signedIn), '/api/v1/orgs': () => Response.json({ orgs: [] }) })
  // A background outbox check can start between enabling Reload and the click.
  const reloadPage = vi.fn()
  vi.stubGlobal('location', { ...window.location, reload: reloadPage })
  let finishCheck: ((stillDrained: () => boolean) => void) | undefined
  const drained = vi.spyOn(CommandQueue.prototype, 'whenDrained').mockImplementation((done) => {
    finishCheck = done
    return () => { finishCheck = undefined }
  })
  try {
    renderAt('/')
    await screen.findByRole('heading', { name: 'No organization yet' })
    act(() => offerUpgrade(false))
    const reload = await screen.findByRole('button', { name: 'Reload' })
    await waitFor(() => expect(finishCheck).toBeDefined())
    act(() => finishCheck!(() => false))
    fireEvent.click(reload)
    expect(await screen.findByText(/Reload paused to check for pending saves/)).toBeTruthy()
    expect(reload.hasAttribute('disabled')).toBe(true)
    act(() => finishCheck!(() => true))
    expect(reload.hasAttribute('disabled')).toBe(false)
    expect(reloadPage).not.toHaveBeenCalled()
    fireEvent.click(reload)
    expect(reloadPage).toHaveBeenCalledOnce()
  } finally {
    drained.mockRestore()
  }
})

describe('wizard', () => {
  it('Back from step 3 shows the created organization read-only', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    serve({
      '/api/v1/session': () => Response.json(signedIn),
      '/api/v1/orgs': () => Response.json({ orgs: [] }),
      '/api/v1/cmd/org.CreateOrg': () =>
        Response.json({ result: { orgId: ORG, name: "Vipin's space", workspaces: [] } }),
    })
    renderAt('/new-org')
    fireEvent.change(await screen.findByLabelText('Organization name'), { target: { value: "Vipin's space" } })
    fireEvent.click(screen.getByRole('button', { name: /Continue/ }))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1100)
    })
    expect(await screen.findByRole('heading', { name: 'Just you, or a team?' })).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: /Back/ }))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1100)
    })
    const field = (await screen.findByLabelText('Organization name')) as HTMLInputElement
    expect(field.value).toBe("Vipin's space")
    expect(field.readOnly).toBe(true)
  })
})
