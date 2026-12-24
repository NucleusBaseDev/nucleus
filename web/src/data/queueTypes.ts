// What the command queue is given: the transport, the handlers of each
// command, and the commands themselves.

import type { ApiError } from './client'
import type { Outbox, OutboxEntry } from './outbox'
import type { TabLocks } from './tabLocks'

/** Sends one command; rejects with ApiError. */
export type Transport = (name: string, payload: Record<string, unknown>, commandId: string, opts: { keepalive: boolean }) => Promise<unknown>

/** What a command name does around the queue. Every hook is optional. */
export interface CommandHandler {
  /** The payload to send, computed once at first send (content writes add their base here). */
  prepare?(e: OutboxEntry): Record<string, unknown>
  /** Applies the optimistic change; idempotent. Returns what it replaced (kept as `prev` on first apply). */
  apply?(e: OutboxEntry): unknown
  /** The server acknowledged the command. */
  acked?(e: OutboxEntry, result: unknown): void
  /** The server refused the command (not a network or 5xx failure). */
  rejected?(e: OutboxEntry, err: ApiError, isCurrent: () => boolean): void | Promise<void>
  /** A failed create, or a command depending on it, was discarded. */
  discarded?(e: OutboxEntry): void
  /** The server kept failing (5xx): the command stays as failed (Retry or Discard). */
  failed?(e: OutboxEntry, err: ApiError): void
}

export interface EnqueueInput {
  orgId: string
  name: string
  target: string
  deps?: string[]
  lane?: string
  coalesce?: string
  payload: Record<string, unknown>
  baseHint?: number
  create?: boolean
  meta?: OutboxEntry['meta']
  /** Send with keepalive (the tab is closing). */
  keepalive?: boolean
}

export interface QueueOptions {
  transport: Transport
  outbox: Outbox
  /** This tab: it sends and deletes only its own commands. */
  tabId: string
  /** Tab liveness; without it this tab adopts every stored command (one tab). */
  locks?: TabLocks
  /** Backoff before each retry, in ms; the last value repeats. */
  retryDelays?: number[]
  /** After this many 5xx answers a command fails (Retry or Discard). */
  maxServerRetries?: number
  /** How often to adopt commands of closed tabs, in ms. */
  adoptEvery?: number
}
