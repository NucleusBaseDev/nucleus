// Access tokens (story 10): the signed-in user's list, create and revoke.
// A new token's secret is returned to the caller only. It never enters the
// query cache, the command queue or browser storage, so these commands are
// sent directly (not through useMutation or the outbox).

import { infiniteQueryOptions, useInfiniteQuery, type QueryClient } from '@tanstack/react-query'
import { ApiError, command, getTokens } from './client'

export const tokensKey = ['tokens'] as const

export const tokensQuery = infiniteQueryOptions({
  queryKey: tokensKey,
  queryFn: ({ pageParam, signal }) => getTokens(pageParam || undefined, signal),
  initialPageParam: '',
  getNextPageParam: (last) => last.nextCursor,
})

export const useTokens = () =>
  useInfiniteQuery({
    ...tokensQuery,
    // "Last used" changes while the user sets up a client in another window.
    refetchOnWindowFocus: true,
  })

/** How many of the user's tokens are active; undefined until known. */
export const useActiveTokenCount = () =>
  useInfiniteQuery({ ...tokensQuery, staleTime: 30_000, select: (d) => d.pages[0]?.activeCount }).data

/** `token` is absent when this tokenId was created before: its secret can't be shown again. */
export type CreatedToken = { id: string; name: string; token?: string }

/** org.CreateAccessToken with a client-generated tokenId; pass the same one to retry. */
export async function createToken(qc: QueryClient, tokenId: string, name: string): Promise<CreatedToken> {
  try {
    const { result } = await command<CreatedToken>('org.CreateAccessToken', { tokenId, name })
    return result
  } finally {
    // Also after a failure: the server may have created it before the answer was lost.
    void qc.invalidateQueries({ queryKey: tokensKey })
  }
}

/** org.RevokeAccessToken: idempotent. Resolves once the list shows it. */
export async function revokeToken(qc: QueryClient, tokenId: string) {
  const refresh = () => qc.invalidateQueries({ queryKey: tokensKey })
  try {
    await command('org.RevokeAccessToken', { tokenId })
  } catch (err) {
    // The server may have revoked it before the answer was lost. Not awaited: the error shows at once.
    void refresh()
    throw err
  }
  await refresh()
}

/** Whether a failed create may have reached the server, so a retry must reuse its tokenId. */
export const mayHaveCreated = (err: unknown) => !(err instanceof ApiError) || err.code === 'unavailable'

/** UI copy for a refused token command. */
export function tokenErrorCopy(err: unknown): string {
  const reason = err instanceof ApiError ? err.details?.reason : undefined
  switch (reason) {
    case 'name_taken':
      return 'You already have an active token with that name.'
    case 'name_empty':
      return 'Give the token a name.'
    case 'name_long':
      return 'Names can be up to 80 characters.'
    case 'name_control':
      return 'That name has a character that can’t be used.'
  }
  return mayHaveCreated(err) ? 'Nucleus couldn’t be reached. Try again.' : 'That didn’t work. Try again.'
}

/** The name problem to show before sending, or null. */
export function tokenNameProblem(name: string): string | null {
  // Counted as the server counts it: after NFC normalization.
  const n = [...name.normalize('NFC').trim()].length
  if (n === 0) return 'Give the token a name.'
  return n > 80 ? 'Names can be up to 80 characters.' : null
}

// ---- connection snippets ----------------------------------------------------

/** The command that adds this server to Claude Code. */
export const claudeCodeCommand = (origin: string, token: string) =>
  `claude mcp add --transport http nucleus ${origin}/mcp --header "Authorization: Bearer ${token}"`

/** The generic MCP client configuration for this server. */
export const mcpJsonConfig = (origin: string, token: string) =>
  JSON.stringify({ mcpServers: { nucleus: { type: 'http', url: `${origin}/mcp`, headers: { Authorization: `Bearer ${token}` } } } }, null, 2)
