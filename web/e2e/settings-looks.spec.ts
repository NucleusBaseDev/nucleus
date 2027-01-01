import type { Locator, Page } from '@playwright/test'
import { fileURLToPath } from 'node:url'
import { v7 as uuidv7 } from 'uuid'
import { chooseLevel, cmd, isolatedOrg } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

/** An organization with one project, seen from its project and workspace settings. */
async function setUp(page: Page) {
  const org = await isolatedOrg(page.request, 'Settings looks')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Looks', keyPrefix: 'LOOK' })
  const at = (level: string, id?: string) => `/settings/level?org=${org.orgId}&level=${level}${id ? `&id=${id}` : ''}`
  return { org, project, orgUrl: at('org'), wsUrl: at('workspace', org.wsId), projectUrl: at('project', project.id) }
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
  test(`${name}: the section bar, the logo row and the statuses`, async ({ page }) => {
    const control = height44(drawn)
    await page.setViewportSize({ width, height })
    const { wsUrl, projectUrl } = await setUp(page)
    await page.goto(wsUrl)

    // FEN-256: one bar as wide as the column, as high as the buttons.
    const bar = page.getByRole('tablist', { name: 'Settings sections' })
    const general = bar.getByRole('tab', { name: 'General' })
    const theme = bar.getByRole('tab', { name: 'Theme' })
    const barBox = await box(bar)
    expect(barBox.height).toBe(control)
    expect(barBox.width).toBeCloseTo((await box(page.getByTestId('settings-body'))).width, 0)
    expect((await box(general)).y).toBe((await box(theme)).y)
    await expect(general).toHaveAttribute('aria-selected', 'true')
    const ring = (tab: Locator) => tab.evaluate((el) => getComputedStyle(el).boxShadow)
    expect(await ring(theme)).toBe('none')
    expect(await ring(general)).not.toBe('none')
    await general.press('ArrowRight')
    await expect(theme).toBeFocused()
    await expect(theme).toHaveAttribute('aria-selected', 'true')
    await theme.press('ArrowLeft')
    await expect(general).toHaveAttribute('aria-selected', 'true')

    // FEN-257: the tile, the label and the buttons share a line and a size, and no native control shows.
    const row = page.getByTestId('logo-row')
    const input = row.getByLabel('Logo: choose image')
    const choose = row.locator('label')
    expect((await box(input)).width).toBeLessThanOrEqual(1)
    const [tile, words, pick] = [await box(row.getByTestId('context-logo')), await box(row.getByText('Logo', { exact: true })), await box(choose)]
    expect([tile.width, tile.height, pick.height]).toEqual([control, control, control])
    for (const b of [words, pick]) expect(Math.abs(middle(b) - middle(tile))).toBeLessThanOrEqual(1)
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
    expect((await box(page.getByRole('button', { name: 'Save name' }))).height).toBe(control)
    expect(await sideways(page)).toBe(0)

    // FEN-257: the theme's images.
    await activate(theme)
    const cover = page.getByLabel('Light cover: choose image')
    expect((await box(cover)).width).toBeLessThanOrEqual(1)
    await expect(page.locator('input[type="file"]')).toHaveCount(5)
    expect(await sideways(page)).toBe(0)

    await page.goto(projectUrl)
    const statuses = page.getByTestId('catalog-status')
    const field = statuses.getByLabel('Status Backlog name')
    expect((await box(field)).height).toBe(control)
    if (width >= 600) {
      const rows = await Promise.all([0, 1].map((i) => box(statuses.getByTestId('catalog-row').nth(i))))
      expect(rows[1].y - rows[0].y).toBeLessThanOrEqual(control + 8)
    }
    // FEN-273
    const help = await box(statuses.getByText('Issues move through these.'))
    expect(help.width).toBeCloseTo((await box(statuses)).width, 0)
    expect((await box(field)).y - (help.y + help.height)).toBeGreaterThanOrEqual(12)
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
    await expect(page.getByRole('heading', { name: 'Settings', level: 1 })).toBeFocused()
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
    await expect(state).toHaveText('Inherited from organization')
    await expect(control).toHaveAttribute('aria-checked', 'true')
    expect(await faded()).toBe('0.6')
    await expect(row.getByTestId('setting-revert')).toHaveCount(0)

    await activate(control)
    await expect(state).toHaveText('Set here, overriding organization')
    await expect(control).toHaveAttribute('aria-checked', 'false')
    expect(await faded()).toBe('1')
    await activate(row.getByRole('button', { name: 'Revert to inherited' }))
    await expect(state).toHaveText('Inherited from organization')

    await page.goto(orgUrl)
    await activate(row.getByRole('button', { name: 'Lock for levels below' }))
    await expect(state).toHaveText('Set here · Locked for levels below')
    await expect(row.getByRole('button', { name: 'Unlock' })).toHaveAttribute('aria-pressed', 'true')
    await page.goto(wsUrl)
    await expect(state).toHaveText('Locked by organization')
    await expect(state.locator('svg')).toBeVisible()
    await expect(control).toHaveAttribute('aria-disabled', 'true')
    await expect(control).toHaveAttribute('aria-checked', 'true')
    expect(await faded()).toBe('0.6')
    await expect(row.getByRole('button')).toHaveCount(0)
    expect(await sideways(page)).toBe(0)
  })
}
