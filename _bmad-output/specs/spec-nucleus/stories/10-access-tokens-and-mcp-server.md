---
title: 'Access tokens and MCP server'
type: 'feature'
created: '2026-11-28'
status: 'done'
baseline_commit: '908f3f7deeb4d4d680bd647a48dadb4a19552bd6'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Agents can't reach Nucleus at all, yet the product promise (SM-2) is that Claude, Claude Code, Cursor and Codex read and write pages and issues here, attributed and versioned, instead of local Markdown files (CAP-14).

**Approach:**
- **Tokens:** users create, list and revoke named access tokens from the avatar menu.
- **MCP server:** `/mcp` serves MCP over streamable HTTP in stateless mode with the official Go SDK, accepting only `Authorization: Bearer nuc_…`. Each request builds an `agent` actor for the token's user, with its client label from MCP `clientInfo`, falling back to the token name. This switches on the story 9 agent-write versioning.
- **Tools in this story:** `org_list` only, enough to prove connection, auth and attribution. The content tools come in story 11.

## Boundaries & Constraints

**Always:**
- **Tokens** (`instance.db`, AD-3/AD-33/NFR-8):
  - **Storage:** `access_token(id, user_id, name, token_hash (SHA-256), prefix_hint (first 8 chars after "nuc_"), created_at, last_used_at, revoked_at)`.
  - **Format:** a token is `nuc_` followed by 256 random bits (base62/base32, no padding), shown exactly once in the create response. Only its hash is stored.
  - **Names:** 1–80 characters, unique per user among active tokens (case-insensitive).
  - **Commands** (instance file, through `Dispatch`, minimum role: the signed-in user acting on their own tokens; session only, never MCP):
    - `org.CreateAccessToken{tokenId, name}` returns `{id, name, token}`. It is opted out of stored results (`NoStoredResult`), so the secret never reaches `command_results`. The adapter generates the secret and passes only its hash in, like story 5's sessions.
    - `org.RevokeAccessToken{tokenId}` is idempotent.
    - Both are audited (token creation and revocation, FR-71).
  - **Rejection:** a revoked token, a token of a deactivated user, or an unknown token fails with `unauthenticated` on its next request (no cache).
  - **Last use:** `last_used_at` is written through the side-effect sink at most once a minute (AD-30).
  - **Listing:** `GET /api/v1/tokens` returns the user's own tokens (name, prefix hint, created, last used, revoked). Never the secret.
- **MCP endpoint** `/mcp` (AD-18, AD-33):
  - **Transport:** `github.com/modelcontextprotocol/go-sdk` v1.8.0, streamable HTTP, stateless mode, protocol revisions 2025-11-25 and 2026-07-28. Served on the same listener as the UI.
  - **Auth:**
    - Only `Authorization: Bearer nuc_…` is accepted. A token anywhere else (query string, other header, cookie, body) is refused, and session cookies are ignored on `/mcp`.
    - A missing or invalid token gets a bare 401 with `{code:"unauthenticated"}`. It reveals nothing about content, users or orgs, and is not rate-limited by username.
    - `Origin` is validated whenever present: it must equal the server's own origin, or be absent.
  - **Actor:** each request builds `access.AgentActor(user, name, client)`. `client` is read from the request's MCP `clientInfo.name` (from initialize params or the per-request `_meta` the SDK exposes), falling back to the token name. The label is `User (Client)`.
  - **Errors:** tool errors use the AD-18 `{code, message, details}` shape as structured tool results.
  - **The one tool:** `org_list` (read-only). It returns the orgs the user can see, each with its workspaces `{id, name, kbEnabled}` and projects `{id, name, keyPrefix}`. Cursor-paginated with a byte budget (AD-18).
- **Web UI** (EXPERIENCE Access tokens, avatar menu):
  - **Avatar menu:** the rail footer avatar opens it, containing "Access tokens (count)" and Sign out. Sign out moves here from the account menu.
  - **Access tokens screen** (`/settings/tokens`):
    - Create shows the token once, with Copy and the copy "You won't see this token again." It also shows connection snippets for Claude Code (`claude mcp add --transport http nucleus <origin>/mcp --header "Authorization: Bearer <token>"`) and a generic MCP JSON config.
    - A list shows each token's name, prefix hint, created, "Last used {relative}" or "Never used", and Revoke, which asks for confirmation.
    - Revoked tokens are listed dimmed, with no actions.
  - On phone the screen is reached from the same avatar control.
- **Verification:**
  - Go tests drive `/mcp` with the SDK's client over `httptest`: initialize, then `tools/list`, then `org_list`.
  - The manual check is Claude Code connecting to `http://127.0.0.1:7070/mcp` locally. Claude custom connectors, Cursor and Codex need the public HTTPS deploy (story 12) and are checked there.

**Never:** No page or issue tools (story 11), no prompts or Skills, no OAuth (out of v1), no scoped or read-only tokens, and no token creation or revocation over MCP. No permanent-delete or settings tools, ever (AD-14).

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Create token | name "Claude Code" | token shown once with copy; list shows name, prefix, Never used | duplicate active name → `conflict` `name_taken` |
| Secret storage | after create | `instance.db`, logs and `command_results` hold no secret or its fast hash outside `token_hash` | N/A |
| MCP connect | SDK client, valid bearer | initialize OK; `tools/list` returns `org_list`; `org_list` returns the root's orgs | N/A |
| Attribution | clientInfo name "claude-code" | actor label "Vipin (claude-code)"; missing clientInfo → "Vipin (Claude Code)" from token name | N/A |
| No token | `/mcp` without Authorization | 401 `unauthenticated`, empty of detail | N/A |
| Token in URL | `/mcp?token=nuc_…` or `access_token=` | refused 401, even if the token is valid | N/A |
| Session cookie only | browser cookie, no bearer | 401 | N/A |
| Revoke | revoke, then call `/mcp` with it | next request 401; list shows revoked | N/A |
| Bad Origin | `Origin: https://evil.example` | 403 `forbidden` | N/A |
| Last used | two calls a few seconds apart | `last_used_at` set once (≤1/min) | N/A |
| Agent versioning live | (story 11 will add writes) — `org_list` creates no version | no versions | N/A |

</frozen-after-approval>

## Code Map

- `internal/org/org.go`, `commands.go` -- command names, audit kinds, `InstancePort`/`Store` ports. Pattern: `instanceCmd`; `SignIn` shows `NoStoredResult` and a state-dependent `Audit()`; `AuditDetails` must never hold the secret or its hash.
- `internal/org/reader.go` -- `SessionInfo.Actor()` sets `Root`; the token equivalent must too (`access.RoleOn` gives a non-root actor no role, so `org_list` would be empty). `Reader.Orgs`/`Org` serve `org_list`.
- `internal/issues/reader.go` -- `Reader.Projects(ctx, actor, org, ws, cursor, limit)` is cursor-paged by project id.
- `internal/access/access.go` -- `AgentActor`; unchanged.
- `internal/store/sqlite/migrations/instance/`, `org.go` -- next migration `0003`; `TouchSessions`, `userCols`, `fmtTime` patterns. `database/sql` only in this package, tests included.
- `internal/sideeffect/sideeffect.go` -- keyed by session hash only; add token use with the same once-a-minute and requeue rules.
- `internal/adapter/http/api.go` -- `command()` injects `sessionHash`; do the same for token fields. `sameOrigin` compares host only (do not reuse for MCP).
- `internal/adapter/http/server.go` -- `gate` covers `/api/v1/` only; the SPA fallback answers any extensionless path with 200.
- `internal/archtest/arch_test.go` -- `mcp` may import only `pipeline` and domain modules: no `access`, `sideeffect`, `store` or `http`. Pass actor values from `org`; declare a local last-used interface; `main` hands the handler to `http.Config`.
- go-sdk v1.8.0 (`~/go/pkg/mod/github.com/modelcontextprotocol/go-sdk@v1.8.0/mcp`) -- `NewStreamableHTTPHandler(getServer, &StreamableHTTPOptions{Stateless: true})`; `ServerOptions.SupportedProtocolVersions` and `.Capabilities`; `req.ClientInfo()` reads `_meta`, else initialize params. Typed `AddTool` handlers replace structured error content: use the low-level `Server.AddTool` with an explicit input schema. Verify that per-request context values reach handlers (else build the server in `getServer`).
- `web/src/features/kb/KbRail.tsx` (`RailFooter`), `KbLayout.tsx` (renders children only when `kbEnabled || prefix`), `web/src/router.tsx`, `web/src/ui/AppFrame.tsx` (phone: rail is a sheet).
- `web/src/data/client.ts`, `queries.ts` (direct `command()` calls), `history.ts` `relativeTime`; `features/issues/NewProjectDialog.tsx` dialog pattern.
- `internal/adapter/http/api_test.go` `newServer`; `web/e2e/fresh-server.ts`, `kb-helpers.ts` -- test harnesses.

## Tasks & Acceptance

**Execution:**
- [x] `internal/store/sqlite/migrations/instance/0003_tokens.sql`, `internal/store/sqlite/tokens.go` -- `access_token` table (unique hash; unique active `(user_id, name_fold)`), ports, reads, `TouchTokens`.
- [x] `internal/org/tokens.go` (+ `org.go`, `reader.go`) -- token generation and hashing, both commands, token list, resolve-by-raw-token, agent actor.
- [x] `internal/sideeffect/sideeffect.go` -- token last-used effect.
- [x] `internal/adapter/http/api.go`, `server.go` -- secret injection and one-time return, `GET /api/v1/tokens`, mount `/mcp` (setup gate; `/mcp/` and `/.well-known/` answer 404).
- [x] `go.mod`, `internal/adapter/mcp/`, `cmd/nucleus/main.go` -- SDK server, bearer and Origin middleware, client attribution, one log line per tool call (tool, actor id and label, outcome), `org_list`, wiring.
- [x] Go tests beside each package -- every matrix row via the SDK client (both protocol revisions) and raw HTTP; secret absent from `instance.db` bytes and logs; deactivated user; agent actor refused token commands.
- [x] `web/src/data/tokens.ts`, `web/src/features/settings/`, `router.tsx`, `KbRail.tsx`, `KbLayout.tsx` -- queries, avatar menu item with active count, Access tokens screen, vitest.
- [x] `web/e2e/tokens.spec.ts` -- desktop + phone-touch: create, shown once, copy, revoke with confirm; `/mcp` succeeds with the token and fails after revoke.
- [x] `README.md` -- "Connect an agent" with the Claude Code command.

**Acceptance Criteria:**
- Given a token created in the UI, when Claude Code is added with the README command and asked to call `org_list`, then it lists the owner's org (manual check, recorded in Implementation Notes).
- Given a revoked token, when any MCP request uses it, then it is refused and reveals nothing.
- Given the create response was shown, when the screen is left or reloaded, then the secret cannot be seen again anywhere in the UI, query cache or browser storage.
- Given root setup is pending, when `/mcp` is called, then it answers 503 `unavailable`.

## Implementation Notes

**Manual check (2026-11-28), Claude Code 2.1.332:** `nucleus serve` on `127.0.0.1:7070` with a throwaway data dir; token created in the UI.
- The README `claude mcp add` command, run with a temporary `CLAUDE_CONFIG_DIR`, then `claude mcp list`: Connected.
- `claude -p` with `--mcp-config <temp file> --strict-mcp-config` called `org_list` and got the owner's org, workspace and project. Server log: `actor_label` "root (claude-code)", outcome ok.
- After revoking, `claude mcp list` failed with HTTP 401 `{"code":"unauthenticated"}`.
- The token was in neither the server log nor `instance.db*`.

**Beyond the Code Map:**
- `pipeline.UserOnly`: Dispatch refuses agent actors on the token commands (AD-14 actor-kind commands), rather than each handler checking.
- The HTTP adapter now drops every casing of an adapter-owned payload field before setting it. Before this, a client `sessionhash` overrode the adapter's `sessionHash`.
- A token command's `tokenId` that is not a UUIDv7 is left out of the target, so a secret sent as the id is never logged.
- `SettingsFrame` / `KbLayout standalone` render the screen even when the workspace's knowledge base is off.

## Spec Change Log

## Review Triage Log

| # | Finding | Verdict | Route | Evidence |
|---|---|---|---|---|
| BH1 | Same-host reverse proxy breaks /mcp | low | reject | Real only behind a proxy; story 12 serves TLS directly (autocert) and reverse-proxy support is already deferred work. Fix needs new configuration. |
| BH2 | Unknown `a` project in an org_list cursor returns no projects | low | reject | Confirmed: the store subquery yields NULL. Needs a forged cursor; no v0 command removes a project row. Fix adds a lookup. |
| BH3 | Token list accepts a cursor it never returned | low | reject | Confirmed: empty page. Needs a forged cursor, same convention as the project list. Fix adds a lookup. |
| BH4 | A token sent as tool name or client name would be logged | low | reject | Confirmed in `observe`/`toolName`, but only the token holder putting its own token in a name field triggers it. Fix adds redaction. Split rune is replaced by the JSON handler. |
| BH5 | Refused /mcp requests are not logged | low | reject | Confirmed; FR-71 lists no failed token auth and /api refusals are not logged either. Fix adds logging. |
| BH6 | SDK errors discarded; tool call errors all logged as validation | low | reject | Only unknown-tool errors reach that branch in normal use; transport replies are outside the AD-18 tool-error rule. Fix adds a logger and branches. |
| BH7 | Last use recorded for requests the SDK then refuses | low | reject | The token did authenticate; recording it is defensible. Changing it means wrapping the response writer. |
| BH8 | 32 KiB budget excludes the duplicated text content | low | reject | Wire size is about twice the budget, still small. The 32 KiB figure is the stated design for the JSON page. |
| BH9 | org_list re-reads the registry per org; cancellation not propagated | low | reject | Confirmed; negligible at a few organizations. Fix needs a new reader method. |
| BH10 | Access tokens chosen while on that screen breaks focus | medium | patch | Reproduced by the verification-gap layer; `useHeadingFocus` consumes the stale flag after the next create. |
| BH11 | Secret lost if the screen is left mid-create or remounts | low | reject | Requires navigating within a millisecond-scale request, or the org list failing then recovering. The token stays listed and revocable. Fix lifts state or blocks navigation. |
| BH12 | Cancel during an in-flight revoke does not cancel it | low | reject | Window is one fast request; the result is announced and listed. Fix adds busy guards. |
| BH13 | No way to the screen without an organization | low | reject | Without an organization an agent has nothing to reach; the wizard creates one at first run. Fix adds navigation. |
| BH14 | Token names allow invisible characters inside | low | reject | Confirmed; a user would only deceive their own list. Fix adds filtering. |
| BH15 | Show older failure silent; old dates lack a year; Copy stays Copied | low | reject | Confirmed; needs over 100 tokens or a year of age, or is cosmetic. Each fix adds a branch or timer. |
| BH16 | No warning that the token ends up in shell history and plain text | low | patch | README and screen say nothing; one README sentence fixes it. |
| BH17 | Revoke test claims more than it checks | low | patch | Confirmed: it counts rows, never compares revoked_at; one case name is wrong. |
| VG1 | Token lookup store failure untested | medium | patch | Pre-verified: dropping the branch turns a fault into a 401 with no log. |
| VG2 | Logged cause of an internal tool failure untested | low | reject | Pre-verified; diagnostic only, needs new failure scaffolding. |
| VG3 | Credential stripping before the SDK untested | low | reject | Pre-verified; defence in depth beyond the spec, needs a new internal test. |
| VG4 | Sign-out sessionHash spoof protection untested | medium | patch | Pre-verified: reverting the line passes all tests. |
| VG5 | Stored once-a-minute check masked by the sink | low | reject | Pre-verified; worst case is one extra write after a restart, needs a new test. |
| VG6 | NFC normalization of names unpinned | low | patch | Pre-verified; one more case in an existing test. |
| VG7 | Token page size cap untested | low | reject | Pre-verified; single user, needs a new fake-store test. |
| VG8 | Show older paging untested in the web app | low | reject | Pre-verified; needs over 100 tokens and a new two-page fake. |
| VG9 | Clipboard failure fallback untested | medium | patch | Pre-verified; the secret is shown once, so this path matters. |
| VG10 | Plain-shell fallback on org read failure untested | low | reject | Pre-verified; rare failure path, needs a new case. |
| VG11 | New tokenId after editing a lost create untested | medium | patch | Pre-verified: a regression would lose the new secret. |
| VG12 | List refresh after a failed create untested | medium | patch | Pre-verified: a regression would hide a live token. |
| VG13 | Late revoke answer closing another dialog untested | low | reject | Pre-verified; needs cancel mid-request and a deferred fake. |
| VG14 | Refetch on window focus untested | low | reject | Pre-verified; convenience with a reload workaround. |
| VG15 | Focus on re-choosing Access tokens (other finding) | medium | patch | Same defect as BH10. |
| VG16 | Phone sheet stays open when re-choosing the current screen | low | reject | Confirmed by `AppFrame` keying on the pathname, as for any rail link to the open screen. Fix adds a close path. |
| EC1 | Proxy preserving the public Host gets 403 | low | reject | As BH1. |
| EC2 | TLS terminated at a proxy refuses the https Origin | low | reject | As BH1. |
| EC3 | Last use advances on SDK-refused requests | low | reject | As BH7. |
| EC4 | Cursor with unknown or foreign project skips projects | low | reject | As BH2. |
| EC5 | Differently cased or repeated cursor argument accepted | low | reject | Lenient and harmless; fix replaces the decoder. |
| EC6 | Token named U+FFFD loses the label client part | low | reject | Needs a deliberately absurd name; fix adds a guard. |
| EC7 | Foreign token list cursor returns an empty page | low | reject | As BH3. |
| EC8 | Modifier click or re-choosing the screen leaves focus pending | medium | patch | Same defect as BH10; a modifier click selects without navigating. |
| EC9 | Cancel or Escape during revoke | low | reject | As BH12. |
| EC10 | Lost revoke answer leaves the list stale | low | patch | Confirmed: only success invalidates, unlike create. Direct correction. |
| EC11 | Refetch failure after revoke leaves the row active | low | reject | Needs a failure right after a success; fix adds optimistic cache writes. |
| EC12 | Leaving mid-create leaves an unseen token | low | reject | As BH11. |
| EC13 | Org query recovery remounts and drops the secret | low | reject | As BH11. |
| EC14 | Show older failure silent | low | reject | As BH15. |
| EC15 | UI counts a decomposed name before NFC | low | patch | Confirmed in `tokenNameProblem`; direct correction. |

## Design Notes

- **Attribution limit:** in stateless mode only 2026-07-28 requests carry `clientInfo` each time. A 2025-11-25 client sends it only on `initialize`, so its tool calls use the token name (the stated fallback). Client names are trimmed, stripped of control characters, capped at 80 runes.
- **Token:** `nuc_` + unpadded base32 of 32 random bytes; `token_hash` is the hex SHA-256 of the whole string. The adapter overwrites any client-sent `tokenHash`/`prefixHint`.
- **Replays:** a create whose `tokenId` is already the caller's returns `{id, name}` with no `token` (the UI says to revoke it and create another); another user's id is `conflict`. Revoking an unknown or foreign token is `not_found`; a repeat revoke succeeds with no second audit row.
- **Refusals:** any query string containing `nuc_` once decoded, or a `token`/`access_token` parameter, is 401. The 401 body is exactly `{"code":"unauthenticated"}` plus `WWW-Authenticate: Bearer`. `Origin` must match scheme and host (`https` when the connection is TLS).
- **Transport:** supported protocol versions restricted to the two revisions in the intent (older clients negotiate 2025-11-25), body cap 1 MiB, SDK localhost DNS-rebinding protection kept, no `listChanged` capability (no long-lived streams to block shutdown).
- **`org_list`:** `{orgs:[{id,name,workspaces:[{id,name,kbEnabled,projects:[…]}]}], nextCursor?}`, 32 KiB budget, opaque cursor over (org, workspace, project); a split org repeats on the next page; a bad cursor is `validation`.
- **List API:** `{tokens, activeCount, nextCursor?}`, newest first.
- **Screen:** inside the app frame with the rail (the org the menu was opened in, else the first; the plain shell if there is none).

## Verification

**Commands:**
- `make lint && make test` -- expected: clean
- `make build && make e2e` -- expected: token specs pass on desktop and phone-touch

**Manual checks:**
- Claude Code, with a temporary MCP config so the owner's settings stay untouched, calls `org_list` on `http://127.0.0.1:7070/mcp`.
