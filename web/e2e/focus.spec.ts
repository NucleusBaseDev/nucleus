import { v7 as uuidv7 } from 'uuid'
import { expect, ROOT_PASSWORD, signInForm, test as fresh } from './fresh-server.ts'
import { dot, dotBeside, noDot, outlines, settled } from './focus-helpers.ts'
import { cmd, createPage, enterEdit, firstOrg, isPhone, openRail, row, uniq, type Org } from './kb-helpers.ts'
import { test, type Page } from './test.ts'

// FEN-26 and FEN-27: the focus dot in place of every outline, and the project
// list's keys.

const prefix = () => 'D' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')

async function project(page: Page, org: Org, issues: number) {
  const p = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Dots', keyPrefix: prefix() })
  for (let i = 1; i <= issues; i++) await cmd(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: p.id, title: `Row ${i}` })
  return p
}

test('keys after a click on empty space draw nothing, on any screen', async ({ page }) => {
  const org = await firstOrg(page.request)
  const p = await project(page, org, 1)
  const pid = await createPage(page.request, org)
  for (const url of [`/o/${org.orgId}/p/${p.keyPrefix}`, `/o/${org.orgId}/issue/${p.keyPrefix}-1`, `/o/${org.orgId}/page/${pid}`, '/settings/accessibility']) {
    await page.goto(url)
    await expect(page.locator('main')).toBeVisible()
    await expect(page.getByTestId('branded-loader')).toHaveCount(0)
    const main = (await page.locator('main').boundingBox())!
    await page.mouse.click(main.x + 6, main.y + main.height - 30)
    for (const key of ['Shift', 'q', 'x']) await page.keyboard.press(key)
    await noDot(page)
    expect(await outlines(page)).toEqual([])
  }
})

test('tabbing shows the dot beside each control, never an outline', async ({ page }) => {
  const org = await firstOrg(page.request)
  const p = await project(page, org, 2)
  await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
  await expect(page.getByTestId('issue-list')).toBeVisible()
  let marked = 0
  for (let i = 0; i < 25; i++) {
    await page.keyboard.press('Tab')
    await settled(page)
    expect(await outlines(page)).toEqual([])
    if (await dot(page).isVisible()) marked++
  }
  expect(marked).toBeGreaterThan(5)

  const field = page.getByTestId('quick-add')
  await field.focus()
  await dotBeside(page, page.locator('.quick-add'))
  const status = page.getByTestId('status-button').first()
  await status.focus()
  await dotBeside(page, status)
  // Inside a menu the dot keeps within the item.
  await page.keyboard.press('Enter')
  const item = page.getByRole('menu').locator('[role^="menuitem"]:focus')
  await expect(item).toBeVisible()
  await dotBeside(page, item, 'edge')
})

test('in a crowded row the dot goes under the control, off its neighbour', async ({ page }) => {
  test.skip(isPhone(page), 'the desktop top row')
  const org = await firstOrg(page.request)
  const pid = await createPage(page.request, org)
  await page.goto(`/o/${org.orgId}/page/${pid}`)
  const history = page.getByTestId('history-toggle')
  await expect(history).toBeVisible()
  await history.focus()
  await page.keyboard.press('Shift')
  await dotBeside(page, history, 'under')
})

test('the dot follows the folder tree and leaves with a control scrolled out of sight', async ({ page }) => {
  test.skip(isPhone(page), 'the desktop rail')
  const org = await firstOrg(page.request)
  const name = uniq('Dotted')
  await createPage(page.request, org, { name })
  await page.goto(`/o/${org.orgId}`)
  const rail = await openRail(page)
  await expect(row(page, name)).toBeVisible()
  await row(page, name).focus()
  await page.keyboard.press('Shift')
  await dotBeside(page, row(page, name))
  await expect(rail).toBeVisible()

  const p = await project(page, org, 30)
  await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
  await expect(page.getByTestId('issue-list')).toBeVisible()
  await page.keyboard.press('j')
  const first = page.getByTestId('issue-row').first().locator('.issue-row-line')
  await dotBeside(page, first)
  await page.locator('main').evaluate((el) => (el.scrollTop = el.scrollHeight))
  await noDot(page)
  await page.locator('main').evaluate((el) => (el.scrollTop = 0))
  await dotBeside(page, first)
})

test('a long page being edited keeps its dot on the part still showing', async ({ page }) => {
  const org = await firstOrg(page.request)
  const pid = await createPage(page.request, org, { doc: { schemaVersion: 1, content: Array.from({ length: 80 }, (_, i) => ({ type: 'paragraph', content: [{ type: 'text', text: `Line ${i}` }] })) } })
  await page.goto(`/o/${org.orgId}/page/${pid}`)
  await enterEdit(page)
  await page.keyboard.press('ControlOrMeta+End')
  await page.keyboard.type(' typed at the foot')
  const main = page.locator('main')
  await main.evaluate((el) => (el.scrollTop = el.scrollHeight))
  expect((await page.getByTestId('editor').boundingBox())!.y).toBeLessThan(0)
  await expect(dot(page)).toBeVisible()
  const [d, m] = [(await dot(page).boundingBox())!, (await main.boundingBox())!]
  expect(d.y).toBeGreaterThan(m.y)
  expect(d.y).toBeLessThan(m.y + m.height)
})

test('arrows and J K move through the project list; Enter opens; coming back marks the issue', async ({ page, browserName }) => {
  const org = await firstOrg(page.request)
  const p = await project(page, org, 3)
  await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
  await expect(page.getByTestId('issue-row')).toHaveCount(3)
  const link = (n: number) => page.getByTestId('issue-row').nth(n).getByRole('link')
  const line = (n: number) => page.getByTestId('issue-row').nth(n).locator('.issue-row-line')
  await noDot(page)
  await page.keyboard.press('j')
  await expect(link(0)).toBeFocused()
  await dotBeside(page, line(0))
  await page.keyboard.press('ArrowDown')
  await expect(link(1)).toBeFocused()
  await page.keyboard.press('j')
  await page.keyboard.press('j')
  await expect(link(2)).toBeFocused()
  await dotBeside(page, line(2))
  await page.keyboard.press('k')
  await page.keyboard.press('ArrowUp')
  await page.keyboard.press('ArrowUp')
  await expect(link(0)).toBeFocused()
  // From a row's status button, the next row.
  await page.getByTestId('status-button').first().focus()
  await page.keyboard.press('j')
  await expect(link(1)).toBeFocused()

  // A field and an open menu keep their keys.
  const quick = page.getByTestId('quick-add')
  await quick.focus()
  await page.keyboard.type('jk')
  await page.keyboard.press('ArrowDown')
  await expect(quick).toHaveValue('jk')
  await expect(quick).toBeFocused()
  await quick.fill('')
  await page.getByTestId('status-button').first().click()
  await expect(page.getByRole('menu')).toBeVisible()
  await page.keyboard.press('j')
  await page.keyboard.press('ArrowDown')
  await expect(page.getByRole('menu')).toBeVisible()
  await page.keyboard.press('Escape')
  // The menu hands focus back to its button as it goes.
  await expect(page.getByRole('menu')).toHaveCount(0)
  await expect(page.getByTestId('status-button').first()).toBeFocused()

  // At the ends the key is the page's again: an arrow scrolls it.
  await page.setViewportSize({ width: page.viewportSize()!.width, height: 320 })
  const top = () => page.locator('main').evaluate((el) => el.scrollTop)
  await page.locator('main').evaluate((el) => (el.scrollTop = 0))
  await link(0).focus()
  await page.locator('main').evaluate((el) => (el.scrollTop = 40))
  await page.keyboard.press('ArrowUp')
  // WebKit's own arrow-key scrolling of an inner scroller is unreliable
  // under automation; the app only declines the key there, which the
  // focus assertion below still checks.
  if (browserName !== 'webkit') await expect.poll(top).toBeLessThan(40)
  await expect(link(0)).toBeFocused()
  await page.setViewportSize({ width: page.viewportSize()!.width, height: 800 })

  await link(1).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('issue-view')).toBeVisible()
  // Back with the mouse: the issue just left is marked all the same.
  await page.getByTestId('issue-back').click()
  await expect(link(1)).toBeFocused()
  await dotBeside(page, line(1))
  // Switching window blurs the row while focus stays: the mark stays too.
  await link(1).dispatchEvent('blur')
  await expect(link(1)).toHaveAttribute('data-focus-mark', '')
  // The mark goes once focus moves on by the mouse.
  await page.getByRole('heading', { name: 'Dots' }).click()
  await noDot(page)
  await expect(link(1)).not.toHaveAttribute('data-focus-mark', '')
})

fresh('the sign-in page marks focus with the dot', async ({ page, freshRoot }) => {
  await page.goto(freshRoot.baseURL + '/login')
  const username = page.getByLabel('Username')
  await expect(username).toBeFocused()
  const box = page.locator('.auth-input').first()
  await page.keyboard.press('Shift')
  await dotBeside(page, box)
  // The reveal button is told apart from the password field it sits in.
  const reveal = page.getByRole('button', { name: 'Show password' })
  await reveal.focus()
  await page.keyboard.press('Shift')
  await dotBeside(page, reveal, 'under')
  for (let i = 0; i < 6; i++) {
    await page.keyboard.press('Tab')
    await settled(page)
    expect(await outlines(page)).toEqual([])
  }
  await signInForm(page, ROOT_PASSWORD)
})
