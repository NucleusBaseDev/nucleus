import { createMemoryHistory } from '@tanstack/react-router'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { App } from '../../App'
import type { UserJSON } from '../../data/client'
import { createQueryClient } from '../../data/queries'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

type Sent = { name: string; payload: Record<string, unknown> }

/** A server where the signed-in user is `me`, listing `users`; `answer` replies to commands. */
function server(me: { root: boolean; managesUsers?: boolean }, users: UserJSON[] = [], answer?: (name: string, payload: Record<string, unknown>) => Response | undefined) {
  const state = { sent: [] as Sent[], users }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (url === '/api/v1/session')
        return Response.json({ setupRequired: false, user: { id: 'me', username: me.root ? 'root' : 'meera', ...me }, csrfToken: 'c' })
      if (url === '/healthz') return Response.json({ status: 'ok' })
      if (url === '/api/v1/orgs') return Response.json({ orgs: [] })
      if (url === '/api/v1/users') return Response.json({ users: state.users })
      if (url.startsWith('/api/v1/cmd/')) {
        const name = url.slice('/api/v1/cmd/'.length)
        const { payload } = JSON.parse(String(init!.body)) as { payload: Record<string, unknown> }
        state.sent.push({ name, payload })
        const a = answer?.(name, payload)
        if (a) return a
        if (name === 'org.SetOrgCreator') {
          state.users = state.users.map((u) => (u.id === payload.userId ? { ...u, createsOrgs: payload.allowed as boolean } : u))
          return Response.json({ result: { userId: payload.userId, allowed: payload.allowed, changed: true } })
        }
        return Response.json({ result: { userId: payload.userId ?? 'me', sessionsEnded: 2 } })
      }
      return Response.json({ code: 'not_found', message: url }, { status: 404 })
    }),
  )
  return state
}

function renderAt(path: string) {
  window.scrollTo = () => {}
  render(<App history={createMemoryHistory({ initialEntries: [path] })} queryClient={createQueryClient()} />)
}

const user = (id: string, username: string, more: Partial<UserJSON> = {}): UserJSON => ({ id, username, createdAt: '2026-12-01T10:00:00Z', ...more })

const type = (testId: string, value: string) => fireEvent.change(screen.getByTestId(testId), { target: { value } })

describe('password screen', () => {
  it('changes the password with the current one and says the other sessions ended', async () => {
    const s = server({ root: false })
    renderAt('/settings/password')
    await screen.findByTestId('password-screen')
    type('current-password', 'my current password')
    type('new-password', 'my brand new password')
    type('confirm-password', 'my brand new password')
    fireEvent.click(screen.getByTestId('change-password'))
    expect((await screen.findByTestId('password-done')).textContent).toContain('Password changed. Your 2 other sessions were signed out.')
    expect(s.sent).toEqual([{ name: 'org.ChangePassword', payload: { currentPassword: 'my current password', password: 'my brand new password' } }])
    expect((screen.getByTestId('new-password') as HTMLInputElement).value).toBe('')
    // Password managers know whose password this is.
    expect((document.querySelector('input[autocomplete="username"]') as HTMLInputElement).value).toBe('meera')
    expect(screen.getByTestId('current-password').getAttribute('autocomplete')).toBe('current-password')
    expect(screen.getByTestId('new-password').getAttribute('autocomplete')).toBe('new-password')
  })

  it('shows a wrong current password in place and keeps the form', async () => {
    server({ root: false }, [], () =>
      Response.json({ code: 'validation', message: 'wrong', details: { reason: 'current_password' } }, { status: 400 }),
    )
    renderAt('/settings/password')
    await screen.findByTestId('password-screen')
    type('current-password', 'not my password')
    type('new-password', 'my brand new password')
    type('confirm-password', 'my brand new password')
    fireEvent.click(screen.getByTestId('change-password'))
    expect((await screen.findByTestId('auth-error')).textContent).toContain('That isn’t your current password.')
    expect((screen.getByTestId('current-password') as HTMLInputElement).value).toBe('not my password')
    expect((screen.getByTestId('new-password') as HTMLInputElement).value).toBe('my brand new password')
    expect(screen.getByTestId('current-password').getAttribute('aria-invalid')).toBe('true')
    await waitFor(() => expect(document.activeElement).toBe(screen.getByTestId('current-password')))
  })

  it('checks length and the confirmation before sending, and reports the rate limit', async () => {
    const s = server({ root: false }, [], () =>
      Response.json({ code: 'rate_limited', message: 'slow', details: { retryAfterSeconds: 600 } }, { status: 429 }),
    )
    renderAt('/settings/password')
    await screen.findByTestId('password-screen')
    type('current-password', 'my current password')
    type('new-password', 'short')
    fireEvent.click(screen.getByTestId('change-password'))
    expect((await screen.findByTestId('auth-error')).textContent).toContain('at least 12 characters')
    type('new-password', 'my brand new password')
    type('confirm-password', 'something else here')
    fireEvent.click(screen.getByTestId('change-password'))
    expect((await screen.findByTestId('auth-error')).textContent).toContain('don’t match')
    expect(s.sent).toEqual([])
    type('confirm-password', 'my brand new password')
    fireEvent.click(screen.getByTestId('change-password'))
    expect((await screen.findByTestId('auth-error')).textContent).toContain('Too many tries. Try again in 10 minutes.')
  })
})

describe('users screen: reset and create-organization', () => {
  it('offers reset only where the server would accept it, confirms first and reports the sessions ended', async () => {
    const s = server({ root: false, managesUsers: true }, [
      user('me', 'meera', { you: true }),
      user('a', 'arjun', { canManage: true }),
      user('b', 'bala', { createsOrgs: true }),
    ])
    renderAt('/settings/users')
    const rows = await screen.findAllByTestId('user-row')
    expect(within(rows[0]).queryByTestId('reset-password')).toBeNull()
    expect(within(rows[2]).queryByTestId('reset-password')).toBeNull()
    expect(within(rows[2]).getByTestId('user-creates-orgs').textContent).toContain('Can create organizations')
    // Only root toggles the permission.
    expect(screen.queryByTestId('user-creator-toggle')).toBeNull()

    fireEvent.click(within(rows[1]).getByRole('button', { name: 'Reset password for arjun' }))
    const dialog = await screen.findByTestId('reset-password-dialog')
    expect(dialog.textContent).toContain('access tokens keep working')
    type('reset-new-password', 'arjun new password')
    type('reset-confirm-password', 'arjun other password')
    fireEvent.click(within(dialog).getByTestId('confirm-reset-password'))
    expect((await within(dialog).findByTestId('reset-confirm-error')).textContent).toContain('don’t match')
    expect(s.sent).toEqual([])
    type('reset-confirm-password', 'arjun new password')
    fireEvent.click(within(dialog).getByTestId('confirm-reset-password'))
    expect((await screen.findByTestId('users-notice')).textContent).toContain('Password reset for arjun. Their 2 sessions were signed out.')
    expect(s.sent).toEqual([{ name: 'org.ResetPassword', payload: { userId: 'a', password: 'arjun new password' } }])
    await waitFor(() => expect(document.activeElement).toBe(within(rows[1]).getByRole('button', { name: 'Reset password for arjun' })))
  })

  it('lets root grant and revoke the create-organization permission per user', async () => {
    const s = server({ root: true, managesUsers: true }, [
      user('me', 'root', { root: true, you: true, createsOrgs: true }),
      user('a', 'arjun', { canManage: true }),
    ])
    renderAt('/settings/users')
    const rows = await screen.findAllByTestId('user-row')
    expect(within(rows[0]).queryByTestId('user-creator-toggle')).toBeNull()
    const toggle = within(rows[1]).getByRole('checkbox', { name: 'Can create organizations' })
    expect((toggle as HTMLInputElement).checked).toBe(false)
    fireEvent.click(toggle)
    await waitFor(() => expect((within(screen.getAllByTestId('user-row')[1]).getByRole('checkbox') as HTMLInputElement).checked).toBe(true))
    expect(s.sent).toEqual([{ name: 'org.SetOrgCreator', payload: { userId: 'a', allowed: true } }])
  })
})

describe('users screen: deactivate and activate', () => {
  const people = [user('me', 'meera', { you: true }), user('a', 'arjun', { canManage: true }), user('b', 'bala')]
  const button = (name: string) => screen.getByRole('button', { name })

  it('confirms by name, says what ended, and activates again from the same button', async () => {
    const s = server({ root: false, managesUsers: true }, people, (name, { userId, active }) => {
      if (name !== 'org.SetUserActive') return undefined
      s.users = s.users.map((u) => (u.id === userId ? { ...u, deactivated: !active || undefined } : u))
      return Response.json({ result: { userId, active, changed: true, sessionsEnded: active ? 0 : 2, tokensRevoked: active ? 0 : 1 } })
    })
    renderAt('/settings/users')
    await screen.findAllByTestId('user-row')
    // Only where the server would accept it: not oneself, nor someone out of reach.
    expect(screen.getAllByTestId('user-active')).toHaveLength(1)

    fireEvent.click(button('Deactivate arjun'))
    const dialog = await screen.findByRole('dialog', { name: 'Deactivate arjun?' })
    for (const words of ['signed out everywhere', 'access tokens end for good', 'issues assigned to them stay', 'activate them again']) expect(dialog.textContent).toContain(words)
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(document.activeElement).toBe(button('Deactivate arjun')))
    expect(s.sent).toEqual([])

    fireEvent.click(button('Deactivate arjun'))
    fireEvent.click(await screen.findByTestId('deactivate-dialog-confirm'))
    expect((await screen.findByTestId('users-notice')).textContent).toBe('arjun is deactivated. 2 sessions and 1 access token ended.')
    // The announcer speaks on the next frame.
    await waitFor(() => expect(screen.getByTestId('announcer').textContent).toContain('arjun is deactivated'))
    await waitFor(() => expect(document.activeElement).toBe(button('Activate arjun')))
    expect(screen.getAllByTestId('user-row')[1].textContent).toContain('Deactivated')

    fireEvent.click(button('Activate arjun'))
    await waitFor(() => expect(screen.getByTestId('users-notice').textContent).toContain('arjun is active again'))
    expect(screen.getAllByTestId('user-row')[1].textContent).not.toContain('Deactivated')
    expect(s.sent.map((c) => c.payload)).toEqual([{ userId: 'a', active: false }, { userId: 'a', active: true }])
  })

  it('keeps the dialog open with the reason when the server refuses', async () => {
    server({ root: false, managesUsers: true }, people, () => Response.json({ code: 'not_found', message: 'no' }, { status: 404 }))
    renderAt('/settings/users')
    await screen.findAllByTestId('user-row')
    fireEvent.click(button('Deactivate arjun'))
    fireEvent.click(await screen.findByTestId('deactivate-dialog-confirm'))
    expect((await screen.findByTestId('deactivate-dialog-error')).textContent).toBe('Not found or no access.')
    expect(screen.getByTestId('deactivate-dialog-confirm').getAttribute('aria-disabled')).toBeNull()
  })
})

describe('no organization yet', () => {
  it('offers Create organization to a holder of the permission, without Manage users', async () => {
    server({ root: false, createsOrgs: true } as { root: boolean })
    renderAt('/')
    expect(await screen.findByTestId('no-org')).toBeTruthy()
    expect(screen.getByRole('link', { name: /Create organization/ })).toBeTruthy()
    expect(screen.queryByTestId('manage-users')).toBeNull()
  })
})
