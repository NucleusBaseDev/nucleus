import { expect, test } from './test.ts'
import { createFolder, createPage, firstOrg, isPhone, openRail, uniq } from './kb-helpers.ts'

test('panels can be hidden independently without losing an edit', async ({ page }) => {
  const org = await firstOrg(page.request)
  const id = await createPage(page.request, org, { name: uniq('A').padEnd(50, 'A') })
  await page.goto(`/o/${org.orgId}/page/${id}`)
  const editor = page.getByTestId('editor')
  await editor.click()
  await page.keyboard.type('unsaved panel text')
  const side = page.getByRole('button', { name: 'Hide side panel' })
  await side.click()
  await expect(page.getByRole('button', { name: 'Show side panel' })).toBeVisible()
  if (!isPhone(page)) {
    await page.getByRole('button', { name: 'Hide navigation' }).click()
    await expect(page.getByRole('button', { name: 'Show navigation' })).toBeVisible()
    await page.getByRole('button', { name: 'Show navigation' }).click()
  }
  await page.getByRole('button', { name: 'Show side panel' }).click()
  if (!isPhone(page)) {
    await editor.click()
    await page.keyboard.press('ControlOrMeta+Alt+Shift+l')
    await expect(page.getByRole('button', { name: 'Show navigation' })).toBeVisible()
    await page.keyboard.press('ControlOrMeta+Alt+Shift+l')
    await expect(page.getByRole('button', { name: 'Hide navigation' })).toBeVisible()
    await page.keyboard.press('ControlOrMeta+Alt+Shift+r')
    await expect(page.getByRole('button', { name: 'Show side panel' })).toBeVisible()
    await page.keyboard.press('ControlOrMeta+Alt+Shift+r')
  }
  await expect(editor).toContainText('unsaved panel text')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('wide tables scroll inside the editor and long titles wrap', async ({ page }) => {
  const org = await firstOrg(page.request)
  const cell = (type: string, text: string) => ({ type, content: [{ type: 'text', text }] })
  const cells = Array.from({ length: 12 }, (_, i) => cell('tableHeader', `Column ${i} long heading`))
  const id = await createPage(page.request, org, { name: uniq('Wide').padEnd(50, 'W'), doc: {
    schemaVersion: 1,
    content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Readable prose' }] }, { type: 'table', content: [{ type: 'tableRow', content: cells }] }],
  } })
  await page.goto(`/o/${org.orgId}/page/${id}`)
  const scroll = page.locator('.nb-table-scroll')
  await expect(scroll).toBeVisible()
  expect(await scroll.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  const title = page.getByRole('textbox', { name: 'Page name' })
  await expect(title).toHaveValue(/W{10}/)
  if (isPhone(page)) expect(await title.evaluate((el) => el.getBoundingClientRect().height > parseFloat(getComputedStyle(el).lineHeight) * 1.5)).toBe(true)
})


test('folder full name is available on focus and hover', async ({ page }) => {
  const org = await firstOrg(page.request)
  const name = uniq('Folder').padEnd(50, 'x')
  await createFolder(page.request, org, name)
  await page.goto(`/o/${org.orgId}`)
  const rail = await openRail(page)
  const folder = rail.getByRole('treeitem', { name, exact: true })
  await expect(folder).toHaveAttribute('title', name)
  if (!isPhone(page)) {
    await rail.locator('.kb-tree-scroll').evaluate((el) => { (el as HTMLElement).style.height = '35px'; (el as HTMLElement).style.flex = 'none' })
    await folder.scrollIntoViewIfNeeded()
    await folder.focus()
    await expect(folder).toBeFocused()
    await expect(page.getByRole('tooltip')).toHaveText(name)
    await folder.hover()
    const tooltip = page.getByRole('tooltip')
    await expect(tooltip).toHaveText(name)
    expect(await tooltip.evaluate((el) => !!el.closest('.kb-tree-scroll'))).toBe(false)
    const box = await tooltip.boundingBox()
    expect(box && box.x >= 0 && box.y >= 0 && box.x + box.width <= page.viewportSize()!.width && box.y + box.height <= page.viewportSize()!.height).toBe(true)
  }
})
