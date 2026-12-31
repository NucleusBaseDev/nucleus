import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect as freshExpect, signInForm, test as freshTest } from './fresh-server.ts'
import { cmd, createFolder, createPage, isPhone, isolatedOrg, openRail, uniq } from './kb-helpers.ts'
import { activate, expect, test } from './test.ts'

// A wrong link keeps the frame and offers a way on, and says no more about an
// item than the reader may know.

const NOWHERE = 'There’s nothing to open here.'

test('a wrong link keeps the navigation, takes the focus and leads on', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Wrong links')
  for (const path of ['page/nope', 'issue/NOPE-1', 'p/NOPE', 'w/nope/today', 'no/such/path']) {
    await page.goto(`/o/${org.orgId}/${path}`)
    await expect(page.getByRole('heading', { name: NOWHERE }), path).toBeFocused()
  }
  if (isPhone(page)) await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible()
  const there = page.getByTestId('not-found')
  await activate(there.getByRole('link', { name: 'Search' }))
  await expect(page.getByTestId('search-screen')).toBeVisible()
  await page.goBack()
  await activate(there.getByRole('link', { name: 'Go to Today' }))
  await expect(page.getByTestId('today')).toBeVisible()
  await expect(await openRail(page)).toBeVisible()
})

test('a page in a trashed folder leads whoever may restore it to the trash, and nobody else', async ({ page, browser, baseURL }) => {
  const org = await isolatedOrg(page.request, 'Trashed links')
  const folder = await createFolder(page.request, org, 'Old plans')
  const name = uniq('Secret plan')
  const pageId = await createPage(page.request, org, { name, folderId: folder })
  const userId = uuidv7()
  const username = uniq('reader').replace(' ', '-')
  await cmd(page.request, 'org.CreateUser', { userId, username, password: ROOT_PASSWORD })
  await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'org', resourceId: org.orgId, role: 'read_only' })
  await cmd(page.request, 'history.TrashItem', { orgId: org.orgId, itemKind: 'folder', itemId: folder })

  const link = `/o/${org.orgId}/page/${pageId}`
  await page.goto(link)
  await expect(page.getByRole('heading', { name: 'This page is in the trash.' })).toBeFocused()
  await activate(page.getByRole('link', { name: 'Open trash' }))
  await expect(page.getByTestId('trash-row')).toContainText('Old plans')

  const reader = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] } })
  const theirs = await reader.newPage()
  expect((await theirs.request.post('/api/v1/cmd/org.SignIn', { data: { commandId: uuidv7(), payload: { username, password: ROOT_PASSWORD } } })).ok()).toBe(true)
  await theirs.goto(link)
  await expect(theirs.getByRole('heading', { name: NOWHERE })).toBeFocused()
  await expect(theirs.getByTestId('not-found')).not.toContainText('trash')
  await expect(theirs).toHaveTitle(`Not found · ${org.name}`)
  await reader.close()
})

freshTest('a wrong link asks for sign-in first, then opens', async ({ page, freshRoot }) => {
  const link = freshRoot.baseURL + '/no/such/place'
  await page.goto(link)
  await signInForm(page, ROOT_PASSWORD)
  await freshExpect(page.getByRole('heading', { name: NOWHERE })).toBeVisible({ timeout: 10_000 })
  await freshExpect(page).toHaveURL(link)
})
