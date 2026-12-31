import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, isolatedOrg } from './kb-helpers.ts'
import { expect, test } from './test.ts'

test('the browser tab says what is open, after a rename and going back too', async ({ page }) => {
  const org = await isolatedOrg(page.request, 'Tab titles')
  const { orgId } = org
  const pageId = await createPage(page.request, org, { name: 'Roof plan' })
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', { orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Tabs', keyPrefix: 'TAB' })
  const issueId = uuidv7()
  await cmd(page.request, 'issues.CreateIssue', { orgId, issueId, projectId: project.id, title: 'Fix the gutter' })

  // From a direct link.
  await page.goto(`/o/${orgId}/issue/tab-1`)
  await expect(page).toHaveTitle(`TAB-1 Fix the gutter · ${org.name}`)
  // Someone else renames it.
  await cmd(page.request, 'issues.SetTitle', { orgId, issueId, title: 'Replace the gutter' })
  await expect(page).toHaveTitle(`TAB-1 Replace the gutter · ${org.name}`)

  await page.goto(`/o/${orgId}/page/${pageId}`)
  await expect(page).toHaveTitle(`Roof plan · ${org.name}`)
  await cmd(page.request, 'kb.RenamePage', { orgId, pageId, name: 'Attic plan' })
  await expect(page).toHaveTitle(`Attic plan · ${org.name}`)

  for (const [path, title] of [['p/TAB', 'Tabs'], [`w/${org.wsId}/today`, 'Today'], ['search', 'Search'], [`w/${org.wsId}/activity`, 'Activity']]) {
    await page.goto(`/o/${orgId}/${path}`)
    await expect(page).toHaveTitle(`${title} · ${org.name}`)
  }
  await page.goto(`/settings/level?org=${orgId}`)
  await expect(page).toHaveTitle(`Settings · ${org.name}`)
  await page.goBack()
  await expect(page).toHaveTitle(`Activity · ${org.name}`)
  await page.goForward()
  await expect(page).toHaveTitle(`Settings · ${org.name}`)
})
