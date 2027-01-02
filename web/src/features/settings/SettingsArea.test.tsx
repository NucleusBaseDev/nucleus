import { createMemoryHistory } from '@tanstack/react-router'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { App } from '../../App'
import type { AccessJSON } from '../../data/client'
import { createQueryClient } from '../../data/queries'
import { IS_MAC } from '../../ui/commands/catalog'
import { setSurface } from '../palette/state'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  localStorage.clear()
  setSurface(null)
})

const ORG = 'o'
type Who = { projectsFail?: boolean; root?: boolean; managesUsers?: boolean; createsOrgs?: boolean; access?: Partial<AccessJSON>; settings?: object[] }

const workspaces = [
  { id: 'w1', name: 'Design', kbId: 'kb1', homeFolderId: 'h1', kbEnabled: true },
  { id: 'w2', name: 'Build', kbId: 'kb2', homeFolderId: 'h2', kbEnabled: true },
]
const project = { id: 'p', workspaceId: 'w2', name: 'Shed', keyPrefix: 'SHD', openCount: 0 }
const upload = { key: 'upload_limit', type: 'megabytes', value: 25, state: 'overridden', source: 'instance', inheritedSource: 'default', settable: true, locked: false, levels: ['instance', 'org', 'workspace'] }
const logo = { key: 'logo', type: 'logo', value: null, state: 'inherited', source: 'default', inheritedSource: 'default', settable: true, locked: false, levels: ['org', 'workspace', 'project'] }

function open(path: string, { root = false, managesUsers = false, createsOrgs = false, access = {}, settings = [upload, logo], projectsFail = false }: Who = { root: true }, phone = false) {
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  const width = { phone, tell: new Set<() => void>() }
  vi.stubGlobal('matchMedia', (query: string) => ({
    get matches() { return query === '(width < 600px)' && width.phone },
    addEventListener: (_: string, fn: () => void) => width.tell.add(fn),
    removeEventListener: (_: string, fn: () => void) => width.tell.delete(fn),
  }))
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    const at = url.split('?')[0]
    if (at === '/api/v1/session') return Response.json({ user: { id: 'me', username: 'me', root, managesUsers, createsOrgs }, csrfToken: 'c' })
    if (at === '/api/v1/orgs') return Response.json({ orgs: [{ id: ORG, name: 'Acme' }] })
    if (at === `/api/v1/orgs/${ORG}`) return Response.json({ id: ORG, name: 'Acme', rootAccess: false, workspaces })
    if (at === `/api/v1/orgs/${ORG}/access`) return Response.json({ role: 'none', grants: [], ...access })
    if (projectsFail && /\/projects$/.test(at)) return Response.json({ code: 'internal' }, { status: 500 })
    if (at === `/api/v1/o/${ORG}/w/w2/projects`) return Response.json({ projects: [project] })
    if (/\/w\/w\d\/projects$/.test(at)) return Response.json({ projects: [] })
    if (/\/trash$/.test(at)) return Response.json({ items: [] })
    if (at === '/api/v1/settings') return Response.json({ level: 'workspace', canEdit: true, settings })
    if (at === '/api/v1/settings/single-key-shortcuts') return Response.json({ enabled: true })
    if (at === '/api/v1/tokens') return Response.json({ tokens: [] })
    return Response.json({ code: 'not_found' }, { status: 404 })
  }))
  window.scrollTo = () => {}
  const history = createMemoryHistory({ initialEntries: [`/o/${ORG}/search`, path], initialIndex: 1 })
  render(<App history={history} queryClient={createQueryClient()} />)
  const resize = (to: boolean) => act(() => {
    width.phone = to
    width.tell.forEach((fn) => fn())
  })
  return { history, resize }
}

const sideMenu = () => screen.findByRole('navigation', { name: 'Settings menu' })
/** The menu's entries by group, once the one that tells everything is read is there. */
async function entries(last: string) {
  const nav = within(await sideMenu())
  await nav.findByRole('link', { name: last })
  return Object.fromEntries(nav.getAllByRole('list').map((list) => [
    document.getElementById(list.getAttribute('aria-labelledby')!)!.textContent,
    within(list).getAllByRole('link').map((a) => a.textContent),
  ]))
}
const heading = (name: string) => screen.findByRole('heading', { level: 1, name })
const YOU = ['Password', 'Access tokens', 'Appearance', 'Accessibility']

describe('the menu', () => {
  it('shows root everything', async () => {
    open('/settings/password')
    expect(await entries('Trash')).toEqual({
      You: YOU,
      Workspace: ['General', 'Theme', 'Projects', 'Statuses and types', 'Members', 'Trash'],
      Instance: ['Organizations', 'Users', 'Backups', 'Audit log'],
    })
  })

  it('shows an admin what they administer', async () => {
    open('/settings/password', { managesUsers: true, access: { role: 'admin' } })
    expect(await entries('Trash')).toEqual({
      You: YOU,
      Workspace: ['General', 'Theme', 'Projects', 'Statuses and types', 'Members', 'Trash'],
      Instance: ['Users'],
    })
  })

  it('shows an editor the trash too', async () => {
    open('/settings/password', { access: { role: 'editor' } })
    expect(await entries('Trash')).toEqual({ You: YOU, Workspace: ['General', 'Theme', 'Projects', 'Statuses and types', 'Trash'] })
  })

  it('leads someone who edits one workspace to its trash, from the organization too', async () => {
    const access = { role: 'read_only', grants: [{ resourceKind: 'workspace', resourceId: 'w2', role: 'editor' }] } as Partial<AccessJSON>
    open(`/settings/password?org=${ORG}&level=org`, { access })
    await entries('Trash')
    expect(within(await sideMenu()).getByRole('link', { name: 'Trash' }).getAttribute('href')).toBe(`/settings/trash?org=${ORG}&level=workspace&id=w2`)
  })

  it('keeps the organization’s trash for its admins', async () => {
    open(`/settings/password?org=${ORG}&level=org`, { access: { role: 'admin' } })
    await entries('Trash')
    expect(within(await sideMenu()).getByRole('link', { name: 'Trash' }).getAttribute('href')).toBe(`/settings/trash?org=${ORG}&level=org`)
  })

  it('shows a reader what they can read, and who may create organizations those', async () => {
    open('/settings/password', { createsOrgs: true, access: { role: 'read_only' } })
    expect(await entries('Theme')).toEqual({
      You: YOU,
      Workspace: ['General', 'Theme', 'Projects', 'Statuses and types'],
      Instance: ['Organizations'],
    })
  })

  it('leaves only General, which says why, without a level to read', async () => {
    open('/settings/password', { access: { grants: [{ resourceKind: 'kb', resourceId: 'kb1', role: 'read_only' }] as AccessJSON['grants'] } })
    expect(await entries('General')).toEqual({ You: YOU, Workspace: ['General'] })
    fireEvent.click(screen.getByRole('link', { name: 'General' }))
    expect(await screen.findByText('There are no settings for you to view in this organization.')).toBeTruthy()
  })
})

describe('the addresses', () => {
  it.each([
    [`/settings/level?org=${ORG}&level=workspace&id=w2`, 'General', `/settings/general?org=${ORG}&level=workspace&id=w2`],
    [`/settings/level?org=${ORG}&level=org`, 'General', `/settings/general?org=${ORG}&level=org`],
    [`/settings/tokens?org=${ORG}`, 'Access tokens', `/settings/tokens?org=${ORG}`],
    [`/audit?org=${ORG}`, 'Audit log', `/settings/audit?org=${ORG}`],
    [`/o/${ORG}/w/w2/trash`, 'Trash', `/settings/trash?org=${ORG}&level=workspace&id=w2`],
  ])('%s still leads there, and Back leaves it', async (old, title, now) => {
    const { history } = open(old)
    await heading(title)
    expect(history.location.href).toBe(now)
    act(() => history.back())
    await waitFor(() => expect(history.location.pathname).toBe(`/o/${ORG}/search`))
  })

  it('keeps the rail in the workspace the address names', async () => {
    open(`/settings/tokens?org=${ORG}&level=project&id=p`)
    await heading('Access tokens')
    expect((await screen.findByTestId('workspace-name')).textContent).toBe('Build')
  })

  it.each([
    ['backups', 'Only root makes backups.'],
    ['audit', 'Only root can view the audit log.'],
    ['organizations', 'Only root and people who may create organizations see this list.'],
    ['members', 'You don’t administer anything in this organization.'],
    [`trash?org=${ORG}&level=org`, 'Only an admin of the organization sees its deleted workspaces.'],
  ])('a screen refuses a reader itself: %s', async (path, text) => {
    open(`/settings/${path}`, { access: { role: 'read_only' } })
    expect(await screen.findByText(text)).toBeTruthy()
  })
})

it('says that a workspace’s projects couldn’t be read, not that there are none', async () => {
  open(`/settings/projects?org=${ORG}&level=workspace&id=w2`, { root: true, projectsFail: true })
  expect(await screen.findByText('Projects couldn’t be loaded.', undefined, { timeout: 5000 })).toBeTruthy()
  expect(screen.queryByText('No projects yet.')).toBeNull()
  expect(screen.queryByTestId('settings-new-project')).toBeNull()
})

describe('moving around', () => {
  it('marks the open entry, keeps the level and goes back to where you were', async () => {
    const { history } = open(`/settings/general?org=${ORG}&level=project&id=p`)
    await heading('General')
    const nav = await sideMenu()
    for (const name of ['Theme', 'Password', 'Statuses and types']) {
      fireEvent.click(within(nav).getByRole('link', { name }))
      const title = await heading(name)
      await waitFor(() => expect(document.activeElement).toBe(title))
      expect(within(nav).getAllByRole('link').filter((a) => a.hasAttribute('aria-current')).map((a) => a.textContent)).toEqual([name])
      expect(screen.getByRole('navigation', { name: 'Settings menu' })).toBe(nav)
    }
    expect(history.location.href).toBe(`/settings/statuses?org=${ORG}&level=project&id=p`)
    act(() => history.back())
    await waitFor(() => expect(history.location.pathname).toBe(`/o/${ORG}/search`))
  })

  it('opens the menu first on the phone, and keeps the entry when the width changes', async () => {
    const { history, resize } = open(`/settings?org=${ORG}`, { root: true }, true)
    await heading('Settings')
    fireEvent.click(await screen.findByRole('link', { name: 'Theme' }))
    await heading('Theme')
    expect(screen.queryByRole('navigation', { name: 'Settings menu' })).toBeNull()
    resize(false)
    await heading('Theme')
    expect(within(await sideMenu()).getByRole('link', { name: 'Theme' }).getAttribute('aria-current')).toBe('page')
    resize(true)
    await heading('Theme')
    fireEvent.click(screen.getByTestId('settings-back'))
    await heading('Settings')
    act(() => history.back())
    await waitFor(() => expect(history.location.pathname).toBe(`/o/${ORG}/search`))
  })

  it('goes from a screen opened directly on the phone to the menu, which takes its place', async () => {
    const { history } = open(`/settings/tokens?org=${ORG}`, { root: true }, true)
    await heading('Access tokens')
    fireEvent.click(screen.getByTestId('settings-back'))
    await heading('Settings')
    act(() => history.back())
    await waitFor(() => expect(history.location.pathname).toBe(`/o/${ORG}/search`))
  })

  it('opens General beside the menu from /settings', async () => {
    const { history } = open(`/settings?org=${ORG}`)
    await heading('General')
    expect(history.location.pathname).toBe('/settings/general')
  })
})

describe('the one way in', () => {
  const settings = () => screen.findByTestId('settings-link')
  const at = (org = ORG) => `/o/${org}/w/w2/today`

  it('opens General for the workspace you are in, then the screen you had open last', async () => {
    const { history } = open(at())
    expect((await settings()).hasAttribute('aria-current')).toBe(false)
    fireEvent.click(await settings())
    const title = await heading('General')
    await waitFor(() => expect(document.activeElement).toBe(title))
    expect(history.location.href).toBe(`/settings/general?org=${ORG}&level=workspace&id=w2`)
    expect((await settings()).getAttribute('aria-current')).toBe('page')
    fireEvent.click(within(await sideMenu()).getByRole('link', { name: 'Statuses and types' }))
    await heading('Statuses and types')
    act(() => history.back())
    await waitFor(() => expect(history.location.pathname).toBe(at()))
    fireEvent.click(await settings())
    await heading('Statuses and types')
    expect(history.location.href).toBe(`/settings/statuses?org=${ORG}&level=workspace&id=w2`)
  })

  it('opens at the project you are in', async () => {
    const { history } = open(`/o/${ORG}/p/SHD`)
    await waitFor(async () => expect((await settings()).getAttribute('href')).toContain('level=project'))
    fireEvent.click(await settings())
    await heading('General')
    expect(history.location.href).toBe(`/settings/general?org=${ORG}&level=project&id=p`)
  })

  it('never opens a screen the user may not use any more', async () => {
    localStorage.setItem('nucleus.settings.last.me', '/settings/audit')
    const { history } = open(at(), { access: { role: 'read_only' } })
    fireEvent.click(await settings())
    await heading('General')
    expect(history.location.pathname).toBe('/settings/general')
  })

  it('opens Password for a member with no level to read', async () => {
    open(at(), { access: { grants: [{ resourceKind: 'kb', resourceId: 'kb2', role: 'read_only' }] as AccessJSON['grants'] } })
    fireEvent.click(await settings())
    await heading('Password')
  })

  it('hands no focus on for a modified click, which opens elsewhere', async () => {
    const { history } = open(at())
    const link = await settings()
    // jsdom can't open a link in another tab or window: keep it from trying.
    const stay = (e: Event) => e.preventDefault()
    window.addEventListener('click', stay)
    for (const modifier of ['metaKey', 'ctrlKey', 'shiftKey', 'altKey']) fireEvent.click(link, { [modifier]: true })
    window.removeEventListener('click', stay)
    act(() => history.push('/settings/password'))
    const title = await heading('Password')
    await act(async () => {})
    expect(document.activeElement).not.toBe(title)
  })

  it('leaves the avatar menu with who you are, New organization for root, and Sign out', async () => {
    open(at())
    fireEvent.keyDown(await screen.findByRole('button', { name: 'me (@me), account menu' }), { key: 'Enter' })
    expect(within(await screen.findByRole('menu')).getAllByRole('menuitem').map((i) => i.textContent?.trim())).toEqual(['New organization', 'Sign out'])
    expect(screen.getByTestId('account-name').textContent).toContain('@me')
  })
})

describe('the palette', () => {
  async function find(text: string) {
    fireEvent.keyDown(window, { key: 'k', ctrlKey: !IS_MAC, metaKey: IS_MAC })
    fireEvent.change(await screen.findByRole('combobox', { name: /command/ }), { target: { value: `>${text}` } })
    return screen.queryAllByRole('option').map((o) => o.textContent)
  }

  it('finds each screen by its name, and opens it for where you are', async () => {
    const { history } = open(`/o/${ORG}/w/w2/today`)
    await screen.findByTestId('settings-link')
    expect(await find('settings')).toEqual(['Open settings', ...[...YOU, 'General', 'Theme', 'Projects', 'Statuses and types', 'Members', 'Trash', 'Organizations', 'Users', 'Backups', 'Audit log'].map((n) => `Settings: ${n}`).sort((a, b) => a.localeCompare(b))])
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '>trash' } })
    fireEvent.keyDown(screen.getByRole('combobox'), { key: 'Enter' })
    const title = await heading('Trash')
    await waitFor(() => expect(document.activeElement).toBe(title))
    expect(history.location.href).toBe(`/settings/trash?org=${ORG}&level=workspace&id=w2`)
  })

  it('leaves out what the user may not open, and every screen until something is typed', async () => {
    open(`/o/${ORG}/w/w2/today`, { access: { role: 'read_only' } })
    await screen.findByTestId('settings-link')
    expect(await find('audit')).toEqual([])
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '>members' } })
    expect(screen.queryAllByRole('option')).toEqual([])
    fireEvent.change(screen.getByRole('combobox'), { target: { value: '>' } })
    const all = screen.getAllByRole('option').map((o) => o.textContent)
    expect(all).toContain('Open settings')
    expect(all.filter((t) => t?.startsWith('Settings: '))).toEqual([])
  })
})

describe('where a value comes from', () => {
  const row = async (key: string) => within((await screen.findAllByTestId('setting-row')).find((r) => r.dataset.key === key)!)
  const kb = { key: 'kb_enabled', type: 'bool', value: true, state: 'inherited', source: 'org', inherited: true, inheritedSource: 'org', settable: true, locked: false, levels: ['instance', 'org', 'workspace'] }
  const own = { ...upload, value: 25, source: 'workspace', inherited: 50, inheritedSource: 'org' }

  it('names the level above, and what Reset goes back to', async () => {
    open(`/settings/general?org=${ORG}&level=workspace&id=w2`, { root: true, settings: [kb, own] })
    expect((await row('kb_enabled')).getByTestId('setting-state').textContent).toBe('From Acme')
    expect((await row('kb_enabled')).queryByRole('button', { name: /^Reset/ })).toBeNull()
    expect((await row('kb_enabled')).getByRole('switch').getAttribute('aria-disabled')).toBeNull()
    expect((await row('upload_limit')).getByTestId('setting-state').textContent).toBe('Set here')
    expect((await row('upload_limit')).getByText(/Acme uses 50 MB\./)).toBeTruthy()
    expect((await row('upload_limit')).getByRole('button', { name: 'Reset Upload limit' })).toBeTruthy()
  })

  it('keeps a locked value in reach, and says who locked it', async () => {
    open(`/settings/general?org=${ORG}&level=workspace&id=w2`, { root: true, settings: [{ ...kb, state: 'locked' }, { ...own, state: 'locked', source: 'instance', value: 50 }] })
    const described = (el: HTMLElement) => el.getAttribute('aria-describedby')!.split(' ').map((id) => document.getElementById(id)!.textContent).join(' ')
    const toggle = (await row('kb_enabled')).getByRole('switch', { name: 'Knowledge base' })
    expect(described(toggle)).toContain('Locked by Acme')
    const limit = (await row('upload_limit')).getByRole('group', { name: 'Upload limit' })
    expect(limit.textContent).toBe('50 MB')
    expect(limit.tabIndex).toBe(0)
    expect(described(limit)).toContain('Locked by Instance')
    expect(screen.queryByTestId('setting-more')).toBeNull()
    expect(screen.queryByTestId('setting-revert')).toBeNull()
  })
})

describe('unsaved changes', () => {
  async function rename() {
    const at = open(`/settings/general?org=${ORG}&level=workspace&id=w2`)
    const name = await screen.findByLabelText('Workspace name')
    act(() => name.focus())
    fireEvent.change(name, { target: { value: 'Yard' } })
    return { ...at, name }
  }
  const asked = () => screen.findByRole('dialog', { name: 'Leave without saving?' })

  it('asks before another screen opens; Cancel keeps them, Discard goes on', async () => {
    const { history, name } = await rename()
    const password = within(await sideMenu()).getByRole('link', { name: 'Password' })
    act(() => password.focus())
    fireEvent.click(password)
    fireEvent.click(within(await asked()).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(history.location.pathname).toBe('/settings/general')
    expect((name as HTMLInputElement).value).toBe('Yard')
    await waitFor(() => expect(document.activeElement).toBe(password))
    fireEvent.click(password)
    fireEvent.click(within(await asked()).getByRole('button', { name: 'Discard changes' }))
    const title = await heading('Password')
    await waitFor(() => expect(document.activeElement).toBe(title))
  })

  // Back is in e2e/settings-area.spec.ts: a memory history doesn't ask the blocker.
  it('asks before another level, and not once nothing is changed', async () => {
    const { history, name } = await rename()
    fireEvent.click(screen.getByTestId('settings-level-instance'))
    fireEvent.click(within(await asked()).getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(history.location.search).toContain('w2')
    fireEvent.change(name, { target: { value: 'Build' } })
    fireEvent.click(screen.getByTestId('settings-level-instance'))
    await waitFor(() => expect(history.location.search).toContain('instance'))
  })
})
