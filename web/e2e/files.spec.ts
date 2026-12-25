import type { APIRequestContext, Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { focusEnd, openEditor, savedDoc, slash, walk, type Doc } from './editor-helpers.ts'
import { ROOT_PASSWORD, expect, signInForm, test as freshTest } from './fresh-server.ts'
import { cmd, enterEdit, firstOrg, readPage } from './kb-helpers.ts'
import { activate, routedTest, test } from './test.ts'

// BEN-53, FEN-81, FEN-82 (FR-25..FR-27, AD-20): images and attachments
// upload from the `/` menu, show and download from /files through the page,
// videos and files over the limit are refused before anything is sent, the
// instance upload limit is set in Settings, files of a page you can't read
// are not found, and an agent uploads through MCP and references the file.

/** A 1×1 PNG. */
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64')

type Chosen = { name: string; mimeType: string; buffer: Buffer }

/** Runs a `/` item that opens the file chooser, and chooses the file. */
async function choose(page: Page, item: 'image' | 'file', file: Chosen) {
  const chooser = page.waitForEvent('filechooser')
  await slash(page, item)
  await (await chooser).setFiles(file)
}

/** Records upload requests, to show a refused file was never sent. */
function uploads(page: Page) {
  const sent: string[] = []
  page.on('request', (r) => {
    if (r.method() === 'POST' && /\/api\/v1\/o\/[^/]+\/files\?/.test(r.url())) sent.push(r.url())
  })
  return sent
}

const loaded = (img: ReturnType<Page['locator']>) => img.evaluate((el) => (el as HTMLImageElement).complete && (el as HTMLImageElement).naturalWidth > 0)

test.describe('files', () => {
  test('an uploaded image shows from /files, also after a reload', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await choose(page, 'image', { name: 'dot.png', mimeType: 'image/png', buffer: PNG })
    const img = editor.getByTestId('uploaded-image')
    await expect(img).toHaveAttribute('src', /^\/files\/[0-9a-f-]+\/[0-9a-f-]+\?page=/)
    await expect.poll(() => loaded(img)).toBe(true)
    const doc = await savedDoc(page, (d) => d.content.some((n) => n.type === 'image'))
    let src = ''
    walk(doc.content, (n) => {
      if (n.type === 'image') src = n.attrs?.src as string
    })
    expect(src).toMatch(/^nucleus:\/\/file\/[0-9a-f-]{36}$/)

    await page.reload()
    const again = page.getByTestId('editor').getByTestId('uploaded-image')
    await expect(again).toBeVisible()
    await expect.poll(() => loaded(again)).toBe(true)
  })

  test('an attached file shows its card and downloads with its name', async ({ page }) => {
    const editor = await openEditor(page)
    await focusEnd(page)
    await choose(page, 'file', { name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('release notes\n') })
    const card = editor.getByTestId('attachment-card')
    await expect(card.getByTestId('attachment-name')).toHaveText('notes.txt')
    await expect(card.getByTestId('attachment-meta')).toHaveText('14 B · TXT')
    await savedDoc(page, (d) => d.content.some((n) => n.type === 'attachment'))
    // Looks like the button beside the file, not like a link in the text.
    await expect(card.getByTestId('attachment-download')).toHaveCSS('text-decoration-line', 'none')
    const download = page.waitForEvent('download')
    await activate(card.getByTestId('attachment-download'))
    expect((await download).suggestedFilename()).toBe('notes.txt')
  })

  routedTest('a comment waits for its upload: Post and ⌘↵ hold until the file is in', async ({ page }) => {
    const org = await firstOrg(page.request)
    const keyPrefix = 'U' + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => 'ABCDEFGHJKLMNPRSTUVWXYZ23456789'[b % 31]).join('')
    const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Uploads ' + keyPrefix, keyPrefix })
    const issue = await cmd<{ key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Attach it' })
    // The upload is held until the test lets it through.
    let release: () => void = () => {}
    const held = new Promise<void>((r) => (release = r))
    await page.route(/\/api\/v1\/o\/[^/]+\/files\?/, async (route) => {
      await held
      await route.continue()
    })
    await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
    const composer = page.getByTestId('comment-composer')
    await activate(page.getByRole('textbox', { name: 'Write a comment' }))
    await page.keyboard.type('See the notes ')
    await choose(page, 'file', { name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('release notes\n') })
    await expect(composer.getByTestId('upload-pending')).toBeVisible()
    await expect(page.getByTestId('comment-post')).toBeDisabled()
    await page.keyboard.press('ControlOrMeta+Enter')
    await expect(page.getByTestId('announcer')).toContainText('Wait until the upload or paste finishes')
    await expect(page.getByTestId('timeline').getByTestId('comment')).toHaveCount(0)

    release()
    await expect(composer.getByTestId('attachment-card')).toBeVisible()
    await expect(page.getByTestId('comment-post')).toBeEnabled()
    await page.keyboard.press('ControlOrMeta+Enter')
    const posted = page.getByTestId('timeline').getByTestId('comment')
    await expect(posted).toHaveCount(1)
    await expect(posted.getByTestId('attachment-card').getByTestId('attachment-name')).toHaveText('notes.txt')
  })

  test('a video is refused before it is sent', async ({ page }) => {
    const sent = uploads(page)
    const editor = await openEditor(page)
    await focusEnd(page)
    await choose(page, 'file', { name: 'clip.mp4', mimeType: 'video/mp4', buffer: Buffer.from('not really a video') })
    await expect(page.getByTestId('upload-refusal')).toHaveText('Videos can’t be uploaded. Paste a link instead.')
    await expect(editor.getByTestId('attachment-card')).toHaveCount(0)
    expect(sent).toEqual([])
  })
})

const PASSWORD = 'member password 1234'

async function signInAs(browser: Browser, base: string, username: string): Promise<Page> {
  const ctx = await browser.newContext({ baseURL: base, storageState: { cookies: [], origins: [] } })
  const page = await ctx.newPage()
  await page.goto(base + '/login')
  await page.getByLabel('Username').fill(username)
  await page.getByLabel('Password', { exact: true }).fill(PASSWORD)
  await activate(page.getByRole('button', { name: 'Sign in to Nucleus' }))
  await expect(page).not.toHaveURL(/\/login/, { timeout: 10_000 })
  return page
}

/** An MCP tool call, as Claude Code makes it. */
async function callTool(request: APIRequestContext, base: string, token: string, name: string, args: object) {
  const res = await request.post(base + '/mcp', {
    headers: {
      Authorization: `Bearer ${token}`,
      Accept: 'application/json, text/event-stream',
      'MCP-Protocol-Version': '2026-07-28',
      'Mcp-Method': 'tools/call',
      'Mcp-Name': name,
    },
    data: {
      jsonrpc: '2.0',
      id: 1,
      method: 'tools/call',
      params: {
        name,
        arguments: args,
        _meta: {
          'io.modelcontextprotocol/protocolVersion': '2026-07-28',
          'io.modelcontextprotocol/clientCapabilities': {},
          'io.modelcontextprotocol/clientInfo': { name: 'Claude Code', version: '1' },
        },
      },
    },
  })
  expect(res.status()).toBe(200)
  const text = await res.text()
  const json = text.startsWith('{') ? text : text.split('\n').find((l) => l.startsWith('data: '))!.slice('data: '.length)
  const result = (JSON.parse(json) as { result: { isError?: boolean; structuredContent: Record<string, unknown> } }).result
  expect(result.isError ?? false).toBe(false)
  return result.structuredContent
}

freshTest('upload limit from Settings, access to files, and an agent’s upload', async ({ page, browser, freshRoot }) => {
  freshTest.slow()
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'File space' }, base)
  const org = await firstOrg(page.request, base)

  // The instance admin sets the limit to 1 MB in Settings.
  await page.goto(`${base}/settings/level?org=${orgId}&level=instance`)
  const row = page.locator('[data-testid="setting-row"][data-key="upload_limit"]')
  await expect(row.getByTestId('setting-upload_limit')).toHaveValue('25')
  await row.getByTestId('setting-upload_limit').fill('1')
  await activate(row.getByTestId('template-save'))
  await expect(row.getByTestId('setting-state')).toHaveText('Set here')
  await expect.poll(async () => (await (await page.request.get(`${base}/api/v1/upload-limit`)).json()).limit).toBe(1 << 20)

  // The editor refuses a larger file before sending it; the server refuses it too.
  const pageId = uuidv7()
  await cmd(page.request, 'kb.CreatePage', { orgId, pageId, folderId: org.homeId, name: 'Diagrams' }, base)
  const sent = uploads(page)
  await page.goto(`${base}/o/${orgId}/page/${pageId}`)
  await expect(page.getByTestId('editor')).toBeVisible()
  await enterEdit(page)
  await focusEnd(page)
  const big = Buffer.alloc((1 << 20) + 1, 7)
  await choose(page, 'file', { name: 'big.bin', mimeType: 'application/octet-stream', buffer: big })
  await expect(page.getByTestId('upload-refusal')).toHaveText('This file is over the 1 MB upload limit.')
  expect(sent).toEqual([])
  const csrf = (await (await page.request.get(`${base}/api/v1/session`)).json()).csrfToken as string
  const refused = await page.request.post(`${base}/api/v1/o/${orgId}/files?page=${pageId}&name=big.bin`, {
    headers: { 'X-CSRF-Token': csrf, 'Content-Type': 'application/octet-stream' },
    data: big,
  })
  expect(refused.status()).toBe(413)
  expect(await refused.json()).toMatchObject({ code: 'too_large', details: { limit: 1 << 20 } })

  // An agent uploads an image into another page and shows it there by its ref.
  const flowId = uuidv7()
  await cmd(page.request, 'kb.CreatePage', { orgId, pageId: flowId, folderId: org.homeId, name: 'Flow' }, base)
  const token = (await cmd<{ token: string }>(page.request, 'org.CreateAccessToken', { tokenId: uuidv7(), name: 'Claude Code' }, base)).token
  const up = await callTool(page.request, base, token, 'file_upload', { orgId, pageId: flowId, name: 'flow.png', contentBase64: PNG.toString('base64') })
  expect(up).toMatchObject({ name: 'flow.png', contentType: 'image/png', ref: `nucleus://file/${up.id as string}` })
  const read = await callTool(page.request, base, token, 'kb_read_page', { orgId, pageId: flowId })
  await callTool(page.request, base, token, 'kb_update_page', {
    orgId,
    pageId: flowId,
    baseContentRevision: read.contentRevision,
    markdown: `![Flow](${up.ref as string})\n`,
  })
  const content: Doc = (await readPage(page.request, org, flowId, base)).content
  expect(JSON.stringify(content)).toContain(`nucleus://file/${up.id as string}`)
  await page.goto(`${base}/o/${orgId}/page/${flowId}`)
  const img = page.getByTestId('editor').getByTestId('uploaded-image')
  await expect(img).toHaveAttribute('alt', 'Flow')
  await expect.poll(() => loaded(img)).toBe(true)
  const url = `${base}/files/${orgId}/${up.id as string}?page=${flowId}`
  const served = await page.request.get(url)
  expect(served.status()).toBe(200)
  expect(served.headers()['x-content-type-options']).toBe('nosniff')
  expect(served.headers()['content-type']).toBe('image/png')

  // Someone who can't read the page gets not found; no session, unauthenticated.
  await cmd(page.request, 'org.CreateUser', { userId: uuidv7(), username: 'outsider', password: PASSWORD }, base)
  const outsider = await signInAs(browser, base, 'outsider')
  expect((await outsider.request.get(url)).status()).toBe(404)
  expect((await outsider.request.get(`${base}/api/v1/o/${orgId}/files/${up.id as string}?page=${flowId}`)).status()).toBe(404)
  await outsider.context().close()
  const anonymous = await browser.newContext({ storageState: { cookies: [], origins: [] } })
  expect((await anonymous.request.get(url)).status()).toBe(401)
  await anonymous.close()
})
