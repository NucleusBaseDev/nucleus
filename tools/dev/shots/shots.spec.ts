// Written by `dev shots` (tools/dev/shots.go) into web/.dev/ and run there;
// never committed under web/. It seeds a small demo project and page, then
// screenshots each screen in each viewport and theme.
import { test } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, createPage, firstOrg } from '../e2e/kb-helpers.ts'
import { SAMPLE_DOC } from '../e2e/sample-doc.ts'

type Options = { screens: string[]; themes: ('light' | 'dark')[]; viewports: string[]; out: string }
const opts = JSON.parse(process.env.NUCLEUS_SHOTS ?? '{}') as Options
const sizes: Record<string, { width: number; height: number }> = {
  desktop: { width: 1280, height: 720 },
  phone: { width: 390, height: 844 },
}

test('design shots', async ({ page }) => {
  test.setTimeout(300_000)
  const org = await firstOrg(page.request)
  // A key prefix no other run uses: S plus four random letters.
  const key = 'S' + Array.from(crypto.getRandomValues(new Uint8Array(4)), (b) => 'ABCDEFGHJKLMNPRSTUVWXYZ'[b % 23]).join('')
  const project = await cmd<{ id: string }>(page.request, 'issues.CreateProject', {
    orgId: org.orgId, projectId: uuidv7(), workspaceId: org.wsId, name: 'Design pass', keyPrefix: key,
  })
  const seeds: [string, string, string][] = [
    ['Ship the priority field', 'urgent', 'Feature'],
    ['Fix the stale draft', 'high', 'Bug'],
    ['Tidy the menu spacing', 'medium', 'Task'],
    ['Polish the icon', 'low', 'Task'],
    ['Unranked idea', 'none', 'Task'],
  ]
  for (const [title, priority, type] of seeds) {
    await cmd(page.request, 'issues.CreateIssue', { orgId: org.orgId, issueId: uuidv7(), projectId: project.id, title, priority, type })
  }
  const pageId = await createPage(page.request, org, { name: 'Design notes', doc: SAMPLE_DOC })
  const routes: Record<string, string> = {
    home: `/o/${org.orgId}`,
    list: `/o/${org.orgId}/p/${key}`,
    issue: `/o/${org.orgId}/issue/${key}-1`,
    page: `/o/${org.orgId}/page/${pageId}`,
    activity: `/o/${org.orgId}/w/${org.wsId}/activity`,
    // The page with the Activity panel open over it (opened below).
    'activity-panel': `/o/${org.orgId}/page/${pageId}`,
  }
  for (const viewport of opts.viewports) {
    await page.setViewportSize(sizes[viewport])
    for (const theme of opts.themes) {
      await page.emulateMedia({ colorScheme: theme })
      for (const screen of opts.screens) {
        await page.goto(routes[screen])
        await page.waitForLoadState('networkidle')
        if (screen === 'activity-panel') {
          if (viewport === 'phone') await page.getByRole('button', { name: 'Open navigation' }).click()
          await page.getByTestId('activity-panel-toggle').click()
          await page.waitForLoadState('networkidle')
        }
        await page.waitForTimeout(400) // let entrance motion settle
        const path = `${opts.out}/${viewport}-${theme}-${screen}.png`
        await page.screenshot({ path })
        console.log(`SHOT ${path}`)
      }
    }
  }
})
