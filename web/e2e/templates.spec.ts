import type { Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test } from './test.ts'
import { cmd, createFolder, createPage, firstOrg, openRail, readPage, readTree, row, uniq, type Org } from './kb-helpers.ts'

// BEN-54, FEN-84, FEN-86 (FR-35, FR-36): a page is marked as a template from
// its ⋯ menu and carries a badge; a folder's "New page" offers the
// workspace's templates and the copy opens with the template's content and
// files; Home's purpose shows under Knowledge and editors edit it from
// Home's ⋯ menu; a read-only user sees the purpose and badge, no menus.
// Each test runs in a workspace of its own, so other specs never see a
// template or a Home purpose.

/** A 1×1 PNG. */
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64')
const PASSWORD = 'reader password 1234'

async function newWorkspace(page: Page): Promise<Org> {
  const { orgId, name } = await firstOrg(page.request)
  const ws = await cmd<{ id: string; homeFolderId: string }>(page.request, 'org.CreateWorkspace', { orgId, workspaceId: uuidv7(), name: uniq('Templates') })
  await cmd(page.request, 'settings.Set', { orgId, level: 'workspace', scopeId: ws.id, key: 'kb_enabled', value: true })
  return { orgId, name, wsId: ws.id, homeId: ws.homeFolderId }
}

/** A page with a heading and an uploaded image. */
async function templatePage(page: Page, org: Org, name: string) {
  const pageId = await createPage(page.request, org, { name })
  const s = await (await page.request.get('/api/v1/session')).json()
  const up = await page.request.post(`/api/v1/o/${org.orgId}/files?page=${pageId}&name=dot.png`, {
    headers: { 'X-CSRF-Token': s.csrfToken, 'Content-Type': 'image/png' },
    data: PNG,
  })
  expect(up.ok()).toBe(true)
  const { file } = (await up.json()) as { file: { id: string } }
  await cmd(page.request, 'kb.UpdatePageContent', {
    orgId: org.orgId,
    pageId,
    baseContentRevision: 1,
    markdown: `## Went well\n\n![dot](nucleus://file/${file.id})\n`,
  })
  return pageId
}

async function openMenu(page: Page, name: string) {
  await activate(row(page, name).getByRole('button', { name: `More actions for ${name}` }))
  await expect(page.getByRole('menu')).toBeVisible()
}

const stored = async (page: Page, org: Org, id: string) => {
  const tree = (await readTree(page.request, org)) as unknown as { folders: { id: string; purpose?: string }[]; pages: { id: string; isTemplate: boolean }[] }
  return [...tree.folders, ...tree.pages].find((x) => x.id === id) as { isTemplate?: boolean; purpose?: string } | undefined
}

const loaded = (img: ReturnType<Page['locator']>) => img.evaluate((el) => (el as HTMLImageElement).complete && (el as HTMLImageElement).naturalWidth > 0)

async function signInAs(browser: Browser, page: Page, username: string): Promise<Page> {
  const ctx = await browser.newContext({ storageState: { cookies: [], origins: [] }, viewport: page.viewportSize() ?? undefined, baseURL: new URL(page.url()).origin })
  const p = await ctx.newPage()
  await p.goto('/login')
  await p.getByLabel('Username').fill(username)
  await p.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await activate(p.getByRole('button', { name: 'Sign in to Nucleus' }))
  await expect(p).not.toHaveURL(/\/login/)
  return p
}

test.describe('page templates and Home purpose', () => {
  test('mark a template, then make a page from it in a folder', async ({ page }) => {
    const org = await newWorkspace(page)
    const name = uniq('Retro')
    const tplId = await templatePage(page, org, name)
    const folder = uniq('Retros')
    const folderId = await createFolder(page.request, org, folder)
    await page.goto(`/o/${org.orgId}/page/${tplId}`)
    await expect(page.getByTestId('editor')).toBeVisible()
    await openRail(page)
    await expect(row(page, name)).toBeVisible()
    await expect(row(page, name).getByTestId('template-badge')).toHaveCount(0)

    // Mark it: the menu item is a checkbox; the badge describes the row.
    await openMenu(page, name)
    const toggle = page.getByRole('menuitemcheckbox', { name: 'Use as template' })
    await expect(toggle).toHaveAttribute('aria-checked', 'false')
    await activate(toggle)
    await expect(row(page, name).getByTestId('template-badge')).toHaveText('Template')
    await expect(row(page, name)).toHaveAccessibleDescription('Template')
    await expect(page.getByTestId('announcer')).toHaveText(`${name} is now a template`)
    await expect.poll(async () => (await stored(page, org, tplId))?.isTemplate).toBe(true)

    // Unmark, and mark again.
    await openMenu(page, name)
    await expect(toggle).toHaveAttribute('aria-checked', 'true')
    await activate(toggle)
    await expect(row(page, name).getByTestId('template-badge')).toHaveCount(0)
    await expect(page.getByTestId('announcer')).toHaveText(`${name} is no longer a template`)
    await expect.poll(async () => (await stored(page, org, tplId))?.isTemplate).toBe(false)
    await openMenu(page, name)
    await activate(toggle)
    await expect.poll(async () => (await stored(page, org, tplId))?.isTemplate).toBe(true)
    const before = await readPage(page.request, org, tplId)

    // The folder's New page offers a blank page first; Escape gives focus back.
    await openMenu(page, folder)
    await activate(page.getByRole('menuitem', { name: 'New page' }))
    const picker = page.getByRole('dialog', { name: `New page in ${folder}` })
    await expect(picker).toBeVisible()
    await expect(picker.getByRole('button', { name: 'Blank page' })).toBeFocused()
    await expect(picker.getByRole('listitem')).toHaveText(['Blank page', `${name}Home`])
    await page.keyboard.press('Escape')
    await expect(picker).toHaveCount(0)
    await expect(row(page, folder)).toBeFocused()

    // Choosing the template opens a copy, named after it, with its content and image.
    await openMenu(page, folder)
    await activate(page.getByRole('menuitem', { name: 'New page' }))
    await activate(picker.getByRole('button', { name: new RegExp(`^${name}`) }))
    await expect(picker).toHaveCount(0)
    await expect(page).not.toHaveURL(new RegExp(tplId))
    const editor = page.getByTestId('editor')
    await expect(editor.getByRole('heading', { name: 'Went well' })).toBeVisible()
    const img = editor.getByTestId('uploaded-image')
    await expect(img).toBeVisible()
    await expect.poll(() => loaded(img)).toBe(true)
    const copyId = /\/page\/([^/?#]+)/.exec(page.url())![1]
    const copy = await readPage(page.request, org, copyId)
    expect(copy).toMatchObject({ name, folderId })
    expect(JSON.stringify(copy.content)).toContain('nucleus://file/')
    expect((await stored(page, org, copyId))?.isTemplate).toBe(false)
    // The template is unchanged.
    const after = await readPage(page.request, org, tplId)
    expect(after.content).toEqual(before.content)
    expect(after.revision).toBe(before.revision)
  })

  test('Home’s purpose is shown to readers and edited from Home’s menu', async ({ page, browser }) => {
    const org = await newWorkspace(page)
    const name = uniq('Handbook')
    const tplId = await createPage(page.request, org, { name })
    await cmd(page.request, 'kb.SetPageTemplate', { orgId: org.orgId, pageId: tplId, isTemplate: true })
    await page.goto(`/o/${org.orgId}/page/${tplId}`)
    await expect(page.getByTestId('editor')).toBeVisible()
    const rail = await openRail(page)
    await expect(page.getByTestId('home-purpose')).toHaveCount(0)

    await activate(rail.getByRole('button', { name: 'More actions for Home' }))
    await activate(page.getByRole('menuitem', { name: 'Edit purpose…' }))
    const dialog = page.getByRole('dialog', { name: 'Purpose of “Home”' })
    const input = dialog.getByRole('textbox', { name: 'Purpose' })
    await expect(input).toBeFocused()
    await input.fill('Team handbook')
    await input.press('Enter')
    await expect(dialog).toHaveCount(0)
    await expect(page.getByTestId('home-purpose')).toHaveText('Team handbook')
    await expect(page.getByTestId('announcer')).toHaveText('Saved the purpose of Home')
    await expect.poll(async () => (await stored(page, org, org.homeId))?.purpose).toBe('Team handbook')

    await page.reload()
    await openRail(page)
    await expect(page.getByTestId('home-purpose')).toHaveText('Team handbook')

    // A read-only user sees the purpose and the badge, and no menus.
    const username = uniq('reader').replace(/\s/g, '-').toLowerCase()
    const userId = uuidv7()
    await cmd(page.request, 'org.CreateUser', { userId, username, password: PASSWORD })
    await cmd(page.request, 'org.GrantRole', { orgId: org.orgId, userId, resourceKind: 'workspace', resourceId: org.wsId, role: 'read_only' })
    const reader = await signInAs(browser, page, username)
    try {
      await reader.goto(`/o/${org.orgId}/page/${tplId}`)
      await expect(reader.getByTestId('editor')).toBeVisible()
      await openRail(reader)
      await expect(reader.getByTestId('home-purpose')).toHaveText('Team handbook')
      await expect(row(reader, name).getByTestId('template-badge')).toBeVisible()
      await expect(reader.getByRole('button', { name: 'More actions for Home' })).toHaveCount(0)
      await expect(row(reader, name).getByRole('button', { name: `More actions for ${name}` })).toHaveCount(0)
    } finally {
      await reader.context().close()
    }

    // Cleared, it is gone.
    await openRail(page)
    await activate(page.getByRole('button', { name: 'More actions for Home' }))
    await activate(page.getByRole('menuitem', { name: 'Edit purpose…' }))
    await expect(input).toHaveValue('Team handbook')
    await input.fill('')
    await activate(dialog.getByRole('button', { name: 'Save' }))
    await expect(page.getByTestId('home-purpose')).toHaveCount(0)
    await expect.poll(async () => (await stored(page, org, org.homeId))?.purpose ?? '').toBe('')
  })
})
