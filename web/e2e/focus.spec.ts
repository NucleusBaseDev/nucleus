import { v7 as uuidv7 } from 'uuid'
import { expect, ROOT_PASSWORD, signInForm, test as fresh } from './fresh-server.ts'
import { focusLine, noLine } from './focus-helpers.ts'
import { cmd, createPage, enterEdit, firstOrg, isPhone, openRail, row, uniq, type Org } from './kb-helpers.ts'
import { test, type Page } from './test.ts'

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
    await noLine(page)
  }
})

test('navigation marks controls and menu rows until another key or pointer press', async ({ page }) => {
  const org = await firstOrg(page.request)
  const p = await project(page, org, 2)
  await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
  const field = page.getByTestId('quick-add')
  await field.click()
  await noLine(page)
  await page.keyboard.press('ArrowRight')
  await focusLine(page.locator('.quick-add'))
  await expect(field).toHaveCSS('outline-style', 'none')
  await field.click()
  await noLine(page)
  await page.keyboard.press('Tab')
  const status = page.getByTestId('status-button').first()
  await status.focus()
  await focusLine(status)
  await page.keyboard.press('Enter')
  const menu = page.getByRole('menu')
  await expect(menu).toBeVisible()
  await noLine(page)
  await page.keyboard.press('ArrowDown')
  await focusLine(menu.locator('[role^="menuitem"]:focus'), true)
  await page.keyboard.press('Shift')
  await noLine(page)
})

test('the tree and rail rows draw inside their edges and the avatar keeps its gap', async ({ page }) => {
  test.skip(isPhone(page), 'the desktop rail')
  const org = await firstOrg(page.request)
  const name = uniq('Page')
  await createPage(page.request, org, { name })
  await page.goto(`/o/${org.orgId}`)
  await openRail(page)
  await page.keyboard.press('Tab')
  await row(page, name).focus()
  await focusLine(row(page, name), true)
  const today = page.getByTestId('nav-today')
  await today.focus()
  await focusLine(today, true)
  const avatar = page.getByTestId('avatar')
  await avatar.focus()
  await focusLine(avatar)
  const context = page.getByTestId('context-row')
  await context.focus()
  await focusLine(context, true)
})

test('the focus line uses the theme token and forced-colors Highlight', async ({ page }) => {
  await page.goto('/settings/accessibility')
  const control = page.getByRole('checkbox', { name: 'Single-key shortcuts' })
  await page.keyboard.press('Tab')
  await control.focus()
  for (const colorScheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme })
    await expect(page.locator('html')).toHaveAttribute('data-theme', colorScheme)
    await focusLine(control)
    const expected = await control.evaluate((el) => {
      const probe = document.createElement('span')
      probe.style.color = 'var(--focus-ring)'
      el.parentElement!.append(probe)
      const color = getComputedStyle(probe).color
      probe.remove()
      return color
    })
    await expect(control).toHaveCSS('outline-color', expected)
  }
  await page.emulateMedia({ forcedColors: 'active' })
  const expected = await control.evaluate((el) => {
    const probe = document.createElement('span')
    probe.style.color = 'Highlight'
    el.parentElement!.append(probe)
    const color = getComputedStyle(probe).color
    probe.remove()
    return color
  })
  await focusLine(control)
  await expect(control).toHaveCSS('outline-color', expected)
})

test('the editor body stays unmarked during navigation', async ({ page }) => {
  const org = await firstOrg(page.request)
  const pid = await createPage(page.request, org, { doc: { schemaVersion: 1, content: Array.from({ length: 80 }, (_, i) => ({ type: 'paragraph', content: [{ type: 'text', text: `Line ${i}` }] })) } })
  await page.goto(`/o/${org.orgId}/page/${pid}`)
  await enterEdit(page)
  await page.keyboard.press('ControlOrMeta+End')
  await page.keyboard.type(' typed at the foot')
  const main = page.locator('main')
  await main.evaluate((el) => (el.scrollTop = el.scrollHeight))
  expect((await page.getByTestId('editor').boundingBox())!.y).toBeLessThan(0)
  await page.keyboard.press('ArrowLeft')
  await noLine(page)
})

test('arrows and J K move through the project list; Enter opens; coming back restores focus without a line', async ({ page, browserName }) => {
  const org = await firstOrg(page.request)
  const p = await project(page, org, 3)
  await page.goto(`/o/${org.orgId}/p/${p.keyPrefix}`)
  await expect(page.getByTestId('issue-row')).toHaveCount(3)
  const link = (n: number) => page.getByTestId('issue-row').nth(n).getByRole('link')
  const line = (n: number) => page.getByTestId('issue-row').nth(n).locator('.issue-row-line')
  await noLine(page)
  await page.keyboard.press('j')
  await expect(link(0)).toBeFocused()
  await noLine(page)
  await page.keyboard.press('ArrowDown')
  await expect(link(1)).toBeFocused()
  await focusLine(line(1), true)
  await page.keyboard.press('j')
  await page.keyboard.press('j')
  await expect(link(2)).toBeFocused()
  await noLine(page)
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
  for (const [key, label] of [['j', 'Next issue'], ['k', 'Previous issue']]) {
    const arrow = page.getByRole('button', { name: label })
    await expect(arrow).toBeEnabled()
    await page.keyboard.press(key)
    await expect(arrow).toHaveAttribute('data-flash', 'true')
    await expect(arrow).not.toHaveAttribute('data-flash')
    await noLine(page)
  }
  await page.keyboard.press('j')
  const nextArrow = page.getByRole('button', { name: 'Next issue' })
  await expect(nextArrow).toHaveAttribute('aria-disabled', 'true')
  await expect(nextArrow).not.toHaveAttribute('data-flash')
  await page.keyboard.press('j')
  await expect(nextArrow).toHaveAttribute('data-flash', 'true')
  await expect(nextArrow).not.toHaveAttribute('data-flash')
  await page.keyboard.press('k')
  await expect(nextArrow).toBeEnabled()
  await page.getByTestId('issue-back').click()
  await expect(link(1)).toBeFocused()
  await noLine(page)
})

fresh('sign-in fields and the reveal button have separate navigation lines', async ({ page, freshRoot }) => {
  await page.goto(freshRoot.baseURL + '/login')
  const username = page.getByLabel('Username')
  await expect(username).toBeFocused()
  await noLine(page)
  await page.keyboard.press('Tab')
  await page.keyboard.press('Shift+Tab')
  await expect(username).toBeFocused()
  await focusLine(page.locator('.auth-input').first())
  const reveal = page.getByRole('button', { name: 'Show password' })
  await reveal.focus()
  await focusLine(reveal)
  await expect(page.locator('.auth-input').last()).toHaveCSS('outline-style', 'none')
  await signInForm(page, ROOT_PASSWORD)
})
