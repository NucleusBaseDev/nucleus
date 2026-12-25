import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { DropdownMenu } from 'radix-ui'
import { afterEach, expect, it, vi } from 'vitest'
import type { Appearance } from '../data/api.gen'
import { appearanceKey, singleKeyShortcutsKey } from '../data/preferences'
import { sessionQuery } from '../data/queries'
import { Wizard } from '../features/auth/Wizard'
import { settingsKey } from '../data/settings'
import { Palette } from '../features/palette/Palette'
import { setSurface } from '../features/palette/state'
import { IS_MAC } from './commands/catalog'
import { HeaderLogo } from './ContextLogo'
import { ThemeBinding } from './ThemeBinding'
import { SafeModeProvider, AccountSheet, AppearanceMenu, RailThemeButton } from './AccountAppearance'
import { AppearanceBinding, ThemeSwitch } from './ThemeSwitch'
import { THEME_STORAGE_KEY } from './theme'

vi.mock('@tanstack/react-router', async (original) => ({
  ...await original<typeof import('@tanstack/react-router')>(),
  useNavigate: () => vi.fn(),
}))

afterEach(() => {
  cleanup()
  setSurface(null)
  vi.unstubAllGlobals()
  localStorage.clear()
  delete document.documentElement.dataset.theme
})

function setup(appearance: Appearance['appearance']) {
  const media = Object.assign(new EventTarget(), { matches: false })
  vi.stubGlobal('matchMedia', () => media)
  const qc = new QueryClient()
  function login(id: string) {
    qc.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: { id, username: id, root: false, managesUsers: false, createsOrgs: false } })
  }
  login('first')
  qc.setQueryData(appearanceKey('first'), { appearance, safeMode: true })
  const save = vi.fn(async (_url, init) => {
    const { payload } = JSON.parse(init.body)
    return Response.json({ result: { ...payload, safeMode: true } })
  })
  vi.stubGlobal('fetch', save)
  return { qc, media, login, save }
}

it('follows the device on System, toggles from the resolved rail color and resets during account change', async () => {
  const { qc, media, login, save } = setup('system')
  localStorage.setItem(THEME_STORAGE_KEY, 'light')
  render(<QueryClientProvider client={qc}><AppearanceBinding /><RailThemeButton /></QueryClientProvider>)
  const root = document.documentElement
  expect(root.dataset.theme).toBe('dark')
  act(() => {
    media.matches = true
    media.dispatchEvent(new Event('change'))
  })
  expect(root.dataset.theme).toBe('light')
  fireEvent.click(screen.getByRole('button', { name: 'Theme: Light' }))
  await waitFor(() => expect(qc.getQueryData(appearanceKey('first'))).toEqual({ appearance: 'dark', safeMode: true }))
  expect(save.mock.calls[0][0]).toBe('/api/v1/cmd/settings.SetAppearance')
  expect(JSON.parse(save.mock.calls[0][1].body).payload).toEqual({ appearance: 'dark' })
  await waitFor(() => expect(root.dataset.theme).toBe('dark'))
  expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('light')
  vi.stubGlobal('fetch', () => new Promise(() => {}))
  act(() => login('second'))
  await waitFor(() => expect(root.dataset.theme).toBe('light'))
  expect(screen.getByRole('button', { name: 'Theme: Light' }).getAttribute('aria-pressed')).toBe('false')
})

it('the account sheet saves a choice and the desktop menu restores System', async () => {
  const { qc } = setup('system')
  const view = render(<QueryClientProvider client={qc}><AppearanceBinding /><AccountSheet /></QueryClientProvider>)
  fireEvent.click(screen.getByRole('button', { name: /account settings/ }))
  fireEvent.click(screen.getByRole('radio', { name: 'Light' }))
  await waitFor(() => expect(document.documentElement.dataset.theme).toBe('light'))
  view.rerender(<QueryClientProvider client={qc}><AppearanceBinding />
    <DropdownMenu.Root open><DropdownMenu.Content><AppearanceMenu /></DropdownMenu.Content></DropdownMenu.Root>
  </QueryClientProvider>)
  expect(screen.getByRole('menuitemradio', { name: 'Light' }).getAttribute('aria-checked')).toBe('true')
  fireEvent.click(screen.getByRole('menuitemradio', { name: 'System' }))
  await waitFor(() => expect(document.documentElement.dataset.theme).toBe('dark'))
  await waitFor(() => expect(qc.getQueryData(appearanceKey('first'))).toEqual({ appearance: 'system', safeMode: true }))
})

it('login ignores legacy account storage and only remembers its own explicit choice', () => {
  localStorage.setItem('nucleus.theme', 'light')
  render(<ThemeSwitch />)
  expect(screen.getByRole('radio', { name: 'System' }).getAttribute('aria-checked')).toBe('true')
  fireEvent.click(screen.getByRole('radio', { name: 'Dark' }))
  expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark')
  expect(localStorage.getItem('nucleus.theme')).toBe('light')
})

it('transfers an explicit first-run choice to root without writing login storage', async () => {
  const { qc, login, save } = setup('system')
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: true })
  render(<QueryClientProvider client={qc}><Wizard firstRun /></QueryClientProvider>)
  fireEvent.click(screen.getByRole('radio', { name: 'Light' }))
  expect(document.documentElement.dataset.theme).toBe('light')
  expect(save).not.toHaveBeenCalled()
  act(() => login('first'))
  await waitFor(() => expect(save).toHaveBeenCalledOnce())
  expect(JSON.parse(save.mock.calls[0][1].body).payload).toEqual({ appearance: 'light' })
  expect(localStorage.getItem(THEME_STORAGE_KEY)).toBeNull()
})

it('recovers from a custom theme by keyboard, palette, sheet and menu while preserving Dark', async () => {
  const { qc, save } = setup('dark')
  const at = { orgId: 'org', workspaceId: 'workspace' }
  const asset = '01926200-f8bc-7000-aa00-000000000001'
  const dark = { accent: '#ff0000', density: 'compact', background: asset, cover: asset }
  qc.setQueryData(settingsKey(at), { settings: [
    { key: 'theme', value: { preset: 'ink', dark } }, { key: 'logo', value: asset },
  ] })
  save.mockImplementation(async (_url, init) => Response.json({ result: { appearance: 'dark', ...JSON.parse(init.body).payload } }))
  const app = (menu = false) => (
    <QueryClientProvider client={qc}><SafeModeProvider>
      <AppearanceBinding /><ThemeBinding at={at} /><HeaderLogo at={at} name="Team" /><Palette />
      {menu ? <DropdownMenu.Root open><DropdownMenu.Content><AppearanceMenu /></DropdownMenu.Content></DropdownMenu.Root> : <AccountSheet />}
    </SafeModeProvider></QueryClientProvider>
  )
  const view = render(app())
  const root = document.documentElement
  const check = async (safeMode: boolean) => {
    await waitFor(() => {
      expect(qc.getQueryData(appearanceKey('first'))).toEqual({ appearance: 'dark', safeMode })
      expect(root.dataset.theme).toBe('dark')
      expect(root.dataset.density).toBe(safeMode ? undefined : 'compact')
      expect(root.dataset.cover).toBe(safeMode ? undefined : 'true')
      for (const token of ['--box', '--accent', '--theme-background', '--theme-cover']) {
        expect(!!root.style.getPropertyValue(token)).toBe(!safeMode)
      }
      expect(!!view.container.querySelector('[data-testid="context-logo"] img')).toBe(!safeMode)
    })
  }
  await check(true)
  fireEvent.click(screen.getByRole('button', { name: /account settings/ }))
  const control = screen.getByRole('switch', { name: 'Safe mode', checked: true })
  fireEvent.click(control)
  await check(false)
  fireEvent.keyDown(control, { key: 'L', shiftKey: true, ctrlKey: !IS_MAC, metaKey: IS_MAC })
  await check(true)
  view.rerender(app(true))
  fireEvent.click(screen.getByRole('menuitemcheckbox', { name: 'Safe mode', checked: true }))
  await check(false)
  fireEvent.keyDown(window, { key: 'Escape' })
  view.rerender(app())
  fireEvent.keyDown(window, { key: 'k', ctrlKey: !IS_MAC, metaKey: IS_MAC })
  const command = screen.getByRole('combobox', { name: 'Run a command' })
  fireEvent.change(command, { target: { value: 'safe mode' } })
  fireEvent.keyDown(command, { key: 'Enter' })
  await check(true)
  // The menu's Single-key shortcuts switch reads its own preference; four appearance saves.
  expect(save.mock.calls.filter(([url]) => String(url).endsWith('settings.SetAppearance'))).toHaveLength(4)
})

it('the avatar menu offers Safe mode and Single-key shortcuts as switches with their notes (FEN-178)', async () => {
  const { qc, save } = setup('light')
  qc.setQueryData(singleKeyShortcutsKey('first'), { enabled: true })
  save.mockImplementation(async (url, init) => String(url).endsWith('/settings/single-key-shortcuts')
    ? Response.json({ enabled: true })
    : Response.json({ result: JSON.parse(init.body).payload }))
  render(<QueryClientProvider client={qc}><SafeModeProvider>
    <DropdownMenu.Root open><DropdownMenu.Content><AppearanceMenu /></DropdownMenu.Content></DropdownMenu.Root>
  </SafeModeProvider></QueryClientProvider>)
  const note = (el: HTMLElement) => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent
  expect(note(screen.getByRole('menuitemcheckbox', { name: 'Safe mode' }))).toBe('Ignores custom themes and images')
  const keys = screen.getByRole('menuitemcheckbox', { name: 'Single-key shortcuts', checked: true })
  expect(note(keys)).toBe('C, S, J, K without a modifier')
  for (const name of ['Light', 'Dark', 'System']) expect(screen.getByRole('menuitemradio', { name })).toBeTruthy()
  fireEvent.click(keys)
  await waitFor(() => expect(screen.getByRole('menuitemcheckbox', { name: 'Single-key shortcuts', checked: false })).toBeTruthy())
  await waitFor(() => expect(qc.getQueryData(singleKeyShortcutsKey('first'))).toEqual({ enabled: false }))
  const call = save.mock.calls.find(([url]) => String(url).endsWith('settings.SetSingleKeyShortcuts'))
  expect(JSON.parse(call![1].body).payload).toEqual({ enabled: false })
  // The menu stays open for the next switch.
  expect(screen.getByRole('menuitemcheckbox', { name: 'Safe mode' })).toBeTruthy()
})


it('previews the single-key switch while saving and rolls back on refusal', async () => {
  const { qc, save } = setup('light')
  qc.setQueryData(singleKeyShortcutsKey('first'), { enabled: true })
  let respond!: (response: Response) => void
  save.mockImplementation((url) => String(url).endsWith('/settings/single-key-shortcuts')
    ? Promise.resolve(Response.json({ enabled: true }))
    : new Promise<Response>((resolve) => { respond = resolve }))
  render(<QueryClientProvider client={qc}><SafeModeProvider>
    <DropdownMenu.Root open><DropdownMenu.Content><AppearanceMenu /></DropdownMenu.Content></DropdownMenu.Root>
  </SafeModeProvider></QueryClientProvider>)
  fireEvent.click(screen.getByRole('menuitemcheckbox', { name: 'Single-key shortcuts', checked: true }))
  await waitFor(() => expect(screen.getByRole('menuitemcheckbox', { name: 'Single-key shortcuts', checked: false })).toBeTruthy())
  await waitFor(() => expect(respond).toBeDefined())
  expect(qc.getQueryData(singleKeyShortcutsKey('first'))).toEqual({ enabled: true })
  respond(Response.json({ code: 'validation' }, { status: 400 }))
  await waitFor(() => expect(screen.getByRole('menuitemcheckbox', { name: 'Single-key shortcuts', checked: true })).toBeTruthy())
})

it('keeps confirmed disabled shortcuts when both the save and recovery read fail', async () => {
  const { qc, save } = setup('light')
  qc.setQueryData(singleKeyShortcutsKey('first'), { enabled: false })
  save.mockImplementation(async () => Response.json({ code: 'unavailable' }, { status: 503 }))
  render(<QueryClientProvider client={qc}><SafeModeProvider>
    <DropdownMenu.Root open><DropdownMenu.Content><AppearanceMenu /></DropdownMenu.Content></DropdownMenu.Root>
  </SafeModeProvider></QueryClientProvider>)
  fireEvent.click(screen.getByRole('menuitemcheckbox', { name: 'Single-key shortcuts', checked: false }))
  await waitFor(() => expect(save.mock.calls.some(([url]) => String(url).endsWith('settings.SetSingleKeyShortcuts'))).toBe(true))
  await waitFor(() => expect(qc.isMutating()).toBe(0))
  expect(screen.getByRole('menuitemcheckbox', { name: 'Single-key shortcuts', checked: false })).toBeTruthy()
})

it('enters recovery immediately and keeps it after a failed save', async () => {
  const { qc, save } = setup('dark')
  qc.setQueryData(appearanceKey('first'), { appearance: 'dark', safeMode: false })
  let respond!: (response: Response) => void
  save.mockImplementation(() => new Promise<Response>((resolve) => { respond = resolve }))
  render(<QueryClientProvider client={qc}><SafeModeProvider><AccountSheet /></SafeModeProvider></QueryClientProvider>)
  fireEvent.click(screen.getByRole('button', { name: /account settings/ }))
  const control = screen.getByRole('switch', { name: 'Safe mode', checked: false })
  fireEvent.click(control)
  expect(screen.getByRole('switch', { name: 'Safe mode', checked: true })).toBe(control)
  await waitFor(() => expect(save).toHaveBeenCalledOnce())
  respond(Response.json({ code: 'unavailable' }, { status: 503 }))
  await waitFor(() => expect(qc.isMutating()).toBe(0))
  expect(screen.getByRole('switch', { name: 'Safe mode', checked: true })).toBe(control)
  expect(qc.getQueryData(appearanceKey('first'))).toEqual({ appearance: 'dark', safeMode: false })
})
