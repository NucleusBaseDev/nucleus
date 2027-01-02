import { activate, chromiumOnly, expect, routedTest, test, type Page } from './test.ts'
import { createFolder, createPage, enterEdit, enterSettings, expandFolders, firstOrg, isPhone, isolatedOrg, openRail, readPage, readTree, row, uniq, type Doc, type Org } from './kb-helpers.ts'

// Story 6 acceptance: KB folders and pages on the server, autosaved, safe
// from overwriting newer content. Every test runs on desktop and
// phone-touch; drag and the tree's keyboard model are desktop-only (the
// phone route is "Move to…").

const text = (d: Doc) => JSON.stringify(d)
const pageIdOf = (page: Page) => new URL(page.url()).pathname.split('/').pop()!

async function openPage(page: Page, org: Org, pageId: string) {
  await page.goto(`/o/${org.orgId}/page/${pageId}`)
  await expect(page.getByTestId('editor')).toBeVisible()
}

async function openForEditing(page: Page, org: Org, pageId: string) {
  await openPage(page, org, pageId)
  await enterEdit(page)
}

async function rowMenu(page: Page, name: string, item: string) {
  await activate(row(page, name).getByRole('button', { name: `More actions for ${name}` }))
  await activate(page.getByRole('menuitem', { name: item }))
}

test.describe('KB folders and pages', () => {
  test('a folder and a page created in the rail, typed into and reloaded, are unchanged', { tag: '@key-flow' }, async ({ page }) => {
    const org = await firstOrg(page.request)
    await page.goto(`/o/${org.orgId}`)
    let rail = await openRail(page)

    await activate(rail.getByRole('button', { name: 'New in Knowledge' }))
    await activate(page.getByRole('menuitem', { name: 'New folder' }))
    const rename = page.getByRole('textbox', { name: /^Rename New folder/ })
    await expect(rename).toBeFocused()
    const folder = uniq('Folder')
    await rename.fill(folder)
    await rename.press('Enter')
    await expect(row(page, folder)).toBeVisible()

    await rowMenu(page, folder, 'New page')
    const title = page.getByRole('textbox', { name: 'Page name' })
    await expect(title).toBeFocused()
    await expect(title).toHaveValue('Untitled')
    const name = uniq('Spec')
    await title.fill(name)
    await title.press('Enter')
    await expect(page.getByTestId('editor')).toBeFocused()
    await page.keyboard.type('Hello from the knowledge base')
    await expect(page.getByTestId('save-status')).toHaveText(/^Saved · /, { timeout: 10_000 })

    const pageId = pageIdOf(page)
    await expect.poll(async () => text((await readPage(page.request, org, pageId)).content)).toContain('Hello from the knowledge base')
    const stored = await readPage(page.request, org, pageId)
    expect(stored.name).toBe(name)

    await page.reload()
    await expect(page.getByTestId('editor')).toContainText('Hello from the knowledge base')
    // A reload opens read-only.
    await expect(page.getByTestId('page-title')).toHaveText(name)
    await expect(title).toHaveCount(0)
    await expect(page.getByTestId('kb-path')).toHaveText(isPhone(page) ? folder : `${org.name} / ${folder}`)
    rail = await openRail(page)
    await expandFolders(page, folder)
    // A phone's menu opens from Today, not from the page.
    if (!isPhone(page)) {
      await expect(row(page, folder)).toHaveAttribute('aria-current', 'location')
      await expect(row(page, folder)).toHaveAttribute('aria-expanded', 'true')
      await expect(row(page, name)).toHaveAttribute('aria-current', 'page')
    }
    await expect(row(page, name)).toHaveAttribute('aria-level', '2')
  })

  test('renaming to a sibling’s name in any case is refused and the name reverts', async ({ page }) => {
    const org = await firstOrg(page.request)
    const names = uniq('Names')
    const folder = await createFolder(page.request, org, names)
    const a = uniq('Alpha')
    const b = uniq('Beta')
    const pa = await createPage(page.request, org, { folderId: folder, name: a })
    await createPage(page.request, org, { folderId: folder, name: b })
    await openForEditing(page, org, pa)

    const title = page.getByRole('textbox', { name: 'Page name' })
    await title.fill(b.toUpperCase())
    await title.press('Enter')
    await expect(page.getByTestId('title-error')).toHaveText('That name is already used here.')
    await expect(title).toHaveValue(a)
    expect((await readPage(page.request, org, pa)).name).toBe(a)

    // Inline rename in the tree: the same refusal, shown under the row.
    await openRail(page)
    await expandFolders(page, names)
    await rowMenu(page, b, 'Rename')
    const input = page.getByRole('textbox', { name: `Rename ${b}` })
    await expect(input).toBeFocused()
    await input.fill(a.toLowerCase())
    await input.press('Enter')
    await expect(row(page, b).getByTestId('tree-error')).toHaveText('That name is already used here.')
    await expect(row(page, b)).toBeVisible()
  })

  test('"Move to…" moves a folder and its pages', async ({ page }) => {
    const org = await firstOrg(page.request)
    const from = uniq('Mover')
    const to = uniq('Target')
    const f = await createFolder(page.request, org, from)
    const t = await createFolder(page.request, org, to)
    const inside = uniq('Inside')
    const p = await createPage(page.request, org, { folderId: f, name: inside })
    await openPage(page, org, p)
    await openRail(page)

    await rowMenu(page, from, 'Move to…')
    const dialog = page.getByRole('dialog', { name: `Move “${from}” to…` })
    await expect(dialog).toBeVisible()
    // A folder is never offered itself.
    await expect(dialog.getByRole('button', { name: from, exact: true })).toHaveCount(0)
    await activate(dialog.getByRole('button', { name: to, exact: true }))
    await expect(dialog).toHaveCount(0)

    await expandFolders(page, to)
    await expect(row(page, from)).toHaveAttribute('aria-level', '2')
    if (!isPhone(page)) await expect(page.getByTestId('kb-path')).toHaveText(`${org.name} / ${to} / ${from}`)
    await expect.poll(async () => (await readTree(page.request, org)).folders.find((x) => x.id === f)?.parentId).toBe(t)
    await expect(page.getByTestId('announcer')).toHaveText(`${from} moved to ${to}`)
  })

  test('an open "⋯" menu stays put when a new folder moves its row (FEN-198)', async ({ page }) => {
    const org = await isolatedOrg(page.request, 'Steady menu')
    const name = uniq('Mover')
    await createFolder(page.request, org, name)
    await page.goto(`/o/${org.orgId}`)
    await openRail(page)
    const target = page.locator('[data-tree-row]', { hasText: name })
    await activate(row(page, name).getByRole('button', { name: `More actions for ${name}` }))
    const item = page.getByRole('menuitem', { name: 'Move to…' })
    // Measured once the menu has finished opening.
    let before = ''
    await expect.poll(async () => {
      const last = before
      before = JSON.stringify(await item.boundingBox())
      return before === last
    }).toBe(true)
    const rowTop = (await target.boundingBox())!.y
    // Sorts above the row, so the row moves down under the open menu.
    await createFolder(page.request, org, uniq('Above'))
    await expect.poll(async () => (await target.boundingBox())!.y).toBeGreaterThan(rowTop)
    // The menu would follow within a frame or two.
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => requestAnimationFrame(r)))))
    expect(JSON.stringify(await item.boundingBox())).toBe(before)
    await activate(item)
    await expect(page.getByRole('dialog', { name: `Move “${name}” to…` })).toBeVisible()
  })

  test('dragging shows a drop line and moves the page; a folder dragged into its own child stays put', async ({ page }) => {
    test.skip(isPhone(page), 'drag is mouse-only; the phone uses Move to…')
    // Room in the rail for the source, the page and the target at once: the
    // Knowledge section sits below the nav items under its own rule (FEN-163).
    await page.setViewportSize({ width: page.viewportSize()!.width, height: 900 })
    const org = await isolatedOrg(page.request, 'Drag tree')
    const outer = uniq('DragOuter')
    // One tag for the source and the target, so they sort side by side
    // however many folders earlier runs left (FEN-73).
    const tag = uniq('Drag')
    const target = `${tag} 2 target`
    const child = uniq('DragChild')
    const outerId = await createFolder(page.request, org, outer)
    const targetId = await createFolder(page.request, org, target)
    await createFolder(page.request, org, child, outerId)
    // The page starts in the folder sorted just before the target, so both are on screen.
    const src = await createFolder(page.request, org, `${tag} 1 source`)
    const moved = uniq('Dragged')
    const pid = await createPage(page.request, org, { name: moved, folderId: src })
    await openPage(page, org, pid)

    const drag = async (from: string, to: string, line = true) => {
      const a = (await row(page, from).boundingBox())!
      const b = (await row(page, to).boundingBox())!
      await page.mouse.move(a.x + 40, a.y + a.height / 2)
      await page.mouse.down()
      await page.mouse.move(b.x + 40, b.y + b.height / 2, { steps: 8 })
      await expect(page.getByTestId('drop-line')).toHaveCount(line ? 1 : 0)
      await page.mouse.up()
      await expect(page.getByTestId('drop-line')).toHaveCount(0)
    }

    await row(page, moved).evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await expect(row(page, moved)).toBeInViewport({ ratio: 1 })
    await expect(row(page, target)).toBeInViewport({ ratio: 1 })
    await drag(moved, target)
    await expect.poll(async () => (await readTree(page.request, org)).pages.find((x) => x.id === pid)?.folderId).toBe(targetId)
    await expect(page.getByTestId('kb-path')).toHaveText(`${org.name} / ${target}`)

    // Into its own child: refused in place (no drop line, nothing sent), tree unchanged.
    await activate(row(page, outer))
    await expect(row(page, child)).toBeVisible()
    // Away from the tree's edges, where a drag scrolls it under the pointer.
    await row(page, outer).evaluate((el) => el.scrollIntoView({ block: 'center' }))
    const moves: string[] = []
    page.on('request', (r) => r.url().endsWith('/kb.MoveFolder') && moves.push(r.url()))
    await drag(outer, child, false)
    await expect(row(page, outer)).toHaveAttribute('aria-level', '1')
    expect(moves).toEqual([])
    expect((await readTree(page.request, org)).folders.find((x) => x.id === outerId)?.parentId).toBe(org.homeId)
  })

  test('the tree is one tab stop with arrow keys, Enter, Home/End and type-ahead', async ({ page }) => {
    test.skip(isPhone(page), 'keyboard model checked on desktop')
    const org = await isolatedOrg(page.request, 'Tree keys')
    const tag = Math.random().toString(36).slice(2, 7)
    const k1 = `kq${tag} folder`
    const k2 = `kz${tag} other`
    const f1 = await createFolder(page.request, org, k1)
    await createFolder(page.request, org, k2)
    const leaf = `kq${tag} leaf`
    await createPage(page.request, org, { folderId: f1, name: leaf })
    const start = await createPage(page.request, org, { name: uniq('Start') })
    await openPage(page, org, start)

    // One tab stop: only one row is tabbable.
    await expect(page.locator('[role="treeitem"][tabindex="0"]')).toHaveCount(1)
    await row(page, k1).focus()
    await page.keyboard.press('ArrowRight')
    await expect(row(page, k1)).toHaveAttribute('aria-expanded', 'true')
    await page.keyboard.press('ArrowRight')
    await expect(row(page, leaf)).toBeFocused()
    await page.keyboard.press('ArrowLeft')
    await expect(row(page, k1)).toBeFocused()
    await page.keyboard.press('ArrowLeft')
    await expect(row(page, k1)).toHaveAttribute('aria-expanded', 'false')
    await expect(row(page, leaf)).toHaveCount(0)

    await page.keyboard.press('End')
    await expect(page.locator('[role="treeitem"]').last()).toBeFocused()
    await page.keyboard.press('Home')
    await expect(page.locator('[role="treeitem"]').first()).toBeFocused()

    // Keep the 700ms type-ahead window independent of browser protocol latency.
    await page.clock.setFixedTime(new Date())
    await page.keyboard.type(`kz${tag}`)
    await expect(row(page, k2)).toBeFocused()
    await page.keyboard.press('ArrowUp')
    await expect(row(page, k2)).not.toBeFocused()
    await row(page, k1).focus()
    await page.keyboard.press('Enter')
    await expect(row(page, k1)).toHaveAttribute('aria-expanded', 'true')
    await page.keyboard.press('ArrowDown')
    await expect(row(page, leaf)).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page.getByTestId('page-title')).toHaveText(leaf)

    // F2 renames inline; Esc cancels.
    await row(page, leaf).focus()
    await page.keyboard.press('F2')
    await expect(page.getByRole('textbox', { name: `Rename ${leaf}` })).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(row(page, leaf)).toBeFocused()
    // Shift+F10 opens the "⋯" menu.
    await page.keyboard.press('Shift+F10')
    await expect(page.getByRole('menuitem', { name: 'Move to…' })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(row(page, leaf)).toBeFocused()
  })

  test('edits survive a reload right after typing', { tag: '@key-flow' }, async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    await openForEditing(page, org, pid)
    await page.keyboard.type('typed then reloaded at once')
    // Within the 600 ms autosave delay: pagehide flushes, the outbox replays.
    await page.reload()
    await expect(page.getByTestId('editor')).toBeVisible()
    await expect.poll(async () => text((await readPage(page.request, org, pid)).content), { timeout: 10_000 }).toContain('typed then reloaded at once')
    await page.reload()
    await expect(page.getByTestId('editor')).toContainText('typed then reloaded at once')
  })

  routedTest('app close protection keeps an outstanding edit after leaving its editor', async ({ page }) => {
    const org = await firstOrg(page.request)
    const first = await createPage(page.request, org, { name: uniq('Pending') })
    const destination = uniq('Destination')
    await createPage(page.request, org, { name: destination })
    await openForEditing(page, org, first)
    let observed!: () => void
    const requested = new Promise<void>((resolve) => { observed = resolve })
    await page.route('**/api/v1/cmd/kb.UpdatePageContent', async (route) => { observed(); await route.abort() })
    await page.keyboard.insertText('outstanding after navigation')
    await requested
    await openRail(page)
    await activate(row(page, destination))
    await expect(page.getByTestId('page-title')).toHaveText(destination)
    const backups = await page.evaluate(() => {
      for (const key of Object.keys(localStorage)) if (key.startsWith('nucleus:close-backup:')) localStorage.removeItem(key)
      window.dispatchEvent(new Event('pagehide'))
      return Object.keys(localStorage).filter((key) => key.startsWith('nucleus:close-backup:')).map((key) => localStorage.getItem(key))
    })
    expect(JSON.stringify(backups)).toContain('outstanding after navigation')
  })

  routedTest('app warns on close when backup fails after leaving the editor', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    await page.addInitScript(() => {
      const original = Storage.prototype.setItem
      Storage.prototype.setItem = function (key, value) {
        if (key.startsWith('nucleus:close-backup:')) throw new DOMException('Storage full', 'QuotaExceededError')
        return original.call(this, key, value)
      }
    })
    await openForEditing(page, org, pid)
    let observed!: () => void
    const requested = new Promise<void>((resolve) => { observed = resolve })
    await page.route('**/api/v1/cmd/kb.UpdatePageContent', async (route) => { observed(); await route.abort() })
    await page.keyboard.insertText('unsaved after leaving the editor')
    await requested
    await enterSettings(page, 'Access tokens')
    await expect(page).toHaveURL(/\/settings\/tokens/)
    await expect(page.getByTestId('editor')).toHaveCount(0)
    chromiumOnly(page, 'a synthetic beforeunload is cancelable only in Chromium')
    const prevented = await page.evaluate(() => {
      const event = new Event('beforeunload', { cancelable: true })
      window.dispatchEvent(event)
      return event.defaultPrevented
    })
    expect(prevented).toBe(true)
  })

  routedTest('a large pending edit survives closing and reopening its tab', async ({ page, context }) => {
    const org = await firstOrg(page.request)
    // The serialized update exceeds the 60,000-byte keepalive cutoff.
    const largeText = 'large document content '.repeat(3_000)
    expect(new TextEncoder().encode(largeText).byteLength).toBeGreaterThan(60_000)
    const pid = await createPage(page.request, org, {
      doc: { schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: largeText }] }] },
    })
    const editing = await context.newPage()
    await openForEditing(editing, org, pid)
    // Only the closing tab is offline for this command. The reopened tab
    // must recover the edit; a successful send from the closing tab cannot
    // make this test pass by accident.
    await editing.route('**/api/v1/cmd/kb.UpdatePageContent', (route) => route.abort())
    await editing.keyboard.press('ControlOrMeta+End')
    const marker = 'pending edit before tab close'
    await editing.keyboard.insertText(marker)

    // Close immediately after the edit, without waiting for autosave. Reopening
    // also exercises recovery if the update has to be replayed from the outbox.
    const closed = editing.waitForEvent('close')
    await editing.close({ runBeforeUnload: true })
    await closed
    await openPage(page, org, pid)
    await expect.poll(async () => text((await readPage(page.request, org, pid)).content), { timeout: 20_000 }).toContain(marker)
    await page.reload()
    await expect(page.getByTestId('editor')).toContainText(marker)
  })

  routedTest('a close warning is shown when a backup fails', async ({ page, context, browserName }) => {
    // The page asks for the warning there too, but headless WebKit drops some
    // close dialogs under load; Chromium and Firefox check the same code.
    test.skip(browserName === 'webkit', 'headless WebKit does not reliably show close dialogs')
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    const editing = await context.newPage()
    await editing.addInitScript(() => {
      const original = Storage.prototype.setItem
      Storage.prototype.setItem = function (key, value) {
        if (key.startsWith('nucleus:close-backup:')) throw new DOMException('Storage full', 'QuotaExceededError')
        return original.call(this, key, value)
      }
    })
    await openForEditing(editing, org, pid)
    let release = () => {}
    const gate = new Promise<void>((resolve) => { release = resolve })
    await editing.route('**/api/v1/cmd/kb.UpdatePageContent', async (route) => {
      await gate
      await route.continue()
    })
    await editing.keyboard.insertText('edit with full storage')
    try {
      const warning = editing.waitForEvent('dialog')
      const close = editing.close({ runBeforeUnload: true })
      const dialog = await warning
      expect(dialog.type()).toBe('beforeunload')
      await dialog.dismiss()
      await close
    } finally {
      release()
    }
    await expect.poll(async () => text((await readPage(page.request, org, pid)).content), { timeout: 20_000 }).toContain('edit with full storage')
    await editing.close()
  })

  routedTest('an unsent save waits in the outbox across a reload and goes out once the server is reachable', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    chromiumOnly(page, 'route abort of keepalive requests')
    await openForEditing(page, org, pid)
    // Content writes fail (as if the network dropped them), keepalive included.
    await page.route('**/api/v1/cmd/kb.UpdatePageContent', (r) => r.abort())
    await page.getByTestId('editor').click()
    await page.keyboard.type('kept in the outbox')
    await expect(page.getByTestId('save-status')).toHaveText('Offline — will retry', { timeout: 10_000 })
    await page.reload()
    await expect(page.getByTestId('editor')).toContainText('kept in the outbox')
    expect(text((await readPage(page.request, org, pid)).content)).not.toContain('kept in the outbox')
    await page.unroute('**/api/v1/cmd/kb.UpdatePageContent')
    await expect.poll(async () => text((await readPage(page.request, org, pid)).content), { timeout: 20_000 }).toContain('kept in the outbox')
  })

  routedTest('a tab neither sends nor deletes another open tab’s queued commands', async ({ page, context }) => {
    test.skip(isPhone(page), 'one browser context check is enough')
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    await openForEditing(page, org, pid)
    await page.route('**/api/v1/cmd/kb.UpdatePageContent', (r) => r.abort())
    await page.getByTestId('editor').click()
    await page.keyboard.type('owned by the first tab')
    await expect(page.getByTestId('save-status')).toHaveText('Offline — will retry', { timeout: 10_000 })

    const other = await context.newPage()
    const sentByOther: string[] = []
    other.on('request', (r) => r.url().endsWith('/kb.UpdatePageContent') && sentByOther.push(r.url()))
    await openPage(other, org, (await createPage(page.request, org)))
    await other.waitForTimeout(1500)
    expect(sentByOther).toEqual([])
    const stored = await other.evaluate(
      () =>
        new Promise<number>((resolve) => {
          const req = indexedDB.open('nucleus')
          req.onsuccess = () => {
            const all = req.result.transaction('outbox').objectStore('outbox').getAll()
            all.onsuccess = () => resolve((all.result as { name: string }[]).filter((e) => e.name === 'kb.UpdatePageContent').length)
          }
        }),
    )
    expect(stored).toBe(1)

    await page.unroute('**/api/v1/cmd/kb.UpdatePageContent')
    await expect.poll(async () => text((await readPage(page.request, org, pid)).content), { timeout: 20_000 }).toContain('owned by the first tab')
    expect(sentByOther).toEqual([])
    await other.close()
  })

  test('a second tab’s save gets the stale notice and overwrites nothing', async ({ page, context }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: { schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: 'shared' }] }] } })
    await openForEditing(page, org, pid)
    const other = await context.newPage()
    await openForEditing(other, org, pid)

    await page.getByTestId('editor').click()
    await page.keyboard.press('ControlOrMeta+End')
    await page.keyboard.type(' from the first tab')
    await expect.poll(async () => text((await readPage(page.request, org, pid)).content)).toContain('from the first tab')
    await expect(page.getByTestId('save-status')).toHaveAttribute('data-state', 'saved')

    await other.getByTestId('editor').click()
    await other.keyboard.press('ControlOrMeta+End')
    await other.keyboard.type(' from the second tab')
    const notice = other.getByTestId('stale-notice')
    await expect(notice).toBeVisible({ timeout: 10_000 })
    await expect(notice.getByRole('button', { name: 'Copy my text' })).toBeVisible()
    await expect(other.getByTestId('save-status')).toHaveText('Not saved')
    // Autosave is paused: more typing writes nothing.
    await other.keyboard.type(' and more')
    await other.waitForTimeout(1000)
    const stored = text((await readPage(page.request, org, pid)).content)
    expect(stored).toContain('from the first tab')
    expect(stored).not.toContain('from the second tab')

    await expect.poll(() => other.evaluate(() => Object.entries(localStorage).filter(([key]) => key.startsWith('nucleus:close-backup:')).map(([, value]) => value).join(''))).toContain('and more')
    other.once('dialog', (dialog) => void dialog.accept())
    await activate(notice.getByRole('button', { name: 'Reload' }))
    await expect(notice).toHaveCount(0)
    await expect(other.getByTestId('editor')).toContainText('from the first tab')
    await expect(other.getByTestId('editor')).not.toContainText('from the second tab')
    // Saving works again from the reloaded tree, once its saved base is confirmed.
    await expect(other.getByTestId('save-status')).toHaveAttribute('data-state', 'saved')
    await other.getByTestId('editor').click()
    await other.keyboard.press('ControlOrMeta+End')
    await other.keyboard.type(' after reload')
    await expect.poll(async () => text((await readPage(page.request, org, pid)).content)).toContain('after reload')
    await other.close()
  })

  test('offline saves say so and go through once back online', async ({ page, context }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    await openForEditing(page, org, pid)
    await context.setOffline(true)
    await page.keyboard.type('written while offline')
    await expect(page.getByTestId('save-status')).toHaveText('Offline — will retry', { timeout: 10_000 })
    await context.setOffline(false)
    await expect(page.getByTestId('save-status')).toHaveText(/^Saved · /, { timeout: 15_000 })
    expect(text((await readPage(page.request, org, pid)).content)).toContain('written while offline')
  })

  test('/editor redirects into the organization', async ({ page }) => {
    const org = await firstOrg(page.request)
    await page.goto('/editor')
    await expect(page).toHaveURL(new RegExp(`/o/${org.orgId}`))
  })
})
