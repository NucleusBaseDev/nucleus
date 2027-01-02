import type { APIRequestContext, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { activate, chromiumOnly } from './test.ts'
import { cmd, enterSettings, firstOrg, openRail } from './kb-helpers.ts'

// Story 10 acceptance: create an access token from the avatar menu, see it
// once, copy it, connect to /mcp with it, revoke it after a confirmation,
// and be refused. Desktop and phone-touch, each on its own fresh server.

const ORG_NAME = 'Token space'

async function signInWithOrg(page: Page, base: string) {
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: ORG_NAME }, base)
  await page.goto(`${base}/o/${orgId}`)
  return orgId
}

/** A raw MCP request, as a client without a session sends it. */
function mcp(request: APIRequestContext, base: string, token: string, method: string, params: object) {
  return request.post(base + '/mcp', {
    headers: {
      Authorization: `Bearer ${token}`,
      Accept: 'application/json, text/event-stream',
      'MCP-Protocol-Version': '2025-11-25',
    },
    data: { jsonrpc: '2.0', id: 1, method, params },
  })
}

const orgList = (request: APIRequestContext, base: string, token: string) => mcp(request, base, token, 'tools/call', { name: 'org_list', arguments: {} })

type ToolResult = { isError?: boolean; structuredContent: Record<string, unknown> }

/** Calls a tool and returns its result, from a plain or an event-stream reply. */
async function callTool(request: APIRequestContext, base: string, token: string, name: string, args: object) {
  const res = await mcp(request, base, token, 'tools/call', { name, arguments: args })
  expect(res.status()).toBe(200)
  const text = await res.text()
  const json = text.startsWith('{') ? text : text.split('\n').find((l) => l.startsWith('data: '))!.slice('data: '.length)
  return (JSON.parse(json) as { result: ToolResult }).result
}

/** The rail-footer avatar menu (on the phone, inside the navigation sheet). */
async function openAvatarMenu(page: Page) {
  // On the phone the navigation opens from the first screen of Settings.
  const back = page.getByTestId('settings-back')
  if (await back.isVisible()) await activate(back)
  const rail = await openRail(page)
  await activate(rail.getByRole('button', { name: 'root (@root), account menu' }))
  await expect(page.getByRole('menuitem', { name: 'Sign out' })).toBeVisible()
}

/** Everything the page keeps in browser storage, IndexedDB included. */
const storage = (page: Page) =>
  page.evaluate(async () => {
    const out: unknown[] = [{ ...localStorage }, { ...sessionStorage }, history.state, document.cookie]
    for (const { name } of await indexedDB.databases()) {
      const db = await new Promise<IDBDatabase>((resolve, reject) => {
        const open = indexedDB.open(name!)
        open.onsuccess = () => resolve(open.result)
        open.onerror = () => reject(open.error)
      })
      for (const store of db.objectStoreNames) {
        out.push(
          await new Promise((resolve, reject) => {
            const all = db.transaction(store).objectStore(store).getAll()
            all.onsuccess = () => resolve(all.result)
            all.onerror = () => reject(all.error)
          }),
        )
      }
      db.close()
    }
    return JSON.stringify(out)
  })

test.describe('access tokens', () => {
  test('create, shown once, copy, connect over MCP, revoke with confirm', async ({ page, context, request, freshRoot }) => {
    const base = freshRoot.baseURL
    chromiumOnly(page, 'clipboard permissions')
    await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: base })
    const orgId = await signInWithOrg(page, base)

    await enterSettings(page, 'Access tokens')
    await expect(page).toHaveURL(new RegExp(`/settings/tokens\\?org=${orgId}&level=workspace&id=`))
    await expect(page.getByRole('heading', { name: 'Access tokens' })).toBeFocused()
    await expect(page.getByTestId('tokens-empty')).toBeVisible()

    await page.getByLabel('Token name').fill('Claude Code')
    await activate(page.getByRole('button', { name: 'Create token' }))
    await expect(page.getByTestId('new-token-panel')).toContainText("You won't see this token again.")
    const token = (await page.getByTestId('new-token').textContent())!
    expect(token).toMatch(/^nuc_[A-Z2-7]{52}$/)
    await activate(page.getByRole('button', { name: 'Copy token' }))
    await expect(page.getByTestId('announcer')).toHaveText('Copied the token')
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(token)
    const command = `claude mcp add --transport http nucleus ${base}/mcp --header "Authorization: Bearer ${token}"`
    await expect(page.getByTestId('claude-command')).toHaveText(command)
    await activate(page.getByRole('button', { name: 'Copy Claude Code command' }))
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(command)
    expect(JSON.parse((await page.getByTestId('mcp-config').textContent())!).mcpServers.nucleus.url).toBe(base + '/mcp')
    // Nothing scrolls sideways, the long token included.
    expect(await page.evaluate(() => document.getElementById('content')!.scrollWidth <= document.getElementById('content')!.clientWidth)).toBe(true)

    const row = page.getByTestId('token-row')
    await expect(row).toHaveCount(1)
    await expect(row).toContainText('Claude Code')
    await expect(row).toContainText(`nuc_${token.slice(4, 12)}…`)
    await expect(row).toContainText('Never used')

    // A second active token with the name is refused.
    await activate(page.getByTestId('token-done'))
    await page.getByLabel('Token name').fill('claude code')
    await activate(page.getByRole('button', { name: 'Create token' }))
    await expect(page.getByTestId('token-error')).toHaveText('You already have an active token with that name.')

    // The token works on /mcp.
    const init = await mcp(request, base, token, 'initialize', {
      protocolVersion: '2025-11-25',
      capabilities: {},
      clientInfo: { name: 'e2e', version: '1' },
    })
    expect(init.status()).toBe(200)
    const tools = await mcp(request, base, token, 'tools/list', {})
    expect(await tools.text()).toContain('"org_list"')
    const listed = await orgList(request, base, token)
    expect(listed.status()).toBe(200)
    expect(await listed.text()).toContain(`"name":"${ORG_NAME}"`)

    // Reloaded: the secret is gone from the screen and from browser storage; the use is recorded.
    await expect(async () => {
      await page.reload()
      await expect(page.getByTestId('token-used')).toHaveText(/^Last used /, { timeout: 1000 })
    }).toPass()
    await expect(page.getByTestId('new-token-panel')).toHaveCount(0)
    expect(await page.content()).not.toContain(token)
    expect(await storage(page)).not.toContain(token)

    // Revoke asks first, with focus on Cancel.
    await activate(page.getByRole('button', { name: 'Revoke Claude Code' }))
    const dialog = page.getByRole('alertdialog')
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
    await activate(dialog.getByRole('button', { name: 'Cancel' }))
    await expect(dialog).toHaveCount(0)
    expect((await orgList(request, base, token)).status()).toBe(200)

    await activate(page.getByRole('button', { name: 'Revoke Claude Code' }))
    await activate(page.getByRole('button', { name: 'Revoke token' }))
    await expect(page.getByTestId('announcer')).toHaveText('Revoked Claude Code')
    await expect(row).toHaveAttribute('data-revoked', '')
    await expect(row.getByRole('button')).toHaveCount(0)
    await expect(page.getByRole('heading', { name: 'Your tokens' })).toBeFocused()

    const refused = await orgList(request, base, token)
    expect(refused.status()).toBe(401)
    expect(await refused.text()).toBe('{"code":"unauthenticated"}')

    await openAvatarMenu(page)
    await activate(page.getByRole('menuitem', { name: 'Sign out' }))
    await expect(page).toHaveURL(/\/login$/)
    // Neither the secret nor anything else of it is in instance.db.
    expect(freshRoot.instanceBytes().includes(token)).toBe(false)
  })

  // Story 11: the served binary wires the tools to the store, the Dispatcher
  // and the Non-AI guard.
  test('the served tools write and read, and respect a Non-AI folder', async ({ page, request, freshRoot }) => {
    const base = freshRoot.baseURL
    await signInWithOrg(page, base)
    const { orgId, wsId, homeId } = await firstOrg(page.request, base)
    const projectId = uuidv7()
    await cmd(page.request, 'issues.CreateProject', { orgId, projectId, workspaceId: wsId, name: 'Build', keyPrefix: 'BLD' }, base)
    const { token } = await cmd<{ token: string }>(page.request, 'org.CreateAccessToken', { tokenId: uuidv7(), name: 'e2e' }, base)
    const tool = async (name: string, args: object) => {
      const result = await callTool(request, base, token, name, { orgId, ...args })
      expect(result.isError ?? false, `${name}: ${JSON.stringify(result.structuredContent)}`).toBe(false)
      return result.structuredContent
    }

    const skills = uuidv7()
    await cmd(page.request, 'kb.CreateFolder', { orgId, folderId: skills, parentId: homeId, name: 'Skills' }, base)
    const created = await tool('kb_create_page', { folderId: skills, name: 'Spec', markdown: '# Spec' })
    expect((await tool('kb_read_page', { pageId: created.pageId })).markdown).toBe('# Spec\n')
    await tool('kb_update_section', { pageId: created.pageId, section: 'Spec', markdown: '# Spec\n\nEdited by tool.', baseContentRevision: 1 })
    expect(await tool('skill_get', { workspaceId: wsId, name: 'Spec' })).toMatchObject({ pageId: created.pageId })
    const issue = await tool('issue_create', { projectId, title: 'Build it', description: 'Soon.' })
    expect(issue.key).toBe('BLD-1')
    expect(await tool('issue_get', { key: 'BLD-1' })).toMatchObject({ title: 'Build it', description: 'Soon.\n' })

    const folderId = uuidv7()
    await cmd(page.request, 'kb.CreateFolder', { orgId, folderId, parentId: homeId, name: 'Locked' }, base)
    await cmd(page.request, 'kb.SetNonAITag', { orgId, itemKind: 'folder', itemId: folderId }, base)
    const refused = await callTool(request, base, token, 'kb_create_page', { orgId, folderId, name: 'No', markdown: 'x' })
    expect(refused.isError).toBe(true)
    expect(refused.structuredContent.code).toBe('non_ai')
    const tree = await (await page.request.get(`${base}/api/v1/o/${orgId}/w/${wsId}/tree`)).json()
    expect(tree.pages.map((p: { name: string }) => p.name)).toEqual(['Spec'])

    // Follow the resulting issue, skill and trash entry through the same UI a person sees.
    await page.goto(`${base}/o/${orgId}/p/BLD`)
    await activate(page.getByTestId('issue-row').getByRole('link'))
    await expect(page.getByTestId('issue-title')).toHaveText('Build it')
    await expect(page.getByTestId('editor')).toContainText('Soon.')
    const nav = await openRail(page)
    await activate(nav.getByRole('treeitem', { name: 'Skills', exact: true }))
    await activate(nav.getByRole('treeitem', { name: 'Spec', exact: true }))
    await expect(page.getByTestId('editor')).toContainText('Edited by tool.')
    await tool('kb_trash_page', { pageId: created.pageId })
    await page.goto(`${base}/settings/trash?org=${orgId}&level=workspace&id=${wsId}`)
    await activate(page.getByRole('button', { name: 'Restore Spec' }))
    await expect(page.getByTestId('workspace-trash').getByTestId('trash-empty')).toBeVisible()
  })

  test('the screen needs a session', async ({ page, freshRoot }) => {
    await page.goto(freshRoot.baseURL + '/settings/tokens')
    await expect(page).toHaveURL(/\/login\?redirect=%2Fsettings%2Ftokens$/)
    expect((await page.request.get(freshRoot.baseURL + '/api/v1/tokens')).status()).toBe(401)
    await signInForm(page, ROOT_PASSWORD)
    await expect(page).toHaveURL(`${freshRoot.baseURL}/settings/tokens`, { timeout: 10_000 })
    await expect(page.getByRole('heading', { name: 'Access tokens' })).toBeFocused()
  })
})
