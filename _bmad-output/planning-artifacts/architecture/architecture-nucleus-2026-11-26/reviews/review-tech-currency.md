---
review: tech-currency
target: ../ARCHITECTURE-SPINE.md
date: 2026-11-26
method: live registry/proxy queries, two compiled Go spikes, one built web scaffold, source inspection of pinned modules, web search
---

# Tech-currency review: Nucleus v1 architecture spine

## Verdict

The Stack table is current. All 18 pinned versions match the npm registry, the Go module proxy and go.dev/dl today. Every named technology still exists and does what the spine needs; I checked this by compiling and running code, not only from docs. Two decisions are still open or unpinned and should be closed in the spine: TypeScript 7 vs 6 and the MCP protocol revision. The rest are low-severity gaps.

Scratch evidence lives in `/private/tmp/claude-502/-Users-vkarade-work-nucleus-claude/1f27003c-7198-4f7c-8b13-4885753b480e/scratchpad/` (`spike/`, `mcpspike/`, `web/`).

## Version check (all match)

| Item | Spine | Live today | Evidence |
|---|---|---|---|
| Go | 1.27.4 | go1.27.4 (stable), go1.26.11 | `curl -s 'https://go.dev/dl/?mode=json'` |
| modernc.org/sqlite | v1.63.0 | v1.63.0 (2026-11-22) | `go list -m -json modernc.org/sqlite@latest` |
| modelcontextprotocol/go-sdk | v1.8.0 | v1.8.0 (2026-09-04); v1.9.0-pre.1 is pre-release | `go list -m -versions` |
| yuin/goldmark | v1.8.7 | v1.8.7 (2026-10-30) | same |
| golang.org/x/crypto | v0.59.0 | v0.59.0 (2026-11-11) | same |
| certmagic (rejected) | v0.25.6 | v0.25.6 | same |
| react / react-dom | 19.3.1 | 19.3.1 | `npm view react version` |
| vite | 8.4.0 | 8.4.0 (published 2026-11-26T10:59Z, today) | `npm view vite time` |
| typescript | 7.0.2 | 7.0.2 latest; 6.0.3 last 6.x | `npm view typescript dist-tags` |
| @tiptap/core, react, pm | 3.35.0 | 3.35.0 | npm |
| @tanstack/react-query | 5.108.4 | 5.108.4 | npm |
| @tanstack/react-router | 1.170.46 | 1.170.46 | npm |
| idb | 8.0.4 | 8.0.4 | npm |
| radix-ui | 1.8.1 | 1.8.1 | npm |
| motion | 14.14.0 | 14.14.0 | npm |
| vite-plugin-pwa | 2.0.0 | 2.0.0 (2026-10-03) | npm, GitHub release v2.0.0 |
| vitest | 5.1.2 | 5.1.2 | npm |
| @playwright/test | 1.65.1 | 1.65.1 | npm |

## Fit checks (verified)

- **modernc.org/sqlite v1.63.0** (bundles SQLite 3.54.1)
  - **FTS5:** on by default. `SQLITE_ENABLE_FTS5` is defined in `lib/sqlite_{linux_amd64,linux_arm64,darwin_arm64}.go`. The spike created an FTS5 table and a MATCH returned 1 row under `CGO_ENABLED=0`.
  - **Build targets:** `CGO_ENABLED=0` builds succeeded for linux/amd64 (static ELF), linux/arm64 (static ELF) and darwin/arm64 (Mach-O).
  - **Backup:** the online backup API is exposed as `(*conn).NewBackup(dstUri)` and `NewRestore(srcUri)` (`conn.go:1436,1450`), reached through `sql.Conn.Raw`. The spike ran `Step(-1)` then `Finish()` and produced a 24 KB copy. `VACUUM INTO` also works.
  - **Fit:** AD-21 fits. The memlog assumption "verify FTS5 in first spike" is now confirmed and can be closed.
- **go-sdk v1.8.0**
  - **Transport:** streamable HTTP is supported through `mcp.NewStreamableHTTPHandler(getServer, &StreamableHTTPOptions{Stateless: bool})`.
  - **Per-request auth and client name:** a tool handler reads `req.Extra.Header.Get("Authorization")`, `req.Extra.TokenInfo`, and `req.ClientInfo().Name`. `auth.RequireBearerToken(verifier, nil)` returns 401 when no token is sent.
  - **Spike result:** in both stateless and stateful mode it printed `client=Claude Code auth=Bearer secret123 user=u1`, and a request without a token got `401 no bearer token`.
  - **Fit:** AD-18 fits.
- **x/crypto/acme/autocert**
  - **Maintained:** the last `acme/` commits are 2026-11-11 (pebble bump), 2026-10-05 (ACME profiles draft) and 2026-09-18 (standards-compliant finalization), per `gh api repos/golang/crypto/commits?path=acme`.
  - **Challenges:** TLS-ALPN-01 comes from `Manager.TLSConfig()`, which adds `acme.ALPNProto`. HTTP-01 comes from `Manager.HTTPHandler(fallback)`.
  - **Renewal:** renewal runs in-process on a `time.AfterFunc` timer, so no restart is needed. With `RenewBefore` unset, it renews at min(30 days, 1/3 of the certificate's lifetime) (`renewal.go:146`).
  - **Fit:** the spine's `:443` autocert plus `:80` ACME/redirect setup fits.
- **TipTap 3.35.0:** `@tiptap/react` peers allow `react ^17 || ^18 || ^19` and pin `@tiptap/pm 3.35.0`. It installed against React 19.3.1, and `useEditor` + `EditorContent` + `@tiptap/pm/state` compiled.
- **TanStack Router 1.170.46:** typed search through `validateSearch` works. Assigning `search.sort` to `number` fails with TS2322, and `navigate({ search: p => ... })` type-checks. The peer is `react >=18 || >=19`.
- **TanStack Query 5.108.4:** `setQueryData` and `invalidateQueries({ predicate: (query) => boolean })` both exist and compiled. The peer is `react ^18 || ^19`. AD-16 fits.
- **vite-plugin-pwa 2.0.0:** the peer is `vite ... || ^8.0.0`, and the 2.0.0 release adds assets-generator ^2. A `vite build` on Vite 8.4.0 (rolldown) produced `sw.js` and `manifest.webmanifest` with `PWA v2.0.0 generateSW`.
- **radix-ui 1.8.1:** this is the official unified package (repo `radix-ui/primitives`), exporting `.` and `./*`. `import { Dialog } from 'radix-ui'` compiled.
- **motion 14.14.0:** repo `motiondivision/motion`, imported from `motion/react` (`useReducedMotion` compiled). It depends on `framer-motion@14.14.0` internally; `framer-motion` is still published but `motion` is the right name.
- **Full web build:** create-vite 9.4.0 `template-react-ts` plus the whole web stack ran `npm run build` (`tsc -b && vite build`) cleanly under TypeScript 7.0.2.

## Findings

### F1 — MEDIUM — TypeScript 7 vs 6 is left open, and the trigger is mis-stated

- **Item:** Stack row "TypeScript 7.0.2 (latest 6.x if lint tooling rejects 7 at scaffold)".
- **Evidence:**
  - The create-vite 9.4.0 `template-react-ts/package.json` ships `"typescript": "~7.0.2"` and `"lint": "oxlint"` (oxlint ^1.94.0, now 1.95.0). It ships no ESLint or typescript-eslint, so the template's own lint does not reject TS 7.
  - `typescript-eslint@8.74.0` (latest) has `peerDependencies.typescript: ">=4.8.4 <6.1.0"`. `npm install -D typescript-eslint@8.74.0 eslint@10` in the scaffold fails with `ERESOLVE ... Found: typescript@7.0.2 ... peer typescript@">=4.8.4 <6.1.0"`.
  - TS 7 (Corsa) does not ship the old Strada compiler API (https://devblogs.microsoft.com/typescript/announcing-typescript-7-0-beta/), so anything built on `typescript` as a library (typescript-eslint, ts-morph, ts-jest) breaks. Tracker: https://github.com/typescript-eslint/typescript-eslint/issues/12518.
- **Fix:** decide now. Recommended: TypeScript 7.0.2 with the template's oxlint, plus oxlint type-aware rules via tsgolint (stable since 2026-07, https://oxc.rs/blog/2026-07-22-type-aware-linting-stable), and a Convention line "no tooling that depends on the TypeScript compiler API". Alternative: if ESLint plugins are required (for example jsx-a11y or react-hooks via ESLint), pin TypeScript 6.0.3.

### F2 — MEDIUM — MCP protocol revision not pinned; clientInfo semantics differ by revision

- **Item:** AD-18 (MCP over streamable HTTP; agent label from `clientInfo.name`).
- **Evidence:**
  - go-sdk v1.8.0 negotiates `2026-07-28` as latest and `2025-11-25` as the older one (`mcp/shared.go:50-52`).
  - Under 2026-07-28 (SEP-2575), client info moves into each request's `_meta` (`io.modelcontextprotocol/clientInfo`). The initialize handshake is optional, and SSE resumability is removed (`shared.go` comment on `CloseSSEStream`). `ServerRequest.ClientInfo()` reads `_meta` first and falls back to the session's `InitializeParams` (`shared.go:688`).
  - Neither the spine nor the memlog records which revision is targeted, or whether the handler runs Stateless.
- **Fix:**
  - Add the line "MCP protocol revisions 2025-11-25 and 2026-07-28 (as negotiated by go-sdk v1.8.0)" to the Stack.
  - In AD-18, state that the label comes from `req.ClientInfo()` on each request and is never cached per session.
  - Choose `StreamableHTTPOptions.Stateless: true`. It fits the one-binary, request-scoped `Actor` model (AD-4), and the spike shows it works with bearer auth and clientInfo.

### F3 — LOW — Source of UUIDv7 is not named (server and browser)

- **Item:** Conventions "UUIDv7 everywhere"; AD-13 client-generated ids.
- **Evidence:**
  - Go 1.27 adds a standard-library `uuid` package with `func NewV7() UUID` (https://go.dev/doc/go1.27, https://pkg.go.dev/uuid).
  - The browser has no native v7 (`crypto.randomUUID` is v4). The npm `uuid` package is at 14.0.3 (2026-10-10) and provides v7.
- **Fix:** add the Stack rows "Go stdlib `uuid` (Go 1.27)" and "uuid 14.0.3 (browser, v7)". Otherwise stories may pull in google/uuid or hand-roll ids.

### F4 — LOW — autocert has no ARI support and no profile selection; certificate lifetimes are shrinking

- **Item:** HTTPS through autocert (memlog decision; Structural Seed).
- **Evidence:**
  - Let's Encrypt lifetimes drop to 64 days on 2027-02-10 and to 45 days on 2028-02-16. Let's Encrypt recommends ARI, or renewal at about 2/3 of the lifetime for clients without ARI (https://letsencrypt.org/2025/12/02/from-90-to-45.html, https://letsencrypt.org/docs/cert-lifetimes/).
  - `grep RenewalInfo` in x/crypto v0.59.0 `acme/` finds nothing, and `autocert.Manager` has no profile field (the `acme` client supports profiles).
  - Default autocert renewal is min(30d, lifetime/3). That is earlier than 2/3 of the lifetime, so it remains compliant.
- **Fix:** keep autocert and leave `RenewBefore` unset, so the 1/3-lifetime rule adapts on its own. Record in the spine that ARI and short-lived profiles are not supported. Name certmagic (which has ARI) as the swap if a CA-initiated mass revocation becomes a concern. No v1 change is needed.

### F5 — LOW — Vite 8.4.0 and its rolldown 1.3.4 are hours old

- **Item:** Stack row "Vite 8.4.0".
- **Evidence:**
  - `npm view vite time` shows 8.4.0 published 2026-11-26T10:59Z. Its dependency `rolldown ~1.3.2` resolved to 1.3.4, published 13:39Z.
  - My first `npm install` at 13:42Z failed with `E404 rolldown-1.3.4.tgz` (CDN propagation). The retry minutes later succeeded and the build was clean.
- **Fix:** commit `package-lock.json` at scaffold. Optionally pin `vite` exactly (no caret) and re-check for an 8.4.x patch in the first week. No version change is needed.

### F6 — LOW — Go toolchain directive and macOS floor not stated

- **Item:** Stack row "Go 1.27.4"; build target darwin/arm64.
- **Evidence:**
  - The local machine has `go version go1.26.1`, and a fresh `go mod init` wrote `go 1.26.0`. The stdlib `uuid` package (F3) needs 1.27.
  - Go 1.27 requires macOS 13 Ventura or later (https://go.dev/doc/go1.27).
- **Fix:** have the scaffold story write `go 1.27.4` (or `go 1.27` plus `toolchain go1.27.4`) in `go.mod`. Add "macOS 13+" to the build-target row.

### F7 — LOW — Packages the stack will need but does not pin

- **Item:** Stack table.
- **Evidence:**
  - TipTap needs extensions: `@tiptap/starter-kit` 3.35.0 or the individual `@tiptap/extension-*` packages. The spine lists only core, react and pm.
  - File-based routing needs `@tanstack/router-plugin`, which is at 1.169.0 and versioned separately from react-router 1.170.46. Without it, routing is code-based, which is what the spike used.
  - The template's lint tool is `oxlint` 1.95.0.
- **Fix:** add rows for `@tiptap/starter-kit` (or the chosen extensions) and `oxlint`. Either add `@tanstack/router-plugin` or state "code-based route tree".

### F8 — INFO — vite-plugin-pwa long-term direction

- **Item:** Stack row "vite-plugin-pwa 2.0.0".
- **Evidence:**
  - 2.0.0 is real and works with Vite 8 (see Fit checks). Its changelog is small: the assets-generator ^2 peer.
  - A web result cites a vite-pwa issue planning a split into `@vite-pwa/core` with `vite-plugin-pwa` frozen in maintenance mode. `npm view @vite-pwa/core` returns 404 today, so this is unconfirmed and nothing has shipped.
- **Fix:** none now. Watch the item; PWA is a single config file, so a later swap is cheap.

### F9 — INFO — The backup API is a driver-specific call

- **Item:** AD-21 "SQLite backup-API snapshot".
- **Evidence:** modernc exposes backup only through `sql.Conn.Raw` and a type assertion to `NewBackup(string) (*sqlite.Backup, error)`. It is not part of `database/sql`.
- **Fix:** none beyond the existing convention. Keep it in `store/sqlite` behind the backup port. `VACUUM INTO` is a portable fallback that is also verified.

## What the memlog `version` entry got right

All 18 versions recorded on 2026-11-26 match the live registries. The two rejections still hold: TanStack DB is still RC and certmagic is v0.25.6. No pinned package is deprecated or renamed. `radix-ui` and `motion` are the current canonical names.
