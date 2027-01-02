import { v7 as uuidv7 } from 'uuid'
import { activate, expect, test } from './test.ts'
import { cmd, isolatedOrg, withIds } from './kb-helpers.ts'

// FEN-327: an issue's history says what changed, and what someone changes in a
// row is one line that opens. Comments and trash are in comments.spec.ts.

test('the history says what changed, one line for a run, and a live change joins it', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'History words')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Words', keyPrefix: 'WRD' })
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Wide board' })
  const title = 'Let the desktop board use the full window width'
  await cmd(page.request, 'issues.SetTitle', { orgId: org.orgId, issueId: issue.id, title })
  await cmd(page.request, 'issues.AddComment', { orgId: org.orgId, issueId: issue.id, commentId: uuidv7(), content: withIds({ schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Keep a limit.' }] }] }) })
  await cmd(page.request, 'issues.SetTitle', { orgId: org.orgId, issueId: issue.id, title: 'Use the full width' })

  await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
  const events = page.getByTestId('timeline').getByTestId('timeline-event')
  await expect(events).toHaveCount(2)
  await expect(events.nth(0)).toContainText('created the issue and changed the title')
  // A long name is shortened; the opened line has it whole.
  const second = events.nth(1)
  await expect(second).toContainText('renamed it from “Let the desktop board')
  await expect(second).not.toContainText(title)
  const open = second.getByRole('button')
  await open.press('Enter')
  const lines = second.getByTestId('change-lines').getByRole('listitem')
  await expect(lines).toContainText([`renamed it from “${title}”`])

  await cmd(page.request, 'issues.SetPriority', { orgId: org.orgId, issueId: issue.id, priority: 'high' })
  await expect(open).toContainText('changed the title and priority')
  await expect(lines).toContainText([/^renamed it/, /^set the priority to High/])
  await expect(open).toBeFocused()
  await expect(events).toHaveCount(2)
  await expect(page.getByTestId('timeline').getByTestId('comment')).toHaveCount(1)
})

test('the history says how many criteria were ticked', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'History ticks')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Ticks', keyPrefix: 'TCK' })
  const markdown = '## Acceptance criteria\n\n- [ ] One\n- [ ] Two\n- [ ] Three\n'
  const issue = await cmd<{ id: string; key: string }>(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title: 'Wide board', markdown })

  await page.goto(`/o/${org.orgId}/issue/${issue.key}`)
  const event = page.getByTestId('timeline').getByTestId('timeline-event')
  const boxes = page.getByTestId('editor').getByRole('checkbox')
  await activate(boxes.nth(0))
  await expect(event).toContainText('created the issue and ticked 1 criterion')
  await activate(event.getByRole('button'))
  const lines = event.getByTestId('change-lines').getByRole('listitem')
  await expect(lines).toContainText(['created the issue', 'ticked 1 criterion'])
  // The next tick joins the same autosave entry.
  await activate(boxes.nth(1))
  await expect(event).toContainText('created the issue and ticked 2 criteria')
  await expect(lines).toContainText(['created the issue', 'ticked 2 criteria'])
  await expect(lines).toHaveCount(2)
})
