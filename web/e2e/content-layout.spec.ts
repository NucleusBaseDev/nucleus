import { expect, routedTest, test } from './test.ts'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createFolder, createPage, enterEdit, firstOrg, isPhone, isolatedOrg, itemAction, openRail, row, uniq } from './kb-helpers.ts'

routedTest('cold page load centers the branded loader in the content box', async ({ page }) => {
  const org = await firstOrg(page.request)
  const id = await createPage(page.request, org)
  let release!: () => void
  const held = new Promise<void>((resolve) => { release = resolve })
  await page.route(`**/api/v1/o/${org.orgId}/pages/${id}`, async (route) => {
    await held
    await route.continue()
  })
  try {
    await page.goto(`/o/${org.orgId}/page/${id}`)
    const loader = page.getByTestId('branded-loader')
    const box = page.locator('#content')
    await expect(box).toBeVisible()
    await expect(loader).toBeVisible()
    const center = await box.boundingBox()
    const mark = await loader.boundingBox()
    expect(Math.abs(mark!.x + mark!.width / 2 - center!.x - center!.width / 2)).toBeLessThan(2)
    expect(Math.abs(mark!.y + mark!.height / 2 - center!.y - center!.height / 2)).toBeLessThan(2)
  } finally {
    release()
  }
  await expect(page.getByTestId('editor')).toBeVisible()
})

test('panels can be hidden independently without losing an edit', async ({ page }) => {
  const org = await firstOrg(page.request)
  const id = await createPage(page.request, org, { name: uniq('A').padEnd(50, 'A') })
  await page.goto(`/o/${org.orgId}/page/${id}`)
  const editor = page.getByTestId('editor')
  await enterEdit(page)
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
  await expect(editor).toContainText('unsaved panel text')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('[ and ] toggle the panels only while reading, outside menus and the tree', async ({ page }) => {
  test.skip(isPhone(page), 'keyboard shortcuts')
  const org = await firstOrg(page.request)
  const name = uniq('Keys')
  const id = await createPage(page.request, org, { name })
  await page.goto(`/o/${org.orgId}/page/${id}`)
  const editor = page.getByTestId('editor')
  const shown = async (navigation: boolean, side: boolean) => {
    await expect(page.getByRole('button', { name: `${navigation ? 'Hide' : 'Show'} navigation` })).toBeVisible()
    await expect(page.getByRole('button', { name: `${side ? 'Hide' : 'Show'} side panel` })).toBeVisible()
  }
  await expect(editor).toBeVisible()
  await shown(true, true)
  await page.keyboard.press('[')
  await shown(false, true)
  await page.keyboard.press(']')
  await shown(false, false)
  await page.keyboard.press('[')
  await page.keyboard.press(']')
  await shown(true, true)
  // The former letters do nothing.
  await page.keyboard.press('l')
  await page.keyboard.press('r')
  await shown(true, true)

  // The tree takes its own keys, and an open menu owns them.
  await row(page, name).focus()
  await page.keyboard.press('[')
  await page.keyboard.press(']')
  await shown(true, true)
  await page.getByRole('button', { name: 'New in Knowledge' }).click()
  await expect(page.getByRole('menu')).toBeVisible()
  await page.keyboard.press('[')
  await page.keyboard.press(']')
  await page.keyboard.press('Escape')
  await shown(true, true)

})

test('[ and ] never toggle the panels while editing', async ({ page }) => {
  test.skip(isPhone(page), 'keyboard shortcuts')
  const org = await isolatedOrg(page.request, 'Panel editing')
  const id = await createPage(page.request, org)
  await page.goto(`/o/${org.orgId}/page/${id}`)
  const editor = page.getByTestId('editor')
  const shown = async (navigation: boolean, side: boolean) => {
    await expect(page.getByRole('button', { name: `${navigation ? 'Hide' : 'Show'} navigation` })).toBeVisible()
    await expect(page.getByRole('button', { name: `${side ? 'Hide' : 'Show'} side panel` })).toBeVisible()
  }
  await expect(editor).toBeVisible()
  await shown(true, true)
  await enterEdit(page)
  await page.keyboard.type('[]')
  await expect(editor).toContainText('[]')
  await shown(true, true)
  // Edit mode with the focus outside any field: still only a click toggles.
  await page.getByTestId('edit-toggle').focus()
  await page.keyboard.press('[')
  await page.keyboard.press(']')
  await shown(true, true)
  await page.getByRole('button', { name: 'Hide side panel' }).click()
  await shown(true, false)
  await page.getByTestId('edit-toggle').click()
  await page.keyboard.press(']')
  await shown(true, true)
})

test('hidden panels stay hidden across items, J and K, and reloads', async ({ page }) => {
  const org = await firstOrg(page.request)
  const project = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', {
    orgId: org.orgId,
    projectId: uuidv7(),
    workspaceId: org.wsId,
    name: 'Panels',
    keyPrefix: 'P' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join(''),
  })
  const issue = (title: string) => cmd<{ key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title })
  await issue('One')
  await issue('Two')
  const pid = await createPage(page.request, org)
  await page.goto(`/o/${org.orgId}/p/${project.keyPrefix}`)
  await page.getByTestId('issue-row').first().getByRole('link').click()
  await expect(page.getByTestId('issue-status')).toBeVisible()
  const show = page.getByRole('button', { name: 'Show side panel' })
  await page.getByRole('button', { name: 'Hide side panel' }).click()
  // On the phone the status stays, over the title.
  if (isPhone(page)) {
    await expect(page.getByTestId('issue-priority')).toHaveCount(0)
    await expect(page.getByTestId('issue-status')).toBeVisible()
  } else await expect(page.getByTestId('issue-side')).toHaveAttribute('inert', '')

  const before = await page.getByTestId('issue-title').textContent()
  await page.getByRole('button', { name: 'Next issue' }).click()
  await expect(page.getByTestId('issue-title')).not.toHaveText(before!)
  await expect(show).toBeVisible()
  if (!isPhone(page)) {
    await page.keyboard.press('k')
    await expect(page.getByTestId('issue-title')).toHaveText(before!)
    await expect(show).toBeVisible()
    await page.keyboard.press(']')
    await expect(page.getByTestId('issue-status')).toBeVisible()
    await page.keyboard.press(']')
    await expect(show).toBeVisible()
    // The status shortcut opens the pane its control lives in.
    await page.keyboard.press('s')
    await expect(page.getByTestId('status-menu')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('status-menu')).toHaveCount(0)
    await page.getByRole('button', { name: 'Hide side panel' }).click()
    await page.getByRole('button', { name: 'Hide navigation' }).click()
  }
  await page.reload()
  await expect(show).toBeVisible()
  if (isPhone(page)) {
    await expect(page.getByTestId('issue-priority')).toHaveCount(0)
    await expect(page.getByTestId('issue-status')).toBeVisible()
  } else await expect(page.getByTestId('issue-side')).toHaveAttribute('inert', '')
  await page.goto(`/o/${org.orgId}/page/${pid}`)
  await expect(show).toBeVisible()
  await expect(page.getByTestId('page-side')).toHaveAttribute('inert', '')
  if (!isPhone(page)) await expect(page.getByRole('button', { name: 'Show navigation' })).toBeVisible()

  // Asking for History opens the pane, and that is remembered too.
  await (await itemAction(page, 'history-toggle')).click()
  await expect(page.getByRole('button', { name: 'Hide side panel' })).toBeVisible()
  await page.reload()
  await expect(page.getByTestId('backlinks')).toBeVisible()
  if (!isPhone(page)) {
    await page.getByRole('button', { name: 'Show navigation' }).click()
    await page.reload()
    await expect(page.getByRole('button', { name: 'Hide navigation' })).toBeVisible()
  }
})

test('short content does not scroll and project branding preserves the navigation toggle', async ({ page }) => {
  test.skip(isPhone(page), 'the desktop frame')
  const org = await firstOrg(page.request)
  const pid = await createPage(page.request, org)
  const main = page.locator('main')
  const overflow = () => main.evaluate((el) => el.scrollHeight - el.clientHeight)
  await page.goto(`/o/${org.orgId}/page/${pid}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  await expect.poll(overflow).toBe(0)

  const project = await cmd<{ keyPrefix: string }>(page.request, 'issues.CreateProject', {
    orgId: org.orgId,
    projectId: uuidv7(),
    workspaceId: org.wsId,
    name: 'Corner only',
    keyPrefix: 'C' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join(''),
  })
  await page.goto(`/o/${org.orgId}/p/${project.keyPrefix}`)
  await expect(page.getByTestId('no-issues')).toBeVisible()
  const toggle = page.getByTestId('navigation-panel-toggle')
  const [t, m] = [(await toggle.boundingBox())!, (await main.boundingBox())!]
  const gutter = await main.evaluate((el) => ((el as HTMLElement).offsetWidth - el.clientWidth) / 2)
  expect([Math.round(t.x - m.x), Math.round(t.y - m.y)]).toEqual([Math.round(16 + gutter), 12])
  const header = page.getByTestId('top-bar')
  const logo = header.getByRole('img', { name: 'Corner only', exact: true })
  await expect(logo).toBeVisible()
  const logoBox = (await logo.boundingBox())!
  expect([logoBox.width, logoBox.height]).toEqual([32, 32])
  expect((await header.boundingBox())!.height).toBe(60)
})

routedTest('a refused new page shows its reason, Retry and Discard whole in a narrow window', async ({ page }) => {
  const org = await firstOrg(page.request)
  await page.goto(`/o/${org.orgId}/page/${await createPage(page.request, org)}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  if (!isPhone(page)) await page.setViewportSize({ width: 900, height: 700 })
  await page.route('**/api/v1/cmd/kb.CreatePage', (r) => r.fulfill({ status: 403, json: { code: 'forbidden', message: 'refused' } }))
  const rail = await openRail(page)
  await rail.getByRole('button', { name: 'New in Knowledge' }).click()
  const refusal = page.waitForResponse('**/api/v1/cmd/kb.CreatePage')
  await page.getByRole('menuitem', { name: 'New page' }).click()
  expect((await refusal).status()).toBe(403)
  const status = page.getByTestId('save-status')
  await expect(status).toHaveAttribute('data-state', 'error')
  const main = (await page.locator('main').boundingBox())!
  for (const name of ['Retry', 'Discard']) {
    const button = status.getByRole('button', { name })
    await expect(button).toBeVisible()
    // Whole: inside the box, with nothing clipping or covering either end.
    const b = (await button.boundingBox())!
    expect(b.x).toBeGreaterThanOrEqual(main.x)
    expect(b.x + b.width).toBeLessThanOrEqual(main.x + main.width)
    expect(
      await button.evaluate((el) => {
        const r = el.getBoundingClientRect()
        return [r.x + 2, r.right - 2].every((x) => el.contains(document.elementFromPoint(x, r.y + r.height / 2)))
      }),
    ).toBe(true)
  }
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
  const scroll = page.getByTestId('table-scroll')
  await expect(scroll).toBeVisible()
  expect(await scroll.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  const title = page.getByTestId('page-title')
  await expect(title).toHaveText(/W{10}/)
  const wraps = (el: Element) => el.getBoundingClientRect().height > parseFloat(getComputedStyle(el).lineHeight) * 1.5
  if (isPhone(page)) {
    expect(await title.evaluate(wraps)).toBe(true)
    await enterEdit(page)
    expect(await page.getByRole('textbox', { name: 'Page name' }).evaluate(wraps)).toBe(true)
  }
})


test('folder full name is available on focus and hover', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Folder tooltip')
  const name = uniq('Folder').padEnd(50, 'x')
  await createFolder(page.request, org, name)
  await page.goto(`/o/${org.orgId}`)
  const rail = await openRail(page)
  const folder = rail.getByRole('treeitem', { name, exact: true })
  await expect(folder).not.toHaveAttribute('title')
  await expect(folder.locator('[data-tree-name]')).not.toHaveAttribute('title')
  if (!isPhone(page)) {
    // Projects and Knowledge scroll together (FEN-176): shrink their scroller so the folder is scrolled to.
    await rail.getByTestId('rail-scroll').evaluate((el) => { (el as HTMLElement).style.height = '35px'; (el as HTMLElement).style.flex = 'none' })
    await folder.scrollIntoViewIfNeeded()
    // The tooltip hides on scroll: let that scroll's event pass before focusing.
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
    await folder.focus()
    await expect(folder).toBeFocused()
    // The pre-delay assertion lives in KbTree.test.tsx with fake timers.
    await expect(page.getByRole('tooltip')).toHaveText(name)
    await folder.hover()
    const tooltip = page.getByRole('tooltip')
    await expect(tooltip).toHaveText(name)
    expect(await tooltip.evaluate((el) => !!el.closest('[data-testid="rail-scroll"]'))).toBe(false)
    const box = await tooltip.boundingBox()
    expect(box && box.x >= 0 && box.y >= 0 && box.x + box.width <= page.viewportSize()!.width && box.y + box.height <= page.viewportSize()!.height).toBe(true)
    // Leaving either trigger alone must not close the tooltip.
    await page.getByRole('button', { name: 'Hide navigation' }).hover()
    await expect(tooltip).toHaveText(name)
    await folder.hover()
    await page.getByRole('button', { name: 'Hide navigation' }).focus()
    await expect(tooltip).toHaveText(name)
    // Moving slowly across the gap does not close the tooltip.
    const tipBox = (await tooltip.boundingBox())!
    await page.mouse.move(tipBox.x - 4, tipBox.y + tipBox.height / 2)
    await page.waitForTimeout(300)
    await expect(tooltip).toHaveText(name)
    // The tooltip can be reached and stays dismissed until the trigger is left.
    await tooltip.hover()
    await expect(tooltip).toHaveText(name)
    await page.keyboard.press('Escape')
    await expect(tooltip).toHaveCount(0)
    await folder.focus()
    await expect(tooltip).toHaveCount(0)
    await page.getByRole('button', { name: 'Hide navigation' }).focus()
    await folder.focus()
    await expect(tooltip).toHaveText(name)
    await page.keyboard.press('ArrowRight')
    await expect(folder).toHaveAttribute('aria-expanded', 'true')
    // Escape belongs to the inline rename field even with a tooltip open.
    await folder.hover()
    await expect(tooltip).toHaveText(name)
    await page.keyboard.press('F2')
    const rename = page.getByRole('textbox', { name: `Rename ${name}` })
    await expect(rename).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(folder).toBeFocused()
  }
})

test('clipped page names are revealed on hover and focus', async ({ page }) => {
  test.skip(isPhone(page), 'mouse and keyboard navigation')
  // Live updates from other workers inserting into the shared tree can move
  // rows under the pointer while this test is checking hover and focus.
  const org = await isolatedOrg(page.request, 'Page tooltip')
  const shortName = 'Page'
  const longName = shortName.padEnd(50, 'W')
  const otherLongName = shortName.padEnd(50, 'X')
  const id = await createPage(page.request, org, { name: longName })
  await createPage(page.request, org, { name: otherLongName })
  await createPage(page.request, org, { name: shortName })
  // The rail's tree area is about two rows tall at 720px (FEN-163): focusing
  // the first row would scroll the tree under the pointer.
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.goto(`/o/${org.orgId}/page/${id}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  await enterEdit(page)
  const rail = await openRail(page)
  const long = rail.getByRole('treeitem', { name: longName, exact: true })
  const otherLong = rail.getByRole('treeitem', { name: otherLongName, exact: true })
  const short = rail.getByRole('treeitem', { name: shortName, exact: true })
  await long.scrollIntoViewIfNeeded()
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))))
  expect(await long.locator('[data-tree-name]').evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true)
  await long.hover()
  await expect(page.getByRole('tooltip')).toHaveText(longName)
  await page.getByRole('tooltip').hover()
  await otherLong.focus()
  await expect(page.getByRole('tooltip')).toHaveText(otherLongName)
  await long.focus()
  await short.hover()
  await expect(long).toBeFocused()
  await expect(page.getByRole('tooltip')).toHaveText(longName)
  await short.focus()
  await expect(page.getByRole('tooltip')).toHaveCount(0)
  expect(await short.locator('[data-tree-name]').evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await expect(short.locator('[data-tree-name]')).not.toHaveAttribute('title')
  await long.focus()
  await expect(page.getByRole('tooltip')).toHaveText(longName)
  await long.hover()
  await short.focus()
  await expect(page.getByRole('tooltip')).toHaveText(longName)
  await page.getByRole('tooltip').hover()
  await expect(page.getByRole('tooltip')).toHaveText(longName)
  await page.keyboard.press('Escape')
  await expect(page.getByRole('tooltip')).toHaveCount(0)
  await expect(page.getByTestId('editor')).toHaveAttribute('data-mode', 'edit')
  await otherLong.hover()
  await expect(page.getByRole('tooltip')).toHaveText(otherLongName)
  await long.hover()
  await expect(page.getByRole('tooltip')).toHaveText(longName)
  await long.getByRole('button', { name: `More actions for ${longName}` }).click()
  await expect(page.getByRole('menu')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toHaveCount(0)
  await expect(page.getByTestId('editor')).toHaveAttribute('data-mode', 'edit')
  await long.hover()
  await expect(page.locator('[data-tree-tooltip="page"]')).toHaveText(longName)
  const editor = page.getByTestId('editor')
  await editor.focus()
  await page.keyboard.type('/')
  await expect(page.getByRole('listbox', { name: 'Insert block' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('listbox', { name: 'Insert block' })).toHaveCount(0)
  await expect(editor).toHaveAttribute('data-mode', 'edit')
  await editor.evaluate((el) => el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true, isComposing: true })))
  await expect(page.locator('[data-tree-tooltip="page"]')).toBeVisible()
})

test('page tooltips do not follow folder focus or removed rows', async ({ page }) => {
  test.skip(isPhone(page), 'mouse and keyboard navigation')
  const org = await isolatedOrg(page.request, 'Removed tooltip')
  await page.setViewportSize({ width: 1280, height: 900 })
  const folderName = uniq('Folder').padEnd(50, 'F')
  const pageName = uniq('Nested').padEnd(50, 'W')
  const folderId = await createFolder(page.request, org, folderName)
  const id = await createPage(page.request, org, { name: pageName, folderId })
  await page.goto(`/o/${org.orgId}/page/${id}`)
  const rail = await openRail(page)
  const folder = rail.getByRole('treeitem', { name: folderName, exact: true })
  const nested = rail.getByRole('treeitem', { name: pageName, exact: true })
  await folder.focus()
  await expect(folder).toBeFocused()
  await expect(nested).toBeInViewport()
  await nested.hover()
  await expect(page.locator('[data-tree-tooltip="page"]')).toHaveText(pageName)
  await page.getByTestId('page-title').hover()
  await expect(page.locator('[data-tree-tooltip="page"]')).toHaveCount(0)
  await nested.hover()
  await expect(page.locator('[data-tree-tooltip="page"]')).toHaveText(pageName)
  await page.locator('[data-tree-tooltip="page"]').hover()
  await page.keyboard.press('ArrowLeft')
  await expect(nested).toHaveCount(0)
  await expect(page.locator('[data-tree-tooltip="page"]')).toHaveCount(0)
})


test('pane transitions reverse and respect reduced motion', async ({ page }) => {
  test.skip(isPhone(page), 'desktop navigation')
  const org = await firstOrg(page.request)
  const id = await createPage(page.request, org)
  await page.goto(`/o/${org.orgId}/page/${id}`)
  const rail = page.locator('nav[data-rail]')
  const side = page.getByTestId('page-side')
  await expect(page.getByRole('button', { name: 'Hide navigation' })).toBeVisible()
  await page.keyboard.press('[')
  await expect(rail).toHaveAttribute('inert', '')
  await page.keyboard.press('[')
  await expect(rail).not.toHaveAttribute('inert', '')
  await page.getByRole('button', { name: 'Hide side panel' }).click()
  await expect(side).toHaveAttribute('inert', '')
  await page.getByRole('button', { name: 'Show side panel' }).click()
  await expect(side).not.toHaveAttribute('inert', '')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.keyboard.press(']')
  expect(await side.evaluate((el) => getComputedStyle(el).transitionDuration)).toBe('0s')
  await expect(side).toHaveAttribute('inert', '')
  await page.setViewportSize({ width: 700, height: 800 })
  await page.keyboard.press(']')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})


test('pane geometry animates and reverses on pages and issues', async ({ page, browserName }) => {
  test.skip(isPhone(page), 'desktop and narrow desktop layouts')
  const org = await isolatedOrg(page.request, 'Pane motion')
  const pageId = await createPage(page.request, org)
  const project = await cmd<{ id: string; keyPrefix: string }>(page.request, 'issues.CreateProject', {
    orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Motion',
    keyPrefix: 'M' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join(''),
  })
  await cmd(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Motion issue' })
  // A busy runner can take longer than a 500ms transition between the key
  // press and the sample, so midway() runs the transitions it starts at a
  // hundredth of their speed, setting a measurable intermediate time as each
  // transition starts. This keeps the sample inside the transition even if
  // the runner is descheduled between browser calls.
  await page.addInitScript(() => {
    document.addEventListener('transitionrun', () => {
      const rate = (window as unknown as { motionRate?: number }).motionRate ?? 1
      for (const a of document.getAnimations()) {
        if (a.playbackRate === rate) continue
        a.playbackRate = rate
        if (rate < 1 && a.effect?.getComputedTiming().duration === 500) a.currentTime = 50
      }
    }, true)
  })
  const motion = (rate: number) => page.evaluate((r) => {
    (window as unknown as { motionRate?: number }).motionRate = r
    for (const a of document.getAnimations()) a.playbackRate = r
  }, rate)
  await page.goto(`/o/${org.orgId}/page/${pageId}`)
  const rail = page.locator('nav[data-rail]')
  const size = (selector: string, axis: 'width' | 'height') => page.locator(selector).evaluate((el, dimension) => el.getBoundingClientRect()[dimension], axis)
  // Headless WebKit on Linux paints no frame part-way through a transition,
  // so there the test checks that one runs on the pane (or its grid) instead
  // of measuring it. Its clock has not moved by the second key, so reversing
  // has nothing left to animate: the pane just has to come back.
  const measured = browserName !== 'webkit'
  const running = (selector: string) => page.locator(selector).evaluate((el) =>
    document.getAnimations().some((a) => {
      const target = (a.effect as KeyframeEffect | null)?.target
      return a.playState === 'running' && !!target && (target === el || target.contains(el))
    }))
  const midway = async (key: string, selector: string, axis: 'width' | 'height', from: number) => {
    await motion(0.01)
    await page.keyboard.press(key)
    let value = 0
    if (!measured) await expect.poll(() => running(selector)).toBe(true)
    else {
      await expect.poll(async () => {
        value = await size(selector, axis)
        return value > 0 && value < from
      }).toBe(true)
    }
    return value
  }
  // The reversed transition grows the pane back past where midway() saw it.
  const reverses = (selector: string, axis: 'width' | 'height', middle: number) =>
    expect.poll(() => size(selector, axis)).toBeGreaterThan(middle)
  await expect(page.getByTestId('editor')).toBeVisible()
  const openRail = await size('nav[data-rail]', 'width')
  const midRail = await midway('[', 'nav[data-rail]', 'width', openRail)
  await page.keyboard.press('[')
  await motion(1)
  await reverses('nav[data-rail]', 'width', midRail)
  await expect(rail).not.toHaveAttribute('inert', '')
  await expect.poll(() => size('nav[data-rail]', 'width')).toBe(openRail)
  await rail.locator('button').first().focus()
  await page.keyboard.press('[')
  await expect(page.getByRole('button', { name: 'Show navigation' })).toBeFocused()
  await page.keyboard.press('[')
  await expect.poll(() => size('nav[data-rail]', 'width')).toBe(openRail)

  for (const route of ['page', 'issue']) {
    if (route === 'issue') {
      await page.goto(`/o/${org.orgId}/p/${project.keyPrefix}`)
      await page.getByTestId('issue-row').first().getByRole('link').click()
    }
    const wrap = route === 'page' ? '[data-testid="page-side"]' : '[data-testid="issue-side"]'
    const grid = route === 'page' ? '[data-testid="page-grid"]' : '[data-testid="issue-layout"]'
    await expect.poll(() => running(wrap)).toBe(false)
    const open = await size(wrap, 'width')
    await page.locator(wrap).evaluate((el) => { el.setAttribute('tabindex', '-1'); (el as HTMLElement).focus() })
    const middle = await midway(']', wrap, 'width', open)
    await expect(page.getByRole('button', { name: 'Show side panel' })).toBeFocused()
    await page.keyboard.press(']')
    await motion(1)
    await reverses(wrap, 'width', middle)
    await expect.poll(() => page.locator(wrap).evaluate((el) => getComputedStyle(el).overflow)).toBe('visible')
    await page.setViewportSize({ width: 700, height: 800 })
    await expect.poll(() => running(wrap)).toBe(false)
    const height = await size(wrap, 'height')
    await midway(']', wrap, 'height', height)
    await page.keyboard.press(']')
    await motion(1)
    await expect.poll(() => running(wrap)).toBe(false)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await page.keyboard.press(']')
    expect(await size(wrap, 'height')).toBe(0)
    expect(await page.locator(grid).evaluate((el) => getComputedStyle(el).transitionDuration)).toBe('0s')
    await page.keyboard.press(']')
    await page.emulateMedia({ reducedMotion: 'no-preference' })
    await page.setViewportSize({ width: 1280, height: 720 })
  }
})
