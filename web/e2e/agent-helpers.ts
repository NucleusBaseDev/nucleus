import { expect, type APIRequestContext } from '@playwright/test'
import { v7 as uuidv7 } from 'uuid'
import { cmd, uniq } from './kb-helpers.ts'

export type Agent = (tool: string, args: object) => Promise<Record<string, unknown>>

/** An agent of the signed-in user, from the client "Claude Code": calls MCP tools with a token of its own. */
export async function agentOf(request: APIRequestContext, base = ''): Promise<Agent> {
  const { token } = await cmd<{ token: string }>(request, 'org.CreateAccessToken', { tokenId: uuidv7(), name: uniq('Agent') }, base)
  return async (tool, args) => {
    const res = await request.post(`${base}/mcp`, {
      headers: {
        Authorization: `Bearer ${token}`,
        Accept: 'application/json, text/event-stream',
        'MCP-Protocol-Version': '2026-07-28',
        'Mcp-Method': 'tools/call',
        'Mcp-Name': tool,
      },
      data: {
        jsonrpc: '2.0', id: 1, method: 'tools/call',
        params: {
          name: tool, arguments: args,
          _meta: {
            'io.modelcontextprotocol/protocolVersion': '2026-07-28',
            'io.modelcontextprotocol/clientCapabilities': {},
            'io.modelcontextprotocol/clientInfo': { name: 'Claude Code', version: '1' },
          },
        },
      },
    })
    const text = await res.text()
    const json = text.startsWith('{') ? text : text.split('\n').find((l) => l.startsWith('data: '))!.slice('data: '.length)
    const { result } = JSON.parse(json) as { result: { isError?: boolean; structuredContent: Record<string, unknown> } }
    expect(result.isError ?? false, `${tool}: ${text}`).toBe(false)
    return result.structuredContent
  }
}
