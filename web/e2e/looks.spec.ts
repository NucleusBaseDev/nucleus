import type { Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test } from './test.ts'
import { cmd, createPage, isPhone, isolatedOrg, openViewControls, uniq } from './kb-helpers.ts'

// Looks that were written but didn't show (FEN-225, FEN-229, FEN-230, FEN-231,
// FEN-235): each is read from the computed style, which only a browser has.

/** A project of its own with one issue and one sub-issue. */
async function family(page: Page) {
  await page.goto('/')
  const org = await isolatedOrg(page.request, 'Looks')
  const project = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', {
    orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: uniq('Looks'),
    keyPrefix: `L${uuidv7().slice(-4).toUpperCase().replace(/[0-9]/g, (d) => 'GHIJKLMNPQ'[Number(d)])}`,
  })
  const create = (title: string) => cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title })
  const parent = await create('Parent')
  const child = await create('Child')
  await cmd(page.request, 'issues.SetParent', { orgId: org.orgId, issueId: child.id, parentId: parent.id })
  return { org, list: `/o/${org.orgId}/p/${project.keyPrefix}`, parent, child }
}

/** Sets the theme on the document, so no other test's account is touched, and reads a style in the same step. */
const styleIn = (target: Locator, theme: 'light' | 'dark', property: string) =>
  target.evaluate((el, [theme, property]) => {
    document.documentElement.setAttribute('data-theme', theme)
    return getComputedStyle(el).getPropertyValue(property)
  }, [theme, property] as const)

test('an empty top bar leaves the whole of "Add user" clickable', async ({ page }) => {
  test.skip(isPhone(page), 'the phone frame has no top bar on this screen')
  await page.setViewportSize({ width: 1280, height: 720 })
  await page.goto('/')
  const org = await isolatedOrg(page.request, 'Bar')
  await page.goto(`/settings/users?org=${org.orgId}`)
  const add = page.getByTestId('add-user')
  await expect(add).toBeVisible()
  const covered = await add.evaluate((button) => {
    const box = button.getBoundingClientRect()
    const missed: string[] = []
    for (const x of [0.05, 0.3, 0.5, 0.7, 0.95])
      for (const y of [0.1, 0.5, 0.9]) {
        const hit = document.elementFromPoint(box.left + box.width * x, box.top + box.height * y)
        if (!button.contains(hit)) missed.push(`${x},${y}`)
      }
    return missed
  })
  expect(covered).toEqual([])
  // The bar's one control still takes clicks.
  const rail = page.locator('nav[data-rail]')
  await expect(rail).not.toHaveAttribute('inert')
  await activate(page.getByTestId('top-bar').getByRole('button').first())
  await expect(rail).toHaveAttribute('inert')
})

test('Command palette and the switches are rows of the account sheet', async ({ page }) => {
  test.skip(!isPhone(page), 'the account sheet is the phone’s')
  await family(page).then(({ list }) => page.goto(list))
  await activate(page.getByRole('button', { name: /account settings/ }))
  const palette = page.getByRole('button', { name: 'Command palette' })
  await expect(palette).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)')
  await expect(palette).toHaveCSS('border-top-width', '0px')
  await expect(palette).toHaveCSS('text-align', 'start')
  const rowFont = await page.getByRole('link', { name: 'Activity' }).last().evaluate((el) => getComputedStyle(el).fontFamily)
  await expect(palette).toHaveCSS('font-family', rowFont)
  await expect(page.getByRole('switch', { name: 'Safe mode' })).toHaveCSS('text-align', 'start')
  // Touch has no Esc: the palette keeps its Cancel here.
  await activate(palette)
  await expect(page.getByRole('button', { name: 'Cancel' })).toBeVisible()
})

test('rows and buttons show a hover in the light theme', async ({ page }) => {
  test.skip(isPhone(page), 'hover needs a pointer')
  const { org, list, parent } = await family(page)
  const hovered = async (target: Locator) => {
    await target.hover()
    for (const theme of ['light', 'dark'] as const)
      await expect.poll(() => styleIn(target, theme, 'background-color'), theme).not.toBe('rgba(0, 0, 0, 0)')
  }
  await page.goto(list)
  const rows = page.getByTestId('issue-list')
  const hoveredRow = async (list: Locator, name: RegExp) => hovered(list.getByTestId('row-line').filter({ hasText: name }))
  await hoveredRow(rows, /Parent/)
  await hovered(rows.getByTestId('status-button').first())
  await page.goto(`/o/${org.orgId}/issue/${parent.key}`)
  await hoveredRow(page.getByTestId('sub-issue-list'), /Child/)
  await hovered(page.getByRole('button', { name: /^Priority/ }))
})

test('a filter that is on looks on', async ({ page }) => {
  const { list } = await family(page)
  await page.goto(list)
  const filter = page.getByTestId('filter-button')
  const resting = { light: await styleIn(filter, 'light', 'background'), dark: await styleIn(filter, 'dark', 'background') }
  await page.goto(`${list}?priority=%5B%22none%22%5D`)
  await expect(filter).toHaveAttribute('data-on', '')
  for (const theme of ['light', 'dark'] as const) {
    await expect.poll(() => styleIn(filter, theme, 'background'), theme).not.toBe(resting[theme])
  }
  await page.emulateMedia({ forcedColors: 'active' })
  await expect(filter).toHaveCSS('border-top-width', '2px')
})

test('the watermark of Today is fainter in the dark theme', async ({ page }) => {
  await page.goto('/')
  const mark = page.getByTestId('today-watermark')
  await expect(mark).toBeAttached()
  expect(await styleIn(mark, 'light', 'opacity')).toBe('0.07')
  expect(await styleIn(mark, 'dark', 'opacity')).toBe('0.055')
})

test('the command palette has no Cancel where there is a keyboard', async ({ page }) => {
  test.skip(isPhone(page), 'the phone keeps Cancel: tested with the account sheet')
  const { list } = await family(page)
  await page.goto(list)
  await expect(page.getByTestId('issue-list')).toBeVisible()
  await page.keyboard.press('ControlOrMeta+k')
  await expect(page.getByTestId('palette-input')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Cancel' })).toBeHidden()
})

test('the chosen option of a picker has an accent check', async ({ page }) => {
  const { list } = await family(page)
  await page.goto(list)
  await openViewControls(page)
  await activate(page.getByTestId('sort-button'))
  const check = page.getByTestId('sort-menu').locator('[data-state="checked"] svg').last()
  const inherited = await check.evaluate((el) => getComputedStyle(el.parentElement!).color)
  await expect(check).toHaveCSS('color', inherited)
})

test('the Search and Activity filters that are on look on', async ({ page }) => {
  const { org } = await family(page)
  await page.goto(`/o/${org.orgId}/search?q=Parent&kind=issue`)
  const type = page.getByTestId('search-filter-kind')
  const resting = await styleIn(page.getByTestId('search-filter-project'), 'light', 'background')
  await expect.poll(() => styleIn(type, 'light', 'background')).not.toBe(resting)

  await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
  const sheet = page.getByTestId('activity-filters')
  if (isPhone(page)) await activate(sheet)
  await activate(page.getByTestId('activity-filter-action'))
  await activate(page.getByRole('menuitemradio', { name: 'Created' }))
  await expect.poll(() => styleIn(page.getByTestId('activity-filter-action'), 'light', 'background')).not.toBe(resting)
  if (isPhone(page)) {
    await page.keyboard.press('Escape')
    await expect.poll(() => styleIn(sheet, 'light', 'background')).not.toBe(resting)
  }
})

test('chips, comments and links in text keep their own looks', async ({ page }) => {
  const { org, parent, child } = await family(page)
  const heading = uuidv7()
  const target = await createPage(page.request, org, { doc: { schemaVersion: 1, content: [{ type: 'heading', attrs: { id: heading, level: 2 }, content: [{ type: 'text', text: 'Reconnect' }] }] } })
  await cmd(page.request, 'issues.AddComment', {
    orgId: org.orgId, issueId: parent.id, commentId: uuidv7(),
    content: { schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: uuidv7() }, content: [
      { type: 'issueRef', attrs: { issueId: child.id, text: child.key } },
      { type: 'sectionLink', attrs: { pageId: target, blockId: heading, text: 'Reconnect' } },
    ] }] },
  })
  await page.goto(`/o/${org.orgId}/issue/${parent.key}`)
  const comment = page.getByTestId('comment-body')
  await expect(comment.locator('p').first()).toHaveCSS('font-size', '14px')

  const glyph = comment.getByTestId('issue-chip').getByTestId('status-icon')
  const chip = await comment.getByTestId('chip-key').evaluate((el) => getComputedStyle(el).color)
  await expect(glyph).toBeVisible()
  await expect(glyph).not.toHaveCSS('color', chip)
  const accent = await comment.getByTestId('page-chip').locator('svg').evaluate((el) => getComputedStyle(el).color)
  await expect(glyph).not.toHaveCSS('color', accent)

  const section = comment.getByTestId('page-chip').getByTestId('chip-section')
  await expect(section).toHaveCSS('font-size', '13px')
  await expect(section).toHaveCSS('box-shadow', 'none')
})
