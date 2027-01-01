import { activate, expect, test, type Page } from './test.ts'
import { cmd, createPage, firstOrg, isolatedOrg, isPhone, openRail, readPage, uniq, withIds, type Doc, type Org } from './kb-helpers.ts'

// FEN-49 and FEN-50: the workspace Activity feed lists changes newest first,
// filters them, opens their items and reverts through History; it also
// opens as a panel over the current page. Desktop and phone-touch.

const para = (t: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: t }] }] })

/** A page with a restore in its activity: the restore entry carries the version it wrote. */
async function restoredPage(page: Page, org: Org) {
  const name = uniq('Activity')
  const pid = await createPage(page.request, org, { name, doc: para('first') })
  const saved = await cmd<{ version: { id: string } }>(page.request, 'history.SaveVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid })
  const cur = await readPage(page.request, org, pid)
  await cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId: pid, baseContentRevision: cur.contentRevision, content: withIds(para('second')) })
  const now = await readPage(page.request, org, pid)
  await cmd(page.request, 'history.RestoreVersion', { orgId: org.orgId, itemKind: 'page', itemId: pid, versionId: saved.version.id, baseRevision: now.revision })
  return { name, pid }
}

test('the feed lists, filters, opens and reverts', async ({ page }) => {
  // Its own organization: other tests’ entries would move the rows under a click (FEN-218).
  const org = await isolatedOrg(page.request, 'Activity feed')
  const { name, pid } = await restoredPage(page, org)

  await page.goto(`/o/${org.orgId}`)
  const nav = await openRail(page)
  await activate(nav.getByTestId('nav-activity'))
  await expect(page.getByTestId('activity-screen')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Activity', level: 1 })).toBeFocused()

  const mine = page.getByTestId('activity-row').filter({ hasText: name })
  await expect(mine).toHaveCount(3)
  // Newest first: the restore, the content write, the create.
  await expect(mine.nth(0)).toContainText('restored a version of')
  await expect(mine.nth(1)).toContainText('updated the content of')
  await expect(mine.nth(2)).toContainText('created')

  // Filter by action (on the phone the filters are in a sheet).
  if (isPhone(page)) await activate(page.getByTestId('activity-filters'))
  await activate(page.getByTestId('activity-filter-action'))
  await activate(page.getByRole('menuitemradio', { name: 'Created' }))
  if (isPhone(page)) await page.keyboard.press('Escape')
  await expect(mine).toHaveCount(1)
  await expect(page.locator('[data-testid="activity-row"]:not([data-action="create"])')).toHaveCount(0)
  if (isPhone(page)) await activate(page.getByTestId('activity-filters'))
  await activate(page.getByTestId('activity-clear'))
  if (isPhone(page)) await page.keyboard.press('Escape')
  await expect(mine).toHaveCount(3)

  // Only the restore wrote a version, so only it offers Revert.
  await expect(mine.nth(1).getByTestId('activity-revert')).toHaveCount(0)
  const revert = mine.nth(0).getByRole('link', { name: 'Revert…' })
  await expect(revert).toBeVisible()
  await expect(revert).toHaveCSS('width', test.info().project.use.hasTouch ? '44px' : '28px')
  if (!test.info().project.use.hasTouch) {
    await revert.focus()
    await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('activity-revert-tooltip')).toBeHidden()
    await expect(revert).toBeFocused()
    await mine.nth(0).getByTestId('activity-open').focus()
    await revert.hover()
    await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
  }
  await activate(revert)
  await expect(page).toHaveURL(new RegExp(`/page/${pid}\\?version=`))
  await expect(page.getByTestId('history-panel')).toBeVisible()
  await expect(page.getByTestId('version-preview')).toBeVisible()
  await expect(page.locator('[data-testid="history-row"][aria-pressed="true"]')).toHaveCount(1)
  // It selects the version before the restore, so Restore undoes it.
  await activate(page.getByTestId('history-restore'))
  await expect(page.getByTestId('editor')).toContainText('second')
  await expect.poll(async () => JSON.stringify((await readPage(page.request, org, pid)).content)).toContain('second')

  // Opening an entry opens its item.
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
  await expect(mine).toHaveCount(4)
  await activate(mine.last().getByTestId('activity-open'))
  await expect(page).toHaveURL(new RegExp(`/page/${pid}$`))
})

test('a Revert focused out of view scrolls into view and still shows its tooltip', async ({ page }) => {
  test.skip(!!test.info().project.use.hasTouch, 'tooltips need a keyboard or a mouse')
  const org = await isolatedOrg(page.request, 'Revert tip')
  await restoredPage(page, org)
  // Newer entries push the restore below the fold.
  for (let i = 0; i < 25; i++) await createPage(page.request, org, { name: uniq('Newer') })
  await page.goto(`/o/${org.orgId}/w/${org.wsId}/activity`)
  const revert = page.getByTestId('activity-revert')
  await expect(revert).toHaveCount(1)
  await expect(revert).not.toBeInViewport()
  await revert.focus()
  await expect(revert).toBeInViewport()
  await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
  // It stays while Revert has focus, and Escape or leaving closes it.
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => requestAnimationFrame(r)))))
  await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('activity-revert-tooltip')).toBeHidden()
  await expect(revert).toBeFocused()
  const item = page.getByTestId('activity-row').filter({ has: revert }).getByTestId('activity-open')
  await item.focus()
  await revert.focus()
  await expect(page.getByTestId('activity-revert-tooltip')).toBeVisible()
  await item.focus()
  await expect(page.getByTestId('activity-revert-tooltip')).toBeHidden()
  // Escape right after the focus closes it too, before the next frames.
  await revert.evaluate(async (el) => {
    el.focus()
    await new Promise((r) => setTimeout(r))
    el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
  })
  await expect(revert).toBeFocused()
  await expect(page.getByTestId('activity-revert-tooltip')).toBeHidden()
})

test('the feed opens as a panel over the current page', async ({ page }) => {
  const org = await firstOrg(page.request)
  const { name, pid } = await restoredPage(page, org)
  await page.goto(`/o/${org.orgId}/page/${pid}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  const nav = await openRail(page)
  await activate(nav.getByTestId('activity-panel-toggle'))
  const panel = page.getByTestId('activity-panel')
  await expect(panel).toBeVisible()
  await expect(panel.getByTestId('activity-row').filter({ hasText: name })).toHaveCount(3)
  // The page stays where it was underneath.
  await expect(page).toHaveURL(new RegExp(`/page/${pid}$`))
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
})
