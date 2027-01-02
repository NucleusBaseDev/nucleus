import { crc32, deflateSync } from 'node:zlib'
import type { APIRequestContext, Browser, Locator, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { focusEnd, openEditor, savedDoc, slash, walk, type Doc } from './editor-helpers.ts'
import { ROOT_PASSWORD, expect, signInForm, test as freshTest } from './fresh-server.ts'
import { cmd, createPage, enterEdit, firstOrg, isolatedOrg, isPhone, readPage, withIds, type DocNode, type Org } from './kb-helpers.ts'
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

/** A PNG of this size, in one colour. */
function png(width: number, height: number) {
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type), data])
    const size = Buffer.alloc(4)
    size.writeUInt32BE(data.length)
    const sum = Buffer.alloc(4)
    sum.writeUInt32BE(crc32(body))
    return Buffer.concat([size, body, sum])
  }
  const head = Buffer.alloc(13)
  head.writeUInt32BE(width, 0)
  head.writeUInt32BE(height, 4)
  head[8] = 8 // bits, of one grey channel
  return Buffer.concat([
    Buffer.from('89504e470d0a1a0a', 'hex'),
    chunk('IHDR', head),
    chunk('IDAT', deflateSync(Buffer.alloc((width + 1) * height, 0x90))),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

async function upload(page: Page, org: Org, owner: string, data: Buffer) {
  const s = await (await page.request.get('/api/v1/session')).json()
  const res = await page.request.post(`/api/v1/o/${org.orgId}/files?${owner}&name=plan.png`, { headers: { 'X-CSRF-Token': s.csrfToken, 'Content-Type': 'image/png' }, data })
  expect(res.ok()).toBe(true)
  return `nucleus://file/${((await res.json()) as { file: { id: string } }).file.id}`
}

/** Text enough to scroll, with the image after it. */
const withImage = (src: string, attrs: { alt?: string; title?: string } = { alt: 'Floor plan' }) => {
  const text = (n: number): DocNode => ({ type: 'paragraph', content: [{ type: 'text', text: `Paragraph ${n}` }] })
  return withIds({ schemaVersion: 1, content: [...Array.from({ length: 30 }, (_, i) => text(i)), { type: 'image', attrs: { src, alt: '', title: '', ...attrs } }, text(30)] })
}

const LARGE = png(2400, 1800)

/** Opens a page that shows this uploaded image, or the image at `src`. */
async function pageWithImage(page: Page, image: Buffer | string, attrs?: { alt?: string; title?: string }) {
  const org = await firstOrg(page.request)
  const pageId = await createPage(page.request, org)
  const src = typeof image === 'string' ? image : await upload(page, org, `page=${pageId}`, image)
  await cmd(page.request, 'kb.UpdatePageContent', { orgId: org.orgId, pageId, baseContentRevision: 1, content: withImage(src, attrs) })
  await page.goto(`/o/${org.orgId}/page/${pageId}`)
  await expect(page.getByTestId('editor')).toBeVisible()
}

/** An issue with the image in its description or in a comment. */
async function issueWithImage(page: Page, where: 'description' | 'comment') {
  const org = await isolatedOrg(page.request, 'Images')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Images', keyPrefix: 'IMG' })
  const issue = await cmd<{ id: string; key: string; contentRevision: number }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Show the plan' })
  const content = withImage(await upload(page, org, `issue=${issue.id}`, LARGE))
  if (where === 'comment') await cmd(page.request, 'issues.AddComment', { orgId: org.orgId, issueId: issue.id, commentId: uuidv7(), content })
  else await cmd(page.request, 'issues.UpdateDescription', { orgId: org.orgId, issueId: issue.id, baseContentRevision: issue.contentRevision, content })
  await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
}

const boxOf = async (l: Locator) => (await l.boundingBox())!
const middleOf = async (l: Locator) => {
  const b = await boxOf(l)
  return { x: b.x + b.width / 2, y: b.y + b.height / 2 }
}
const pressAt = (page: Page, { x, y }: { x: number; y: number }) => (test.info().project.use.hasTouch ? page.touchscreen.tap(x, y) : page.mouse.click(x, y))

/** The open viewer, once its image is drawn. */
async function viewerOf(page: Page) {
  const viewer = page.getByTestId('image-viewer')
  const image = viewer.locator('img')
  await expect(image).toBeVisible()
  return { viewer, image, stage: viewer.getByTestId('image-stage'), close: viewer.getByRole('button', { name: 'Close' }) }
}

test.describe('an image at full size', () => {
  const PLACES: Record<string, (page: Page) => Promise<void>> = {
    page: (page) => pageWithImage(page, LARGE),
    description: (page) => issueWithImage(page, 'description'),
    comment: (page) => issueWithImage(page, 'comment'),
  }
  for (const [place, open] of Object.entries(PLACES)) {
    test(`opens from a ${place} and closes to the same place`, async ({ page }) => {
      await open(page)
      const button = page.getByRole('button', { name: 'Open image: Floor plan' })
      await button.scrollIntoViewIfNeeded()
      await expect.poll(() => loaded(button.locator('img'))).toBe(true)
      // It has its full height only now; the click itself must not scroll.
      await button.scrollIntoViewIfNeeded()
      const before = await boxOf(button)
      const closed = async () => {
        await expect(page.getByTestId('image-viewer')).toHaveCount(0)
        await expect(button).toBeFocused()
        expect(await boxOf(button)).toEqual(before)
      }

      await activate(button)
      const { viewer, image, stage, close } = await viewerOf(page)
      await expect(page.getByRole('dialog', { name: 'Floor plan' })).toBeVisible()
      await expect(viewer.getByRole('heading', { name: 'Floor plan' })).toBeVisible()
      await expect(close).toBeFocused()
      // The whole image, as large as the stage allows.
      const [drawn, room] = [await boxOf(image), await boxOf(stage)]
      expect(Math.min(room.width - drawn.width, room.height - drawn.height)).toBeLessThan(1)
      expect(drawn.width).toBeLessThanOrEqual(room.width + 1)
      expect(drawn.height).toBeLessThanOrEqual(room.height + 1)
      expect(drawn.width / drawn.height).toBeCloseTo(4 / 3, 1)

      // A click beside the image: above it on the phone, left of it on the computer.
      await pressAt(page, isPhone(page) ? { x: room.x + room.width / 2, y: room.y + 10 } : { x: room.x + 10, y: room.y + room.height / 2 })
      await closed()

      await button.press('Enter')
      await expect(close).toBeFocused()
      await page.keyboard.press('Escape')
      await closed()

      await button.press('Space')
      await expect(close).toBeFocused()
      if (isPhone(page)) {
        const b = await boxOf(close)
        expect(Math.min(b.width, b.height)).toBeGreaterThanOrEqual(44)
      }
      await activate(close)
      await closed()
    })
  }

  test('a second click shows the real size, which then moves', async ({ page }) => {
    await pageWithImage(page, LARGE)
    await activate(page.getByRole('button', { name: 'Open image: Floor plan' }))
    const { viewer, image, stage } = await viewerOf(page)
    const fitted = await boxOf(image)
    const at = { x: Math.round(fitted.x + fitted.width * 0.4), y: Math.round(fitted.y + fitted.height * 0.4) }
    const part = { x: (at.x - fitted.x) / fitted.width, y: (at.y - fitted.y) / fitted.height }
    await pressAt(page, at)
    await expect(viewer.getByRole('button', { name: 'Fit to window' })).toBeVisible()
    const real = await boxOf(image)
    expect([real.width, real.height]).toEqual([2400, 1800])
    // What was pressed is still there.
    expect(Math.abs(real.x + real.width * part.x - at.x)).toBeLessThan(3)
    expect(Math.abs(real.y + real.height * part.y - at.y)).toBeLessThan(3)

    await page.keyboard.press('ArrowRight')
    await expect.poll(async () => (await boxOf(image)).x).toBe(real.x - 80)
    await page.keyboard.press('ArrowLeft')
    await expect.poll(async () => (await boxOf(image)).x).toBe(real.x)

    if (!isPhone(page)) {
      // A drag moves it and is not a click.
      await page.mouse.move(at.x, at.y)
      await page.mouse.down()
      await page.mouse.move(at.x - 60, at.y - 40, { steps: 4 })
      await page.mouse.up()
      await expect.poll(async () => { const b = await boxOf(image); return [b.x, b.y, b.width] }).toEqual([real.x - 60, real.y - 40, 2400])
      await page.mouse.wheel(0, 100)
      await expect.poll(async () => (await boxOf(image)).y).toBe(real.y - 140)
    }
    // It stops at its edge.
    for (let i = 0; i < 40; i++) await page.keyboard.press('ArrowLeft')
    await expect.poll(async () => Math.round((await boxOf(image)).x - (await boxOf(stage)).x)).toBe(0)

    // The same by its button, and back.
    await activate(viewer.getByRole('button', { name: 'Fit to window' }))
    await expect.poll(async () => (await boxOf(image)).width).toBeCloseTo(fitted.width, 0)
    await activate(viewer.getByRole('button', { name: 'Show real size' }))
    await expect.poll(async () => (await boxOf(image)).width).toBe(2400)
  })

  routedTest('a small image from the web opens at its real size, with its caption', async ({ page }) => {
    let referrer: string | undefined
    await page.route('https://example.test/small.png', (route) => {
      referrer = route.request().headers().referer
      return route.fulfill({ contentType: 'image/png', body: png(120, 80) })
    })
    await pageWithImage(page, 'https://example.test/small.png', { alt: 'A tick', title: 'Figure 1. Done' })
    await activate(page.getByRole('button', { name: 'Open image: A tick' }))
    const { viewer, image } = await viewerOf(page)
    await expect(page.getByRole('dialog', { name: 'A tick', description: 'Figure 1. Done' })).toBeVisible()
    await expect(viewer.getByText('Figure 1. Done')).toBeVisible()
    await expect(viewer.getByRole('button')).toHaveCount(1)
    const before = await boxOf(image)
    expect([before.width, before.height]).toEqual([120, 80])
    await pressAt(page, await middleOf(image))
    await page.keyboard.press('ArrowRight')
    expect(await boxOf(image)).toEqual(before)
    expect(referrer).toBeUndefined()
  })

  routedTest('a drawing without a size of its own fills the text and the viewer', async ({ page }) => {
    const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24" fill="teal"/></svg>'
    await page.route('https://example.test/icon.svg', (route) => route.fulfill({ contentType: 'image/svg+xml', body: svg }))
    await pageWithImage(page, 'https://example.test/icon.svg', { alt: 'A square' })
    const button = page.getByRole('button', { name: 'Open image: A square' })
    const figure = page.getByTestId('image-block').getByRole('figure')
    await expect.poll(async () => (await boxOf(button.locator('img'))).width).toBeCloseTo((await boxOf(figure)).width, 0)
    await activate(button)
    const { viewer, image, stage } = await viewerOf(page)
    const [drawn, room] = [await boxOf(image), await boxOf(stage)]
    expect(drawn.width).toBeCloseTo(Math.min(room.width, room.height), 0)
    expect(drawn.height).toBeCloseTo(drawn.width, 0)
    await expect(viewer.getByRole('button')).toHaveCount(1)
  })

  test('an image zoomed a little is fitted again once the window is larger', async ({ page }) => {
    // Both widths have the phone's layout, so the viewer stays open.
    await page.setViewportSize({ width: 400, height: 700 })
    await pageWithImage(page, png(500, 300))
    await activate(page.getByRole('button', { name: 'Open image: Floor plan' }))
    const { viewer } = await viewerOf(page)
    await activate(viewer.getByRole('button', { name: 'Show real size' }))
    await expect(viewer.getByRole('button', { name: 'Fit to window' })).toBeVisible()
    await page.setViewportSize({ width: 560, height: 700 })
    await expect(viewer.getByRole('button')).toHaveCount(1)
    await page.setViewportSize({ width: 400, height: 700 })
    await expect(viewer.getByRole('button', { name: 'Fit to window' })).toBeVisible()
  })

  test('an image without a description has a name but no words', async ({ page }) => {
    await pageWithImage(page, LARGE, {})
    await activate(page.getByRole('button', { name: 'Open image', exact: true }))
    const { stage } = await viewerOf(page)
    await expect(page.getByRole('dialog', { name: 'Image', exact: true })).toBeVisible()
    const box = await boxOf(stage)
    expect(box.y + box.height).toBeCloseTo(page.viewportSize()!.height, 0)
  })

  test('the keys of the open image never post the comment it is in', async ({ page }) => {
    const org = await isolatedOrg(page.request, 'Images')
    const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Images', keyPrefix: 'IMG' })
    const issue = await cmd<{ key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Show the plan' })
    await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
    const composer = page.getByTestId('comment-composer')
    await activate(page.getByRole('textbox', { name: 'Write a comment' }))
    await page.keyboard.type('See the plan ')
    await choose(page, 'image', { name: 'plan.png', mimeType: 'image/png', buffer: LARGE })
    const picture = composer.getByTestId('image-block').locator('img')
    await expect(picture).toBeVisible()
    await activate(picture)
    await activate(composer.getByRole('button', { name: /^Open image/ }))
    const { close } = await viewerOf(page)
    await expect(close).toBeFocused()
    await page.keyboard.press('ControlOrMeta+Enter')
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
    await expect(picture).toBeVisible()
    await expect(page.getByTestId('timeline').getByTestId('comment')).toHaveCount(0)
  })

  test('while editing, a click selects it and its button opens it', async ({ page }) => {
    await pageWithImage(page, LARGE)
    await enterEdit(page)
    const block = page.getByTestId('image-block')
    const button = block.getByRole('button', { name: 'Open image: Floor plan' })
    await expect(button).toBeHidden()
    await activate(block.locator('img'))
    await expect(block).toHaveAttribute('data-active', 'true')
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
    await expect(button).toBeVisible()

    await activate(button)
    const { close } = await viewerOf(page)
    await expect(close).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
    await expect(button).toBeFocused()
    await expect(block).toHaveAttribute('data-active', 'true')
    await expect(page.getByTestId('editor')).toHaveAttribute('data-mode', 'edit')
  })

  test('two fingers zoom it on the phone, and one moves it', async ({ page }) => {
    test.skip(!isPhone(page), 'touch on the phone')
    await pageWithImage(page, png(120, 80))
    const button = page.getByRole('button', { name: 'Open image: Floor plan' })
    await button.scrollIntoViewIfNeeded()
    const place = await boxOf(button)
    await activate(button)
    const { image } = await viewerOf(page)
    const cdp = await page.context().newCDPSession(page)
    const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', touchPoints: { x: number; y: number; id: number }[]) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints })
    const { x, y } = await middleOf(image)
    const spread = (by: number) => [{ x: x - by, y, id: 0 }, { x: x + by, y, id: 1 }]

    await touch('touchStart', spread(20))
    for (const by of [30, 50, 80]) await touch('touchMove', spread(by))
    // Small images are enlarged only this way.
    await expect.poll(async () => (await boxOf(image)).width).toBeCloseTo(480, 0)
    await touch('touchEnd', [])
    const zoomed = await boxOf(image)

    await touch('touchStart', [{ x, y, id: 0 }])
    for (const by of [10, 20, 30]) await touch('touchMove', [{ x: x - by, y: y - by, id: 0 }])
    await touch('touchEnd', [])
    await expect.poll(async () => (await boxOf(image)).x).toBeCloseTo(zoomed.x - 30, 0)
    expect((await boxOf(image)).width).toBe(zoomed.width)

    // A tap fits it again, and the page behind is where it was.
    await pressAt(page, await middleOf(image))
    await expect.poll(async () => (await boxOf(image)).width).toBe(120)
    expect(await page.evaluate(() => visualViewport!.scale)).toBe(1)
    await page.keyboard.press('Escape')
    await expect(button).toBeFocused()
    expect(await boxOf(button)).toEqual(place)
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
  await page.goto(`${base}/settings/general?org=${orgId}&level=instance`)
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
