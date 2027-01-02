import { activate, expect, routedTest, test, type Page } from './test.ts'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, enterEdit, firstOrg, isPhone, itemAction, readPage, uniq, withIds, type Doc, type Org } from './kb-helpers.ts'

// Story 9 acceptance: ⌘S saves a version (announced), an unchanged ⌘S says
// so, the History panel lists, previews and restores versions of a page and
// of an issue, and a second tab's stale save keeps its edits as a version
// it can preview and restore after Reload. Desktop and phone-touch.

const para = (t: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: t }] }] })

function text(doc: Doc): string {
  const walk = (nodes: Doc['content'] | undefined): string => (nodes ?? []).map((n) => (n.text ?? '') + walk(n.content)).join(' ')
  return walk(doc.content)
}

async function openPage(page: Page, org: Org, pageId: string) {
  await page.goto(`/o/${org.orgId}/page/${pageId}`)
  await expect(page.getByTestId('editor')).toBeVisible()
}

/** ⌘S on desktop; the "⌘S Save version" control on the phone (no keyboard shortcut there). */
async function saveVersion(page: Page) {
  if (isPhone(page)) await activate(await itemAction(page, 'save-version'))
  else await page.keyboard.press('ControlOrMeta+s')
}

/** Shows the previewed version itself (it opens on the diff). */
async function showPreview(page: Page) {
  await activate(page.getByRole('radio', { name: 'Preview' }))
}

async function compareWith(page: Page, version: string) {
  await activate(page.getByRole('button', { name: /^Compare with/ }))
  await page.getByRole('menuitemradio', { name: version, exact: true }).click()
}

async function setContent(page: Page, org: Org, pageId: string, doc: Doc) {
  const cur = await readPage(page.request, org, pageId)
  await cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId, baseContentRevision: cur.contentRevision, content: withIds(doc) })
}

test.describe('basic versions', () => {
  routedTest('a live change holds the open page and Retry keeps the draft before Reload', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: para('held copy') })
    await openPage(page, org, pid)
    await enterEdit(page)
    await setContent(page, org, pid, para('newer copy'))
    const notice = page.getByTestId('stale-notice')
    await expect(notice).toContainText('This page changed.')
    await expect(page.getByTestId('editor')).toContainText('held copy')
    await page.route('**/api/v1/cmd/history.KeepAsVersion', (route) =>
      route.fulfill({ status: 400, json: { code: 'validation', message: 'Try again' } }))
    await page.getByTestId('editor').click()
    await page.keyboard.press('ControlOrMeta+End')
    await page.keyboard.type(' my draft')
    await activate(notice.getByRole('button', { name: 'Reload' }))
    await expect(notice.getByRole('button', { name: 'Retry' })).toBeVisible()
    await expect(page.getByTestId('editor')).toContainText('my draft')
    await page.unroute('**/api/v1/cmd/history.KeepAsVersion')
    await activate(notice.getByRole('button', { name: 'Retry' }))
    await expect(page.getByTestId('kept-notice')).toContainText('Your edits were kept as version')
    await expect(page.getByTestId('editor')).toContainText('newer copy')
    expect(text((await readPage(page.request, org, pid)).content)).toBe('newer copy')
  })

  test('an open history refreshes external versions without changing the selection', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: para('first') })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await openPage(page, org, pid)
    await activate(await itemAction(page, 'history-toggle'))
    const rows = page.getByTestId('history-row')
    await expect(rows).toHaveCount(1)
    await activate(rows.first())
    await expect(rows.first()).toHaveAttribute('aria-pressed', 'true')
    await setContent(page, org, pid, para('second'))
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await expect(rows).toHaveCount(2, { timeout: 20_000 })
    await expect(rows.last()).toContainText('v1')
    await expect(rows.last()).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByTestId('version-preview')).toBeVisible()
  })

  test('⌘S saves a version and announces it; again without edits says nothing changed', async ({ page }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org)
    await openPage(page, org, pid)
    await enterEdit(page)
    await page.keyboard.type('worth keeping')
    await saveVersion(page)
    await expect(page.getByTestId('save-status')).toHaveText('Version 1 saved')
    await expect(page.getByTestId('announcer')).toHaveText('Version 1 saved')
    // The tree saved is the one typed (⌘S waits for the autosave).
    expect(text((await readPage(page.request, org, pid)).content)).toContain('worth keeping')

    await saveVersion(page)
    await expect(page.getByTestId('save-status')).toHaveText('No changes since version 1')
    await expect(page.getByTestId('announcer')).toHaveText('No changes since version 1')
    // Then the status returns to the quiet autosave line.
    await expect(page.getByTestId('save-status')).toHaveText(/^Saved · /, { timeout: 10_000 })

    await activate(await itemAction(page, 'history-toggle'))
    await expect(page.getByTestId('history-row')).toHaveCount(1)
    await expect(page.getByTestId('history-row').first()).toContainText('v1')
  })

  test('a page’s history: empty state, preview, restore (folder kept), and undo by restoring the previous version', async ({ page }) => {
    const org = await firstOrg(page.request)
    const name = uniq('Spec')
    const pid = await createPage(page.request, org, { name, doc: para('first draft') })
    await openPage(page, org, pid)
    await activate(await itemAction(page, 'history-toggle'))
    await expect(page.getByTestId('history-empty')).toHaveText('No saved versions yet. ⌘S saves one.')

    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await setContent(page, org, pid, para('second draft'))
    await cmd(page.request, 'kb.RenamePage', { orgId: org.orgId, pageId: pid, name: name + ' renamed' })

    await openPage(page, org, pid)
    await activate(await itemAction(page, 'history-toggle'))
    const rows = page.getByTestId('history-row')
    await expect(rows).toHaveCount(1)
    await activate(rows.first())
    const preview = page.getByTestId('version-preview')
    await expect(preview).toBeVisible()
    // It opens on the diff, which takes the place of the preview and of the page.
    await expect(page.getByTestId('editor')).toBeHidden()
    await expect(preview.getByTestId('editor-readonly')).toHaveCount(0)
    await expect(preview.getByRole('region', { name: 'Version differences' }).locator('del').filter({ hasText: 'first' })).toBeVisible()
    await expect(preview.getByRole('region', { name: 'Version differences' }).locator('ins').filter({ hasText: 'second' })).toBeVisible()
    await showPreview(page)
    await expect(preview.getByTestId('editor-readonly')).toContainText('first draft')
    await expect(preview.getByTestId('preview-title')).toHaveText(name)
    await expect(preview.getByRole('region', { name: 'Version differences' })).toHaveCount(0)

    await activate(page.getByTestId('history-restore'))
    await expect(page.getByTestId('restore-note')).toContainText('Restored version 1.')
    await expect(page.getByTestId('editor')).toContainText('first draft')
    await expect(page.getByTestId('page-title')).toHaveText(name)
    const after = await readPage(page.request, org, pid)
    expect(text(after.content)).toContain('first draft')
    expect(after.name).toBe(name)
    expect(after.folderId).toBe(org.homeId)

    // v1 save, v2 the state before the restore, v3 the restore.
    await expect(rows).toHaveCount(3)
    await expect(rows.first()).toContainText('v3')
    await rows.nth(1).click()
    await showPreview(page)
    await expect(page.getByTestId('version-preview').getByTestId('editor-readonly')).toContainText('second draft')
    await activate(page.getByRole('radio', { name: 'Diff' }))
    // Version 1 is the older of the pair, so it is the removed side.
    await compareWith(page, 'Version 1')
    await expect(page.getByRole('region', { name: 'Version differences' }).locator('del').filter({ hasText: 'first' })).toBeVisible()
    await expect(page.getByRole('region', { name: 'Version differences' }).locator('ins').filter({ hasText: 'second' })).toBeVisible()
    await rows.nth(2).click()
    await expect(page.getByRole('button', { name: /^Compare with/ })).toHaveAccessibleName('Compare with: Current')
    await expect(page.getByRole('region', { name: 'Version differences' })).toContainText('No differences.')
    await rows.nth(1).click()
    await activate(page.getByTestId('history-restore'))
    await expect(page.getByTestId('editor')).toContainText('second draft')
    expect(text((await readPage(page.request, org, pid)).content)).toContain('second draft')
  })

  test('a restore that cannot put the name back keeps the current one and says so', async ({ page }) => {
    const org = await firstOrg(page.request)
    const name = uniq('Taken')
    const pid = await createPage(page.request, org, { name, doc: para('v1 text') })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
    await cmd(page.request, 'kb.RenamePage', { orgId: org.orgId, pageId: pid, name: name + ' 2' })
    await setContent(page, org, pid, para('v2 text'))
    await createPage(page.request, org, { name })
    await openPage(page, org, pid)
    await activate(await itemAction(page, 'history-toggle'))
    await activate(page.getByTestId('history-row').last())
    await activate(page.getByTestId('history-restore'))
    await expect(page.getByTestId('restore-note')).toContainText('the current name was kept')
    await expect(page.getByTestId('editor')).toContainText('v1 text')
    await expect(page.getByTestId('page-title')).toHaveText(name + ' 2')
  })

  test('an issue’s history: preview and restore of description, title and status', async ({ page }) => {
    const org = await firstOrg(page.request)
    const keyPrefix = 'H' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')
    const p = await cmd<{ id: string; statuses: { id: string; name: string }[] }>(page.request, 'issues.CreateProject', {
      orgId: org.orgId,
      projectId: uuidv7(),
      workspaceId: org.wsId,
      name: 'Versions',
      keyPrefix,
    })
    const issue = await cmd<{ id: string; key: string; statusId: string; contentRevision: number }>(page.request, 'issues.CreateIssue', {
      orgId: org.orgId,
      issueId: uuidv7(),
      projectId: p.id,
      title: 'Original title',
      description: withIds(para('original description')),
    })
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'issue', itemId: issue.id })
    await cmd(page.request, 'issues.SetTitle', { orgId: org.orgId, issueId: issue.id, title: 'Changed title' })
    const other = p.statuses.find((s) => s.id !== issue.statusId)!
    await cmd(page.request, 'issues.SetStatus', { orgId: org.orgId, issueId: issue.id, statusId: other.id })
    await cmd(page.request, 'issues.UpdateDescription', {
      orgId: org.orgId,
      issueId: issue.id,
      baseContentRevision: issue.contentRevision,
      content: withIds(para('changed description')),
    })

    await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
    await expect(page.getByTestId('issue-view')).toBeVisible()
    await expect(page.getByTestId('issue-title')).toHaveText('Changed title')
    if (!isPhone(page)) {
      await enterEdit(page)
      await page.getByRole('textbox', { name: 'Issue title' }).focus()
      await page.getByRole('button', { name: 'Hide side panel' }).click()
      await page.getByRole('button', { name: 'Show side panel' }).click()
      await page.keyboard.press('Escape')
    }
    await activate(await itemAction(page, 'history-toggle'))
    const rows = page.getByTestId('history-row')
    await expect(rows).toHaveCount(1)
    await activate(rows.first())
    await expect(page.getByTestId('editor-diff').locator('del').filter({ hasText: 'original' })).toBeVisible()
    await expect(page.getByTestId('editor-diff').locator('ins').filter({ hasText: 'changed' })).toBeVisible()
    // The comparison carries the title; the live one is not shown beside it.
    await expect(page.getByTestId('issue-title')).toBeHidden()
    await expect(page.getByTestId('diff-title').locator('del')).toHaveText('Original')
    await expect(page.getByTestId('diff-title').locator('ins')).toHaveText('Changed')
    await showPreview(page)
    await expect(page.getByTestId('version-preview').getByTestId('editor-readonly')).toContainText('original description')
    await expect(page.getByTestId('preview-title')).toHaveText('Original title')
    await activate(page.getByTestId('history-restore'))
    await expect(page.getByTestId('restore-note')).toContainText('Restored version 1.')
    await expect(page.getByTestId('issue-title')).toHaveText('Original title')
    await expect(page.getByTestId('editor')).toContainText('original description')
    const res = await (await page.request.get(`/api/v1/o/${org.orgId}/issue/${issue.key}`)).json()
    expect(res.issue.statusId).toBe(issue.statusId)
    expect(res.issue.title).toBe('Original title')
    await expect(rows).toHaveCount(3)
  })

  test('two tabs: the second tab’s rejected edits are kept as a version it can preview and restore after Reload', async ({ page, context }) => {
    const org = await firstOrg(page.request)
    const pid = await createPage(page.request, org, { doc: para('shared') })
    await openPage(page, org, pid)
    const other = await context.newPage()
    // Exercise a stale server write without a notice arriving first.
    await other.addInitScript(() => Object.defineProperty(globalThis, 'EventSource', { value: undefined }))
    await openPage(other, org, pid)
    await enterEdit(page)
    await enterEdit(other)

    await page.getByTestId('editor').click()
    await page.keyboard.press('ControlOrMeta+End')
    await page.keyboard.type(' from the first tab')
    await expect.poll(async () => text((await readPage(page.request, org, pid)).content)).toContain('from the first tab')

    await other.getByTestId('editor').click()
    await other.keyboard.press('ControlOrMeta+End')
    await other.keyboard.type(' from the second tab')
    const notice = other.getByTestId('stale-notice')
    await expect(notice).toBeVisible({ timeout: 10_000 })
    await expect(notice).toContainText('This page changed. root saved a newer version.')
    await expect(notice.getByRole('button', { name: 'Copy my text' })).toBeVisible()

    await activate(notice.getByRole('button', { name: 'Reload' }))
    const kept = other.getByTestId('kept-notice')
    await expect(kept).toHaveText(/Your edits were kept as version 1\./)
    await expect(other.getByTestId('editor')).not.toContainText('from the second tab')
    // The persisted conflict is gone once the kept version is acknowledged: a reload shows no notice.
    await other.reload()
    await expect(other.getByTestId('editor')).toBeVisible()
    await expect(other.getByTestId('stale-notice')).toHaveCount(0)

    await activate(await itemAction(other, 'history-toggle'))
    const rows = other.getByTestId('history-row')
    await expect(rows).toHaveCount(1)
    await expect(rows.first()).toContainText('Kept unsaved edits')
    await activate(rows.first())
    await showPreview(other)
    await expect(other.getByTestId('version-preview').getByTestId('editor-readonly')).toContainText('from the second tab')
    await activate(other.getByTestId('history-restore'))
    await expect(other.getByTestId('editor')).toContainText('from the second tab')
    await expect.poll(async () => text((await readPage(page.request, org, pid)).content)).toContain('from the second tab')
    await other.close()
  })
})

// FEN-284: the list is below the text, so the preview opened where nobody saw it.
for (const kind of ['page', 'issue'] as const) {
  test(`phone: a version chosen in the list of ${kind === 'page' ? 'a page' : 'an issue'} is in view, and the list is one tap away`, async ({ page }) => {
    test.skip(!isPhone(page), 'beside the text, both are in view')
    const org = await firstOrg(page.request)
    const long: Doc = { schemaVersion: 1, content: Array.from({ length: 40 }, (_, i) => para(`Line ${i} of the text`).content[0]) }
    let id: string
    let url: string
    if (kind === 'page') {
      id = await createPage(page.request, org, { doc: long })
      url = `/o/${org.orgId}/page/${id}`
    } else {
      const keyPrefix = 'H' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')
      const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Phone versions', keyPrefix })
      const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Read a version', description: withIds(long) })
      id = issue.id
      url = `/o/${org.orgId}/issue/${issue.key}`
    }
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: kind, itemId: id })
    await page.goto(url)
    await activate(await itemAction(page, 'history-toggle'))
    const row = page.getByTestId('history-row').first()
    await activate(row)
    const bar = page.getByTestId('version-preview').getByText(/^Previewing v1/)
    await expect(bar).toBeInViewport({ ratio: 1 })
    await expect(page.getByTestId('version-preview')).toBeFocused()
    // It is not behind the header that stays at the top.
    const header = (await page.getByTestId('phone-header').boundingBox())!
    await expect.poll(async () => (await bar.boundingBox())!.y).toBeGreaterThanOrEqual(header.y + header.height)
    await activate(page.getByRole('button', { name: 'All versions' }))
    await expect(row).toBeInViewport({ ratio: 1 })
    await expect(row).toBeFocused()
    await expect(row).toHaveAttribute('aria-pressed', 'true')
  })
}

test('beside the text, choosing a version leaves the focus in the list', async ({ page }) => {
  test.skip(isPhone(page), 'the list is below the text')
  const org = await firstOrg(page.request)
  const pid = await createPage(page.request, org, { doc: para('first') })
  await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
  await openPage(page, org, pid)
  await activate(await itemAction(page, 'history-toggle'))
  const row = page.getByTestId('history-row').first()
  await row.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByTestId('editor-diff')).toBeVisible()
  await expect(row).toBeFocused()
  await expect(page.getByTestId('preview-versions')).toBeHidden()
})

test('history describes formatting changes', async ({ page }) => {
  const org = await firstOrg(page.request)
  const pid = await createPage(page.request, org, { doc: para('format me') })
  await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
  await setContent(page, org, pid, { schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: 'format me', marks: [{ type: 'bold' }] }] }] })
  await openPage(page, org, pid)
  await activate(await itemAction(page, 'history-toggle'))
  await activate(page.getByTestId('history-row').first())
  await expect(page.getByRole('region', { name: 'Version differences' })).toContainText('bold')
})


test('older versions can be loaded for comparison', async ({ page }) => {
  const org = await firstOrg(page.request)
  const pid = await createPage(page.request, org, { doc: para('version 1') })
  for (let i = 1; i <= 51; i++) {
    if (i > 1) await setContent(page, org, pid, para(`version ${i}`))
    await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
  }
  await openPage(page, org, pid)
  await activate(await itemAction(page, 'history-toggle'))
  await activate(page.getByTestId('history-row').first())
  await activate(page.getByRole('button', { name: /^Compare with/ }))
  await expect(page.getByRole('menuitemradio', { name: 'Version 1', exact: true })).toHaveCount(0)
  // The menu stays open while the older versions load.
  await page.getByRole('menuitem', { name: 'Load older versions' }).click()
  await page.getByRole('menuitemradio', { name: 'Version 1', exact: true }).click()
  await expect(page.getByRole('region', { name: 'Version differences' }).locator('del').filter({ hasText: /^1$/ })).toBeVisible()
})

test('opening a saved version stops live HTML previews on pages and issues', async ({ page }) => {
  const org = await firstOrg(page.request)
  const source = '<button onclick="this.textContent=\'ran\'">Run</button>'
  const html: Doc = { schemaVersion: 1, content: [{ type: 'htmlBlock', content: [{ type: 'text', text: source }] }] }
  const pageId = await createPage(page.request, org, { doc: html })
  await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pageId })
  const keyPrefix = 'H' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'HTML versions', keyPrefix })
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'HTML version', description: withIds(html) })
  await cmd(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'issue', itemId: issue.id })

  for (const url of [`/o/${org.orgId}/page/${pageId}`, `/o/${org.orgId}/issue/${issue.key}`]) {
    await page.goto(url)
    const frame = page.frameLocator('iframe[title="HTML preview"]')
    await frame.locator('button').click()
    await expect(frame.locator('button')).toHaveText('ran')
    await activate(await itemAction(page, 'history-toggle'))
    await activate(page.getByTestId('history-row').first())
    const version = page.getByTestId('version-preview')
    await expect(version).toBeVisible()
    await expect(page.locator('iframe[title="HTML preview"]')).toHaveCount(0)
    await expect(version.getByRole('button', { name: /preview/i })).toHaveCount(0)
    await expect(version.getByTestId('editor-diff')).toContainText(source)
    await showPreview(page)
    await expect(version.getByTestId('editor-readonly')).toContainText(source)
    await expect(version.getByRole('button', { name: 'Run preview' })).toHaveCount(0)
    await expect(page.locator('iframe[title="HTML preview"]')).toHaveCount(0)
  }
})
