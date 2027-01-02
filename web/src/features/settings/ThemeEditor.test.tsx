import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { clearSetting, lockSetting, setSetting, type EffectiveSetting } from '../../data/settings'
import { uploadThemeImage } from '../../data/themeImages'
import { contrast, presets, themeTokens } from '../../ui/contextTheme'
import { SettingsPlaceContext } from './settingsPlace'
import { ThemeEditor } from './ThemeEditor'
import type { SettingLevels } from './useSettingLevels'

vi.mock('../../data/settings', async (original) => ({
  ...await original<typeof import('../../data/settings')>(),
  clearSetting: vi.fn(), setSetting: vi.fn(), lockSetting: vi.fn(),
}))
vi.mock('../../data/themeImages', async (original) => ({
  ...await original<typeof import('../../data/themeImages')>(), uploadThemeImage: vi.fn(),
}))

// The slider and the popover measure themselves.
beforeEach(() => void vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} }))
afterEach(() => {
  cleanup()
  vi.resetAllMocks()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const at = { orgId: 'o', workspaceId: 'w' }
const levels = { org: { id: 'o', name: 'Acme', workspaces: [{ id: 'w', name: 'Shed' }] }, chosen: { at } } as unknown as SettingLevels
const asset = '01926200-f8bc-7000-aa00-000000000001'
function setup(props: Partial<EffectiveSetting> = {}, canEdit = true, instance = false) {
  const setting: EffectiveSetting = {
    key: 'theme', type: 'theme', value: { preset: 'ink', light: { radius: 10 }, dark: { font: 'inter' } },
    state: 'overridden', source: 'workspace', locked: false, settable: true,
    levels: ['instance', 'org', 'workspace', 'project'], inherited: {}, inheritedSource: 'default', ...props,
  }
  render(<QueryClientProvider client={new QueryClient()}>
    <SettingsPlaceContext.Provider value={{ orgId: 'o', orgs: [], search: {}, levels }}>
      <ThemeEditor at={instance ? {} : at} level={instance ? 'instance' : 'workspace'} setting={setting} canEdit={canEdit} />
    </SettingsPlaceContext.Provider>
  </QueryClientProvider>)
}
function click(name: string | RegExp) {
  fireEvent.click(screen.getByRole('button', { name }))
}
function change(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } })
}
const radius = (mode: string) => screen.getByRole('slider', { name: mode + ' corner radius' })
const select = (name: string) => screen.getByRole('combobox', { name })
function pick(name: string, option: string) {
  fireEvent.click(select(name))
  fireEvent.click(screen.getByRole('option', { name: option }))
}

it('previews both modes locally, resets both on a preset and restores saved values on discard', async () => {
  setup()
  const root = document.documentElement.outerHTML.split('>')[0]
  for (let i = 0; i < 6; i++) fireEvent.keyDown(radius('Light'), { key: 'ArrowLeft' })
  click('Preview')
  const dialog = within(await screen.findByRole('dialog'))
  expect(dialog.getByText('Today').closest<HTMLElement>('[data-theme]')?.style.getPropertyValue('--round-panel')).toBe('4px')
  fireEvent.click(screen.getByRole('radio', { name: 'Dark' }))
  expect(dialog.getByText('Board').closest<HTMLElement>('[data-theme]')?.style.getPropertyValue('--font-ui')).toContain('Inter')
  expect(document.documentElement.outerHTML.split('>')[0]).toBe(root)
  click('Close')
  click('Slate')
  expect(radius('Light').getAttribute('aria-valuetext')).toBe('24px')
  expect(select('Dark font').textContent).toBe('System')
  click('Discard')
  click('Discard changes')
  expect(radius('Light').getAttribute('aria-valuenow')).toBe('10')
  expect(select('Dark font').textContent).toBe('Inter')
  expect(setSetting).not.toHaveBeenCalled()
})

it('warns with the measured ratio and corrects an accent in one click', async () => {
  setup()
  change('Light accent', '#ffffff')
  expect(screen.getByRole('alert').textContent).toContain('1.00:1')
  expect(screen.getByRole('button', { name: 'Apply to workspace' }).getAttribute('aria-disabled')).toBe('true')
  click(/Use #.* for Light accent/)
  expect(screen.queryByRole('alert')).toBeNull()
  click('Apply to workspace')
  await waitFor(() => expect(setSetting).toHaveBeenCalledTimes(1))
  const value = vi.mocked(setSetting).mock.calls[0][3] as { light: { accent: string } }
  expect(contrast(value.light.accent, '#ffffff')).toBeGreaterThanOrEqual(4.5)
})

it('checks the dark card even when the accent passes on the box', () => {
  setup({ value: { preset: 'slate' } })
  change('Dark accent', '#909090')
  expect(contrast('#909090', '#1D232B')).toBeGreaterThanOrEqual(4.5)
  expect(screen.getByRole('alert').textContent).toContain('#252B34')
  click(/Use #.* for Dark accent/)
  expect(screen.queryByRole('alert')).toBeNull()
})

it('allows explicit confirmation and keeps both modes for retry after a failed save', async () => {
  vi.mocked(setSetting).mockRejectedValueOnce(new Error())
  setup()
  change('Dark accent', '#000000')
  pick('Light density', 'Compact')
  pick('Light font', 'IBM Plex Mono (code)')
  fireEvent.keyDown(radius('Light'), { key: 'End' })
  fireEvent.click(screen.getByLabelText('Keep these colors anyway'))
  click('Apply to workspace')
  await screen.findByText(/Couldn’t save the setting/)
  click('Apply to workspace')
  await waitFor(() => expect(setSetting).toHaveBeenNthCalledWith(2, expect.anything(), at, 'theme', {
    preset: 'ink', light: { radius: 32, density: 'compact', font: 'ibm-plex-mono' }, dark: { font: 'inter', accent: '#000000' },
  }))
})

it('uploads only on apply and never resubmits inherited asset IDs', async () => {
  vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:local')
  const revoke = vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})
  vi.mocked(uploadThemeImage).mockResolvedValue(asset)
  setup({ state: 'inherited', source: 'org', value: { dark: { background: asset } } })
  const file = new File(['image'], 'cover.png', { type: 'image/png' })
  fireEvent.change(screen.getByLabelText('Light cover: choose image'), { target: { files: [file] } })
  expect(screen.getByText('cover.png')).toBeTruthy()
  expect(uploadThemeImage).not.toHaveBeenCalled()
  click('Apply to workspace')
  await waitFor(() => expect(setSetting).toHaveBeenCalledWith(expect.anything(), at, 'theme', { light: { cover: asset }, dark: {} }))
  expect(uploadThemeImage).toHaveBeenCalledWith(at, file, 'cover')
  expect(revoke).toHaveBeenCalledWith('blob:local')
})

it.each([true, false])('shows provenance and prevents edits when locked or view only (admin %s)', (admin) => {
  setup({ state: admin ? 'locked' : 'inherited', source: 'org' }, admin)
  expect(screen.getByTestId('setting-state').textContent).toBe(admin ? 'Locked by Acme' : 'From Acme')
  expect(screen.queryByTestId('setting-more')).toBeNull()
  for (const control of [screen.getByLabelText('Light accent'), select('Dark font'), screen.getByLabelText('Light cover: choose image')]) expect(control.matches(':disabled')).toBe(true)
  expect(radius('Dark').getAttribute('aria-disabled')).toBe('true')
  click('Slate')
  expect(screen.getByRole('button', { name: 'Ink' }).getAttribute('aria-pressed')).toBe('true')
  expect(screen.queryByText(/Apply to/)).toBeNull()
})

it.each([true, false])('goes back to the level above, which the help names (instance %s)', async (instance) => {
  setup(instance ? {} : { inherited: { preset: 'slate' }, inheritedSource: 'org' }, true, instance)
  expect(screen.getByTestId('setting-state').textContent).toBe('Set here')
  expect(screen.getByText(instance ? /The default is Nucleus Dark\./ : /Acme uses Slate\./)).toBeTruthy()
  click('Reset the theme')
  await waitFor(() => expect(clearSetting).toHaveBeenCalledWith(expect.anything(), instance ? {} : at, 'theme'))
})

it('locks the saved theme from its menu, without applying pending edits', async () => {
  setup()
  click('Deeper')
  fireEvent.keyDown(screen.getByRole('button', { name: 'More actions for the theme' }), { key: 'Enter' })
  fireEvent.click(screen.getByRole('menuitemcheckbox', { name: 'Lock for levels below', checked: false }))
  await waitFor(() => expect(lockSetting).toHaveBeenCalledWith(expect.anything(), at, 'theme', true))
  expect(setSetting).not.toHaveBeenCalled()
})

it('says that a typed accent is no color, and starts the field again with a preset', () => {
  setup()
  change('Light accent', 'teal')
  fireEvent.blur(screen.getByLabelText('Light accent'))
  expect(screen.getByRole('alert').textContent).toContain('Use a hex color')
  expect(screen.getByRole('button', { name: 'Apply to workspace' }).getAttribute('aria-disabled')).toBe('true')
  click('Slate')
  expect(screen.queryByRole('alert')).toBeNull()
  expect((screen.getByLabelText('Light accent') as HTMLInputElement).value).toBe('#0E9F8C')
})

it('holds every control while it saves, and keeps the focus', async () => {
  let done!: () => void
  vi.mocked(setSetting).mockReturnValueOnce(new Promise<never>((resolve) => { done = resolve as () => void }))
  setup()
  pick('Light density', 'Compact')
  await waitFor(() => expect(document.activeElement).toBe(select('Light density')))
  click('Apply to workspace')
  select('Dark font').focus()
  fireEvent.click(select('Dark font'))
  expect(screen.queryByRole('listbox')).toBeNull()
  expect(document.activeElement).toBe(select('Dark font'))
  fireEvent.keyDown(radius('Light'), { key: 'End' })
  expect(radius('Light').getAttribute('aria-valuenow')).toBe('10')
  select('Dark font').focus()
  done()
  await waitFor(() => expect(select('Dark font').getAttribute('aria-busy')).toBeNull())
  expect(document.activeElement).toBe(select('Dark font'))
})

it('offers all AA presets without warnings', () => {
  setup()
  for (const preset of Object.keys(presets) as (keyof typeof presets)[]) {
    const label = preset === 'nucleus' ? 'Nucleus Dark' : preset[0].toUpperCase() + preset.slice(1).replace('-', ' ')
    click(label)
    expect(screen.queryByRole('alert')).toBeNull()
    const t = themeTokens({ preset }, 'dark')
    expect(contrast('#3BE8B5', t['--card'] ?? '#18191C')).toBeGreaterThanOrEqual(4.5)
  }
})
