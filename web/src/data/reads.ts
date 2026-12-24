// What the reads of issues and pages have in common.

import { ApiError } from './client'
import type { CommandQueue } from './queue'

/** Resolves once the stored, unsent edits are known, or after 3 seconds: a read must not hide them. */
export function storedEditsKnown(queue: CommandQueue): Promise<unknown> {
  return Promise.race([queue.loaded, new Promise((r) => setTimeout(r, 3000))])
}

/** Reads again once after a network or server error; a refusal (4xx) is an answer. */
export function retryOnce(failures: number, err: Error): boolean {
  return !(err instanceof ApiError && err.status > 0 && err.status < 500) && failures < 1
}
