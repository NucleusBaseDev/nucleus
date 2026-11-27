import { request, type FullConfig } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { E2E_ROOT_PASSWORD } from '../playwright.config.ts'

/** Signs root in on the shared server and saves the session cookie for every spec. */
export default async function globalSetup(config: FullConfig) {
  const { baseURL, storageState } = config.projects[0].use
  const ctx = await request.newContext({ baseURL })
  const res = await ctx.post('/api/v1/cmd/org.SignIn', {
    data: { commandId: uuidv7(), payload: { username: 'root', password: E2E_ROOT_PASSWORD } },
  })
  if (!res.ok()) throw new Error(`e2e sign-in failed: ${res.status()} ${await res.text()}`)
  await ctx.storageState({ path: storageState as string })
  await ctx.dispose()
}
