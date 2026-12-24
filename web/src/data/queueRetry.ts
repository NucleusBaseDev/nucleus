// What an error from the server means for a command, and when a command that
// got no answer is sent again.

import { ApiError } from './client'

const DEFAULT_DELAYS = [500, 1000, 2000, 4000, 8000, 10_000]
const MAX_SERVER_RETRIES = 8

/** Network failures and 5xx are retried with the same commandId; anything else is a rejection. */
export function retryable(err: unknown) {
  return !(err instanceof ApiError) || err.status === 0 || err.status >= 500
}

/**
 * What becomes of a command whose send failed `failures` times before:
 *  - signedOut: the session is gone; it waits until this user is back;
 *  - retry: sent again after a delay;
 *  - failed: the server kept failing; it waits for Retry or Discard;
 *  - refused: the server said no; its handler decides.
 */
export function outcomeOf(err: unknown, failures: number, maxServerRetries = MAX_SERVER_RETRIES): 'signedOut' | 'retry' | 'failed' | 'refused' {
  if (err instanceof ApiError && err.code === 'unauthenticated') return 'signedOut'
  if (!retryable(err)) return 'refused'
  const serverFault = err instanceof ApiError && err.status >= 500
  return serverFault && failures + 1 >= maxServerRetries ? 'failed' : 'retry'
}

/** How often each command failed, and the timer of each that waits to be sent again. */
export class RetryTimers {
  private readonly counts = new Map<string, number>()
  private readonly timers = new Map<string, ReturnType<typeof setTimeout>>()
  private readonly delays: number[]

  constructor(delays?: number[]) {
    this.delays = delays?.length ? delays : DEFAULT_DELAYS
  }

  /** Sends of this command that failed since it was queued or retried by hand. */
  failures(commandId: string) {
    return this.counts.get(commandId) ?? 0
  }

  /** Counts a failure and calls `send` after the delay that follows it. */
  schedule(commandId: string, send: () => void) {
    const n = this.failures(commandId)
    this.counts.set(commandId, n + 1)
    const delay = this.delays[Math.min(n, this.delays.length - 1)]
    this.timers.set(
      commandId,
      setTimeout(() => {
        this.timers.delete(commandId)
        send()
      }, delay),
    )
  }

  /** Stops waiting; the failures still count. */
  cancel(commandId: string) {
    clearTimeout(this.timers.get(commandId))
    this.timers.delete(commandId)
  }

  forgetFailures(commandId: string) {
    this.counts.delete(commandId)
  }

  reset() {
    for (const t of this.timers.values()) clearTimeout(t)
    this.timers.clear()
    this.counts.clear()
  }
}
