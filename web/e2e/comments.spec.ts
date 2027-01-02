import { activate } from './test.ts'
import type { APIRequestContext, Browser, Page } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { ROOT_PASSWORD, expect, signInForm, test } from './fresh-server.ts'
import { cmd, firstOrg } from './kb-helpers.ts'

// BEN-46 (FR-48): an issue's comments and activity in one stream. An editor
// posts with ⌘↵ (Ctrl+Enter); a comment written through MCP reads
// "User (Client)" with an AGENT tag; field changes show as events; the
// author trashes a comment; a read-only user sees the stream without the
// composer.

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

/** A 2026-07-28 MCP tool call that names its client, as Claude Code does. */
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
      jsonrpc: '2.0', id: 1, method: 'tools/call',
      params: {
        name, arguments: args,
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

test('comments and activity on an issue', async ({ page, browser, freshRoot }) => {
  test.slow()
  const base = freshRoot.baseURL
  await page.goto(base + '/login')
  await signInForm(page, ROOT_PASSWORD)
  await expect(page.getByRole('heading', { name: 'No organization yet' })).toBeVisible({ timeout: 10_000 })
  const orgId = uuidv7()
  await cmd(page.request, 'org.CreateOrg', { orgId, name: 'Comment space' }, base)
  const org = await firstOrg(page.request, base)
  const project = await cmd<{ id: string; statuses: { id: string; name: string }[] }>(
    page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Talk', keyPrefix: 'TLK' }, base)
  const reader = (await cmd<{ id: string }>(page.request, 'org.CreateUser', { userId: uuidv7(), username: 'reader', password: PASSWORD }, base)).id
  await cmd(page.request, 'org.GrantRole', { orgId, userId: reader, resourceKind: 'project', resourceId: project.id, role: 'read_only' }, base)
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId, issueId: uuidv7(), projectId: project.id, title: 'Talk it over' }, base)

  // An agent's comment, through MCP.
  const token = (await cmd<{ token: string }>(page.request, 'org.CreateAccessToken', { tokenId: uuidv7(), name: 'Claude Code' }, base)).token
  await callTool(page.request, base, token, 'issue_comment_add', { orgId, key: issue.key, markdown: 'I looked at the **logs**.' })

  await page.goto(`${base}/o/${orgId}/issue/${issue.key}`)
  await expect(page.getByTestId('issue-title')).toBeFocused()
  const timeline = page.getByTestId('timeline')
  await expect(timeline.getByTestId('timeline-event').first()).toContainText('created the issue')
  const agent = timeline.getByTestId('comment').first()
  await expect(agent).toHaveAttribute('data-agent', 'true')
  await expect(agent.getByTestId('comment-author')).toHaveText('root (Claude Code)')
  await expect(agent).toContainText('Agent')
  await expect(agent.locator('strong')).toHaveText('logs')

  const box = page.getByRole('textbox', { name: 'Write a comment' })
  const field = page.getByTestId('composer-field')
  const scrollArea = field.getByTestId('editor-content')
  const atRest = test.info().project.use.hasTouch ? '44px' : '40px'
  await expect(field).toHaveCSS('height', atRest)
  await activate(box)
  await page.keyboard.type('First line')
  await page.keyboard.press('Enter')
  await page.keyboard.type('Second line')
  await expect.poll(() => field.evaluate((el) => el.clientHeight)).toBeGreaterThan(44)
  for (let line = 0; line < 12; line++) {
    await page.keyboard.press('Enter')
    await page.keyboard.type('Another line')
  }
  await expect.poll(() => scrollArea.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true)
  await page.keyboard.press('ControlOrMeta+a')
  await page.keyboard.press('Backspace')
  await page.getByTestId('issue-title').focus()
  await expect(field).toHaveCSS('height', atRest)

  // ⌘↵ posts; the box clears and the comment shows at the end.
  await activate(box)
  await page.keyboard.type('Thanks, that helps.')
  if (test.info().project.use.hasTouch) await page.getByTestId('comment-post').tap()
  else await page.keyboard.press('ControlOrMeta+Enter')
  const mine = timeline.getByTestId('comment').filter({ hasText: 'Thanks, that helps.' })
  await expect(mine).toBeVisible()
  await expect(mine).not.toHaveAttribute('data-pending', 'true')
  await expect(box).toHaveText('')
  await expect(page.getByTestId('announcer')).toHaveText('Comment posted')

  // A field change shows as an event that says what changed.
  await cmd(page.request, 'issues.SetStatus', { orgId, issueId: issue.id, statusId: project.statuses.find((s) => s.name === 'In Progress' || s.name === 'In progress')!.id }, base)
  await page.reload()
  await expect(timeline.getByTestId('timeline-event').filter({ hasText: 'moved it from Todo to In progress' })).toBeVisible()
  await expect(timeline.getByTestId('comment')).toHaveCount(2)

  // The author trashes their own comment; Undo brings it back, in its place.
  const trashMine = () => activate(timeline.getByTestId('comment').filter({ hasText: 'Thanks, that helps.' }).getByRole('button', { name: /Trash comment/ }))
  await trashMine()
  await expect(timeline.getByTestId('comment')).toHaveCount(1)
  // Undo stays past the timeline's re-read delay (400 ms) after the write's
  // own revision (FEN-121).
  await page.waitForTimeout(1500)
  await activate(timeline.getByTestId('comment-undo'))
  await expect(page.getByTestId('announcer')).toHaveText('Comment restored')
  await expect(timeline.getByTestId('comment')).toHaveCount(2)
  await trashMine()
  await expect(timeline.getByTestId('comment')).toHaveCount(1)
  await page.reload()
  await expect(timeline.getByTestId('comment')).toHaveCount(1)

  // A read-only user reads the stream and has no composer or trash.
  const other = await signInAs(browser, base, 'reader')
  await other.goto(`${base}/o/${orgId}/issue/${issue.key}`)
  const theirs = other.getByTestId('timeline')
  await expect(theirs.getByTestId('comment')).toHaveCount(1)
  await expect(theirs.getByTestId('comment-author')).toHaveText('root (Claude Code)')
  await expect(other.getByTestId('comment-composer')).toHaveCount(0)
  await expect(theirs.getByRole('button', { name: /Trash comment/ })).toHaveCount(0)
  await other.context().close()
})
