import { createMemoryHistory } from '@tanstack/react-router'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { App } from '../../App'
import type { TokenJSON } from '../../data/client'
import { createQueryClient } from '../../data/queries'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const ORG = '0198c9a0-0000-7000-8000-000000000001'
const SECOND = '0198c9a0-0000-7000-8000-000000000002'
const SECRET = 'nuc_ABCDEFGHIJKLMNOPQRSTUVWXYZ234567ABCDEFGHIJKLMNOPQRST'

const token = (id: string, name: string, more: Partial<TokenJSON> = {}): TokenJSON => ({
  id,
  name,
  prefixHint: 'ABCDEFGH',
  createdAt: '2026-11-20T10:00:00Z',
  lastUsedAt: null,
  revokedAt: null,
  ...more,
})

type Sent = { name: string; payload: Record<string, string> }
type Answer = (payload: Record<string, string>) => Response

/** A server holding `tokens`; `answers` overrides a command's reply, one use each. */
function server({ tokens = [] as TokenJSON[], orgs = [ORG], kbEnabled = true } = {}) {
  // `listGate` holds back the token list until it resolves.
  const state = { tokens, sent: [] as Sent[], answers: [] as Answer[], read: [] as string[], listGate: Promise.resolve() }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      state.read.push(url)
      if (url === '/api/v1/session') return Response.json({ setupRequired: false, user: { id: 'r', username: 'root', root: true }, csrfToken: 'c' })
      if (url === '/api/v1/settings/single-key-shortcuts') return Response.json({ enabled: true })
      if (url === '/healthz') return Response.json({ status: 'ok' })
      if (url === '/api/v1/orgs') return Response.json({ orgs: orgs.map((id, i) => ({ id, name: `Org ${i + 1}` })) })
      const org = orgs.findIndex((id) => url === `/api/v1/orgs/${id}`)
      if (org >= 0)
        return Response.json({
          id: orgs[org],
          name: `Org ${org + 1}`,
          mode: 'solo',
          workspaces: [{ id: 'w', name: `Space ${org + 1}`, kbEnabled, kbId: 'k', homeFolderId: 'h' }],
        })
      if (url === '/api/v1/tokens') {
        await state.listGate
        return Response.json({ tokens: state.tokens, activeCount: state.tokens.filter((t) => !t.revokedAt).length })
      }
      if (url.startsWith('/api/v1/cmd/')) {
        const name = url.slice('/api/v1/cmd/'.length)
        const { payload } = JSON.parse(String(init!.body)) as { payload: Record<string, string> }
        state.sent.push({ name, payload })
        const answer = state.answers.shift()
        if (answer) return answer(payload)
        if (name === 'org.CreateAccessToken') {
          state.tokens = [token(payload.tokenId, payload.name), ...state.tokens]
          return Response.json({ result: { id: payload.tokenId, name: payload.name, token: SECRET } })
        }
        if (name === 'org.RevokeAccessToken') {
          state.tokens = state.tokens.map((t) => (t.id === payload.tokenId ? { ...t, revokedAt: '2026-11-28T10:00:00Z' } : t))
          return Response.json({ result: { id: payload.tokenId, revoked: true } })
        }
      }
      return Response.json({ code: 'not_found', message: url }, { status: 404 })
    }),
  )
  return state
}

function renderAt(path: string) {
  window.scrollTo = () => {}
  const qc = createQueryClient()
  const history = createMemoryHistory({ initialEntries: [path] })
  render(<App history={history} queryClient={qc} />)
  return { qc, history }
}

const nameField = () => screen.findByLabelText('Token name') as Promise<HTMLInputElement>

async function create(name: string) {
  fireEvent.change(await nameField(), { target: { value: name } })
  fireEvent.click(screen.getByTestId('create-token'))
}

// The avatar menu measures itself.
const stubResizeObserver = () =>
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )

const findAvatar = () => screen.findByRole('button', { name: 'root (@root), account menu' })

describe('access tokens screen', () => {
  it('shows a new token once with Copy, the warning and connection snippets, and keeps the secret nowhere', async () => {
    const s = server()
    const written: string[] = []
    vi.stubGlobal('navigator', { ...window.navigator, clipboard: { writeText: async (t: string) => void written.push(t) } })
    const { qc, history } = renderAt('/settings/tokens')
    expect((await screen.findByTestId('tokens-empty')).textContent).toBe('No access tokens yet.')
    await create('  Claude Code  ')

    expect((await screen.findByTestId('new-token')).textContent).toBe(SECRET)
    expect(screen.getByText("You won't see this token again.")).toBeTruthy()
    expect(screen.getByTestId('claude-command').textContent).toBe(
      `claude mcp add --transport http nucleus ${window.location.origin}/mcp --header "Authorization: Bearer ${SECRET}"`,
    )
    expect(JSON.parse(screen.getByTestId('mcp-config').textContent!)).toEqual({
      mcpServers: { nucleus: { type: 'http', url: `${window.location.origin}/mcp`, headers: { Authorization: `Bearer ${SECRET}` } } },
    })
    expect(s.sent).toEqual([{ name: 'org.CreateAccessToken', payload: { tokenId: s.sent[0].payload.tokenId, name: 'Claude Code' } }])
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Copy token' }))
    fireEvent.click(screen.getByRole('button', { name: 'Copy token' }))
    await waitFor(() => expect(written).toEqual([SECRET]))
    await waitFor(() => expect(screen.getByTestId('announcer').textContent).toBe('Copied the token'))

    // The list shows the name, the hint and "Never used"; the caches and storage never hold the secret.
    const row = await screen.findByTestId('token-row')
    expect(row.textContent).toContain('Claude Code')
    expect(row.textContent).toContain('nuc_ABCDEFGH…')
    expect(row.textContent).toContain('Never used')
    const cached = JSON.stringify([
      qc.getQueryCache().getAll().map((q) => q.state.data),
      qc.getMutationCache().getAll().map((m) => m.state),
      { ...window.localStorage },
      { ...window.sessionStorage },
      history.location.state,
    ])
    expect(cached).not.toContain(SECRET)

    // Leaving and coming back: gone.
    await act(async () => history.push(`/o/${ORG}`))
    await waitFor(() => expect(screen.queryByTestId('tokens-screen')).toBeNull())
    await act(async () => history.push('/settings/tokens'))
    await screen.findByTestId('token-row')
    expect(screen.queryByTestId('new-token')).toBeNull()
    expect(document.body.textContent).not.toContain(SECRET)
  })

  it('forgets the secret on Done, and when the page is put aside', async () => {
    server()
    renderAt('/settings/tokens')
    await create('one')
    await screen.findByTestId('new-token')
    fireEvent.click(screen.getByTestId('token-done'))
    expect(screen.queryByTestId('new-token')).toBeNull()
    expect(document.activeElement).toBe(await nameField())
    await create('two')
    await screen.findByTestId('new-token')
    await act(async () => void window.dispatchEvent(new Event('pagehide')))
    expect(document.body.textContent).not.toContain(SECRET)
  })

  it('refuses an empty name here and a taken one with the server’s reason', async () => {
    const s = server()
    renderAt('/settings/tokens')
    await create('   ')
    expect(screen.getByTestId('token-error').textContent).toBe('Give the token a name.')
    expect(s.sent).toHaveLength(0)
    s.answers.push(() => Response.json({ code: 'conflict', message: 'x', details: { reason: 'name_taken' } }, { status: 409 }))
    await create('Cursor')
    await waitFor(() => expect(screen.getByTestId('token-error').textContent).toBe('You already have an active token with that name.'))
    expect((await nameField()).value).toBe('Cursor')
    // A refused create is spent: the next one has a new tokenId.
    fireEvent.click(screen.getByTestId('create-token'))
    await screen.findByTestId('new-token')
    expect(s.sent[1].payload.tokenId).not.toBe(s.sent[0].payload.tokenId)
  })

  it('retries a lost create with the same tokenId and says to revoke it when the secret is gone', async () => {
    const s = server()
    s.answers.push(
      () => new Response('x', { status: 502 }),
      (p) => Response.json({ result: { id: p.tokenId, name: p.name } }),
    )
    renderAt('/settings/tokens')
    await create('Codex')
    await waitFor(() => expect(screen.getByTestId('token-error').textContent).toBe('Nucleus couldn’t be reached. Try again.'))
    fireEvent.click(screen.getByTestId('create-token'))
    await waitFor(() =>
      expect(screen.getByTestId('token-error').textContent).toBe(
        '“Codex” was created, but its token can’t be shown again. Revoke it and create another.',
      ),
    )
    expect(s.sent[1].payload.tokenId).toBe(s.sent[0].payload.tokenId)
    expect(screen.queryByTestId('new-token')).toBeNull()
  })

  it('selects the text to copy by hand when the clipboard refuses', async () => {
    server()
    vi.stubGlobal('navigator', { ...window.navigator, clipboard: { writeText: () => Promise.reject(new Error('denied')) } })
    renderAt('/settings/tokens')
    await create('one')
    const button = await screen.findByRole('button', { name: 'Copy token' })
    fireEvent.click(button)
    // jsdom has no IndexedDB, so the separate storage warning is expected.
    expect(screen.getByTestId('storage-notice').textContent).toContain('could not be safely stored')
    await waitFor(() => expect(screen.getByText('Couldn’t copy. The token is selected: copy it from there.').getAttribute('role')).toBe('alert'))
    expect(window.getSelection()!.toString()).toBe(SECRET)
    expect(button.textContent).toBe('Copy')
  })

  it('gives an edited name a new tokenId after a lost create', async () => {
    const s = server()
    s.answers.push(() => new Response('x', { status: 502 }))
    renderAt('/settings/tokens')
    await create('Codex')
    await waitFor(() => expect(screen.getByTestId('token-error').textContent).toBe('Nucleus couldn’t be reached. Try again.'))
    await create('Codex 2')
    await screen.findByTestId('new-token')
    expect(s.sent[1].payload.tokenId).not.toBe(s.sent[0].payload.tokenId)
  })

  it('lists a token whose create answer was lost, without a retry', async () => {
    const s = server()
    renderAt('/settings/tokens')
    await screen.findByTestId('tokens-empty')
    s.answers.push((p) => {
      s.tokens = [token(p.tokenId, p.name)]
      return new Response('x', { status: 502 })
    })
    await create('Codex')
    expect((await screen.findByTestId('token-row')).textContent).toContain('Codex')
    expect(s.sent).toHaveLength(1)
  })

  it('refreshes the list after a lost revoke, and shows the error without waiting for it', async () => {
    const s = server({ tokens: [token('t1', 'Claude Code')] })
    renderAt('/settings/tokens')
    fireEvent.click(await screen.findByRole('button', { name: 'Revoke Claude Code' }))
    let release = () => {}
    s.answers.push(() => {
      s.tokens = [token('t1', 'Claude Code', { revokedAt: '2026-11-28T10:00:00Z' })]
      s.listGate = new Promise<void>((resolve) => (release = resolve))
      return new Response('x', { status: 502 })
    })
    fireEvent.click(await screen.findByTestId('confirm-revoke'))
    await waitFor(() => expect(screen.getByTestId('revoke-dialog').textContent).toContain('Nucleus couldn’t be reached. Try again.'))
    expect(screen.getByTestId('token-row').hasAttribute('data-revoked')).toBe(false)
    await act(async () => release())
    fireEvent.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.getByTestId('token-row').hasAttribute('data-revoked')).toBe(true))
    expect(s.sent).toHaveLength(1)
  })

  it('revokes only after confirmation, starting on Cancel, and lists the token dimmed with no actions', async () => {
    const s = server({
      tokens: [
        token('t2', 'Cursor', { lastUsedAt: new Date(Date.now() - 5 * 60_000).toISOString() }),
        token('t1', 'Claude Code'),
        token('t0', 'Old', { revokedAt: '2026-11-21T00:00:00Z' }),
      ],
    })
    renderAt('/settings/tokens')
    const rows = await screen.findAllByTestId('token-row')
    expect(within(rows[0]).getByTestId('token-used').textContent).toMatch(/^Last used 5 min ago, .*\d{4}/)
    expect(within(rows[1]).getByTestId('token-used').textContent).toBe('Never used')
    expect(rows[2].hasAttribute('data-revoked')).toBe(true)
    expect(within(rows[2]).queryByRole('button')).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: 'Revoke Cursor' }))
    const dialog = await screen.findByRole('alertdialog')
    await waitFor(() => expect(document.activeElement).toBe(within(dialog).getByRole('button', { name: 'Cancel' })))
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
    expect(s.sent).toHaveLength(0)
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Revoke Cursor' })))

    // A failure keeps the dialog open with the reason.
    s.answers.push(() => new Response('x', { status: 503 }))
    fireEvent.click(screen.getByRole('button', { name: 'Revoke Cursor' }))
    fireEvent.click(await screen.findByTestId('confirm-revoke'))
    await waitFor(() => expect(screen.getByTestId('revoke-dialog').textContent).toContain('Nucleus couldn’t be reached. Try again.'))
    fireEvent.click(screen.getByTestId('confirm-revoke'))
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull())
    expect(s.sent.at(-1)).toEqual({ name: 'org.RevokeAccessToken', payload: { tokenId: 't2' } })
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Revoke Cursor' })).toBeNull())
    expect(screen.getAllByTestId('token-row')[0].hasAttribute('data-revoked')).toBe(true)
    // Focus moves to the next active row.
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Revoke Claude Code' })))
    // With none left, to the list heading.
    fireEvent.click(screen.getByRole('button', { name: 'Revoke Claude Code' }))
    fireEvent.click(await screen.findByTestId('confirm-revoke'))
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('heading', { name: 'Your tokens' })))
  })

  it('sits beside the rail of the organization it was opened from, even with its knowledge base off', async () => {
    server({ orgs: [ORG, SECOND], kbEnabled: false })
    renderAt(`/settings/tokens?org=${SECOND}`)
    expect(await screen.findByRole('heading', { name: 'Access tokens' })).toBeTruthy()
    expect((await screen.findByTestId('workspace-name')).textContent).toBe('Space 2')
    expect(screen.queryByTestId('kb-off')).toBeNull()
  })

  it('falls back to the first organization, and to the plain shell without one', async () => {
    server({ orgs: [ORG, SECOND] })
    renderAt('/settings/tokens?org=unknown')
    expect((await screen.findByTestId('workspace-name')).textContent).toBe('Space 1')
    cleanup()
    server({ orgs: [] })
    renderAt('/settings/tokens')
    expect(await screen.findByRole('heading', { name: 'Access tokens' })).toBeTruthy()
    expect(screen.queryByRole('navigation', { name: 'Workspace' })).toBeNull()
  })
})

describe('avatar menu', () => {
  it('offers Access tokens with the active count, and Sign out', async () => {
    stubResizeObserver()
    const s = server({ tokens: [token('a', 'a'), token('b', 'b'), token('c', 'c', { revokedAt: '2026-11-21T00:00:00Z' })], kbEnabled: false })
    const { history } = renderAt(`/o/${ORG}`)
    const avatar = await screen.findByRole('button', { name: 'root (@root), account menu' })
    await waitFor(() => expect(s.read).toContain('/api/v1/tokens'))
    fireEvent.keyDown(avatar, { key: 'Enter' })
    const item = await screen.findByRole('menuitem', { name: 'Access tokens (2)' })
    expect(screen.getByRole('menuitem', { name: 'Sign out' })).toBeTruthy()
    fireEvent.click(item)
    await waitFor(() => expect(history.location.pathname).toBe('/settings/tokens'))
    expect(history.location.search).toContain(ORG)
    const heading = await screen.findByRole('heading', { name: 'Access tokens' })
    await waitFor(() => expect(document.activeElement).toBe(heading))
  })

  it('keeps focus on the avatar, with no heading hand-off, when already on the screen', async () => {
    stubResizeObserver()
    server()
    renderAt(`/settings/tokens?org=${ORG}`)
    await screen.findByTestId('tokens-empty')
    const avatar = await findAvatar()
    fireEvent.keyDown(avatar, { key: 'Enter' })
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Access tokens (0)' }))
    await waitFor(() => expect(screen.queryByRole('menu')).toBeNull())
    await waitFor(() => expect(document.activeElement).toBe(avatar))
    // Nothing is pending to take focus from Copy token.
    await create('one')
    const copy = await screen.findByRole('button', { name: 'Copy token' })
    await act(async () => {})
    expect(document.activeElement).toBe(copy)
  })

  it('hands no focus on for a modified click, which opens elsewhere', async () => {
    stubResizeObserver()
    server({ kbEnabled: false })
    const { history } = renderAt(`/o/${ORG}`)
    const avatar = await findAvatar()
    // jsdom can't open a link in another tab or window: keep it from trying.
    const stay = (e: Event) => e.preventDefault()
    window.addEventListener('click', stay)
    try {
      for (const modifier of ['metaKey', 'ctrlKey', 'shiftKey', 'altKey']) {
        fireEvent.keyDown(avatar, { key: 'Enter' })
        fireEvent.click(await screen.findByRole('menuitem', { name: 'Access tokens (0)' }), { [modifier]: true })
        await waitFor(() => expect(screen.queryByRole('menu')).toBeNull())
        await waitFor(() => expect(document.activeElement).toBe(avatar))
        expect(history.location.pathname).toBe(`/o/${ORG}`)
      }
    } finally {
      window.removeEventListener('click', stay)
    }
    await act(async () => history.push('/settings/tokens'))
    const heading = await screen.findByRole('heading', { name: 'Access tokens' })
    await act(async () => {})
    expect(document.activeElement).not.toBe(heading)
  })
})
