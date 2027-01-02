import type { Locator, Page } from '@playwright/test'
import { fileURLToPath } from 'node:url'
import { v7 as uuidv7 } from 'uuid'
import { chooseLevel, cmd, isolatedOrg, toggleLock } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

/** An organization with one project, seen from its project and workspace settings. */
async function setUp(page: Page) {
  const org = await isolatedOrg(page.request, 'Settings looks')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Looks', keyPrefix: 'LOOK' })
  const at = (level: string, id?: string, screen = 'general') => `/settings/${screen}?org=${org.orgId}&level=${level}${id ? `&id=${id}` : ''}`
  return { org, project, orgUrl: at('org'), wsUrl: at('workspace', org.wsId), projectUrl: at('project', project.id), themeUrl: at('workspace', org.wsId, 'theme'), statusesUrl: at('project', project.id, 'statuses') }
}

const box = async (target: Locator) => (await target.boundingBox())!
const middle = (b: { y: number; height: number }) => b.y + b.height / 2
const sideways = (page: Page) => page.locator('#content').evaluate((el) => el.scrollWidth - el.clientWidth)
const settingRow = (page: Page, key: string) => page.locator(`[data-testid="setting-row"][data-key="${key}"]`)

const sizes = [
  { name: 'desktop', width: 1280, height: 900, control: 36 },
  { name: 'phone', width: 390, height: 844, control: 44 },
  { name: 'small phone', width: 320, height: 700, control: 44 },
]

/** Everything is at least 44px high on a touch screen of any size. */
const height44 = (control: number) => (test.info().project.use.hasTouch ? 44 : control)

for (const { name, width, height, control: drawn } of sizes) {
  test(`${name}: the logo row and the statuses`, async ({ page }) => {
    const control = height44(drawn)
    await page.setViewportSize({ width, height })
    const { wsUrl, themeUrl, statusesUrl } = await setUp(page)
    await page.goto(wsUrl)

    // FEN-257: the tile and the buttons share a line and a size, beside the name or on a phone below it, and no native control shows.
    const row = page.getByTestId('logo-row')
    const input = row.getByLabel('Logo: choose image')
    const choose = row.locator('label')
    expect((await box(input)).width).toBeLessThanOrEqual(1)
    const [tile, words, pick] = [await box(row.getByTestId('context-logo')), await box(row.getByText('Logo', { exact: true })), await box(choose)]
    expect([tile.width, tile.height, pick.height]).toEqual([control, control, control])
    expect(Math.abs(middle(pick) - middle(tile))).toBeLessThanOrEqual(1)
    if (width < 600) expect(words.y + words.height).toBeLessThanOrEqual(tile.y)
    else expect(words.x + words.width).toBeLessThanOrEqual(tile.x)
    const chooser = page.waitForEvent('filechooser')
    await activate(choose)
    await (await chooser).setFiles(fileURLToPath(new URL('../public/app-icon-192.png', import.meta.url)))
    await expect(row.getByRole('button', { name: 'Remove logo' })).toBeEnabled()
    expect((await box(row.getByRole('button', { name: 'Remove logo' }))).height).toBe(control)
    // From the keyboard, the button shows the focus the unseen input has.
    await page.getByRole('switch').first().focus()
    await page.keyboard.press('Shift+Tab')
    await page.keyboard.press('Shift+Tab')
    await expect(input).toBeFocused()
    expect(await choose.evaluate((el) => getComputedStyle(el).outlineStyle)).toBe('solid')

    // FEN-272
    const nameField = page.getByLabel('Workspace name', { exact: true })
    expect((await box(nameField)).height).toBe(control)
    await nameField.fill('Another name')
    expect((await box(page.getByRole('button', { name: 'Save name' }))).height).toBe(control)
    expect(await sideways(page)).toBe(0)

    // FEN-257: the theme's images.
    await page.goto(themeUrl)
    const cover = page.getByLabel('Light cover: choose image')
    expect((await box(cover)).width).toBeLessThanOrEqual(1)
    await expect(page.locator('input[type="file"]')).toHaveCount(4)
    expect(await sideways(page)).toBe(0)

    await page.goto(statusesUrl)
    const statuses = page.getByTestId('catalog-status')
    const field = statuses.getByLabel('Status Backlog name')
    expect((await box(field)).height).toBe(control)
    const rows = await Promise.all([0, 1].map((i) => box(statuses.getByTestId('catalog-row').nth(i))))
    expect(rows[0].height).toBe(45)
    expect(rows[1].y - rows[0].y).toBe(45)
    // On the phone a line above the list has the switch's words.
    await expect(statuses.getByTestId('waits-help')).toBeVisible({ visible: width < 600 })
    await expect(statuses.getByText('Waits for a person', { exact: true }).first()).toBeVisible({ visible: width >= 600 })
    expect(await sideways(page)).toBe(0)
  })

  test(`${name}: the level picker walks every level`, async ({ page }) => {
    await page.setViewportSize({ width, height })
    const { org, project, projectUrl } = await setUp(page)
    const other = await isolatedOrg(page.request, 'Settings elsewhere')
    const wsId = uuidv7()
    await cmd(page.request, 'org.CreateWorkspace', { orgId: org.orgId, workspaceId: wsId, name: 'A second workspace with a very long name that must wrap' })
    await page.goto(projectUrl)
    // FEN-271
    const picker = page.getByRole('navigation', { name: 'Settings level' })
    const at = (level: string) => expect(picker).toHaveAttribute('data-level', level)
    const step = (level: string) => page.getByTestId(`settings-level-${level}`)
    await at(`project:${project.id}`)
    await expect(picker.getByRole('listitem')).toHaveCount(4)
    await expect(step('project')).toHaveAttribute('aria-current', 'location')
    for (const level of ['instance', 'org', 'workspace', 'project']) {
      const b = await box(step(level))
      expect(b.height).toBe(width < 600 ? 44 : 28)
      expect(b.x + b.width).toBeLessThanOrEqual(width)
    }
    expect(await sideways(page)).toBe(0)

    // By keyboard, with the focus back on the step.
    await step('workspace').focus()
    await page.keyboard.press('Enter')
    const menu = page.getByTestId('settings-level-workspace-menu')
    await expect(menu.getByRole('menuitemradio').first()).toBeFocused()
    const menuBox = await box(menu)
    expect(Math.round(menuBox.x)).toBeGreaterThanOrEqual(8)
    expect(Math.round(menuBox.x + menuBox.width)).toBeLessThanOrEqual(width - 8)
    await page.keyboard.press('A')
    await expect(menu.getByRole('menuitemradio', { name: 'A second workspace with a very long name that must wrap' })).toBeFocused()
    await page.keyboard.press('Enter')
    await at(`workspace:${wsId}`)
    await expect(step('workspace')).toBeFocused()
    expect(await sideways(page)).toBe(0)

    // Down to a project of another workspace, and up to the organization and the instance.
    await chooseLevel(page, 'project', 'Looks')
    await at(`project:${project.id}`)
    await chooseLevel(page, 'org', org.name)
    await at(`org:${org.orgId}`)
    await activate(step('instance'))
    await at('instance:')
    // Another organization, and the focus on the screen's heading.
    await chooseLevel(page, 'org', other.name)
    await at(`org:${other.orgId}`)
    await expect(page.getByRole('heading', { name: 'General', level: 1 })).toBeFocused()
  })

  test(`${name}: inherited, overridden and locked settings`, async ({ page }) => {
    await page.setViewportSize({ width, height })
    const { org, orgUrl, wsUrl } = await setUp(page)
    const key = 'allow_project_logos'
    const set = (payload: object, command = 'settings.Set') => cmd(page.request, command, { orgId: org.orgId, key, ...payload })
    const row = settingRow(page, key)
    const state = row.getByTestId('setting-state')
    const control = row.getByRole('switch')
    const faded = () => control.evaluate((el) => getComputedStyle(el).opacity)

    await set({ level: 'org', value: true })
    await page.goto(wsUrl)
    await expect(state).toHaveText(`From ${org.name}`)
    await expect(control).toHaveAttribute('aria-checked', 'true')
    expect(await faded()).toBe('1')
    await expect(state.locator('svg')).toBeVisible()
    await expect(row.getByTestId('setting-revert')).toHaveCount(0)

    await activate(control)
    await expect(state).toHaveText('Set here')
    await expect(row.getByText(`${org.name} uses On.`)).toBeVisible()
    await expect(state.locator('svg')).toHaveCount(0)
    await expect(control).toHaveAttribute('aria-checked', 'false')
    expect(await faded()).toBe('1')
    await activate(row.getByRole('button', { name: 'Reset Allow project logos' }))
    await expect(state).toHaveText(`From ${org.name}`)

    await page.goto(orgUrl)
    await toggleLock(page, row, true)
    await page.goto(wsUrl)
    await expect(state).toHaveText(`Locked by ${org.name}`)
    await expect(state.locator('svg')).toBeVisible()
    await expect(control).toHaveAttribute('aria-disabled', 'true')
    await expect(control).toHaveAttribute('aria-checked', 'true')
    expect(await faded()).toBe('0.6')
    await expect(row.getByRole('button')).toHaveCount(0)
    expect(await sideways(page)).toBe(0)
  })
}
