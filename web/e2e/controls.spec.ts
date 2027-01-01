import type { Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { choose, expectChosen } from './control-helpers.ts'
import { cmd, isolatedOrg, isPhone, uniq } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

// The app's own fields in the settings forms: what the browser draws and does
// with them. What each form sends is in features/settings/formControls.test.tsx.

const members = async (page: Page, orgId: string, wsId: string) =>
  (await (await page.request.get(`/api/v1/orgs/${orgId}/members?kind=workspace&id=${wsId}`)).json()).members as { username: string; role: string }[]

test('a person is found by typing in a long list, and gets the role', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Controls')
  const tag = uuidv7().slice(-6)
  const people = Array.from({ length: 10 }, (_, i) => `c${i}-${tag}`)
  for (const username of people) await cmd(page.request, 'org.CreateUser', { userId: uuidv7(), username, password: 'initial test password' })
  await page.goto(`/settings/members?org=${org.orgId}`)
  await choose(page.getByLabel('Level'), `${org.name} (workspace)`)
  const person = page.getByRole('combobox', { name: 'Person' })
  if (isPhone(page)) await choose(person, people[7])
  else {
    // From the keyboard alone: a letter opens the list and starts the search.
    await person.focus()
    await page.keyboard.type(`c7-${tag}`)
    await expect(page.getByPlaceholder('Search')).toHaveValue(`c7-${tag}`)
    await expect(page.getByTestId('announcer')).toHaveText('1 match')
    await expect(page.getByRole('option')).toHaveText([people[7]])
    await page.keyboard.type('x')
    await expect(page.getByRole('dialog').getByText('Nothing matches.')).toBeVisible()
    await page.keyboard.press('Backspace')
    await page.keyboard.press('Enter')
    await expect(person).toBeFocused()
  }
  await expectChosen(person, people[7])
  await choose(page.getByRole('combobox', { name: 'Role' }), 'Editor')
  await activate(page.getByRole('button', { name: 'Give role' }))
  await expect(page.getByTestId('member-row')).toContainText(people[7])
  expect(await members(page, org.orgId, org.wsId)).toMatchObject([{ username: people[7], role: 'editor' }])
})

test('the theme editor changes a color, a font and the corners, and saves them', async ({ page }) => {
  const org = await isolatedOrg(page.request, uniq('Theme controls'))
  await page.goto(`/settings/level?org=${org.orgId}&level=workspace&id=${org.wsId}`)
  await activate(page.getByRole('tab', { name: 'Theme' }))
  const editor = page.getByRole('region', { name: 'Theme editor' })
  const hex = editor.getByRole('textbox', { name: 'Light accent', exact: true })
  await hex.fill('blue')
  await hex.press('Enter')
  await expect(hex).toHaveAccessibleDescription(/Use a hex color/)
  await hex.fill('#06c')
  await hex.press('Enter')
  await expect(hex).toHaveValue('#0066CC')
  await expect(editor.getByLabel('Light accent: choose a color')).toHaveValue('#0066cc')
  // What the browser's own color window reports.
  await editor.getByLabel('Dark accent: choose a color').fill('#aaddff')
  await expect(editor.getByRole('textbox', { name: 'Dark accent', exact: true })).toHaveValue('#AADDFF')
  await choose(editor.getByRole('combobox', { name: 'Light font' }), 'Inter')

  const slider = editor.getByRole('slider', { name: 'Light corner radius' })
  const track = editor.getByTestId('light-radius')
  const at = (await track.boundingBox())!
  expect(at.height).toBe(44)
  // A press anywhere along it moves it there; the keys go on from that.
  await (test.info().project.use.hasTouch ? track.tap({ position: { x: at.width / 2, y: 4 } }) : track.click({ position: { x: at.width / 2, y: 4 } }))
  await expect(slider).toHaveAttribute('aria-valuetext', '16px')
  await slider.press('ArrowLeft')
  await expect(editor.getByText('Corner radius · 15px')).toBeVisible()
  await activate(editor.getByRole('button', { name: 'Apply to workspace' }))
  await expect(editor.getByText('Set here')).toBeVisible()
  const { settings } = await (await page.request.get(`/api/v1/settings?orgId=${org.orgId}&workspaceId=${org.wsId}`)).json()
  expect(settings.find((s: { key: string }) => s.key === 'theme').value).toEqual({ light: { accent: '#0066cc', font: 'inter', radius: 15 }, dark: { accent: '#aaddff' } })
})
