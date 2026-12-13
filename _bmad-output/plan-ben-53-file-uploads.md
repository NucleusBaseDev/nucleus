---
title: 'BEN-53, FEN-81, FEN-82: store and serve uploaded files; images and attachments in the editor'
type: feature
ticket: ''
created: '2026-12-13'
status: in-progress
baseline_revision: '5a58e377beda76eb424eef60d63112fe842b043a'
route: full
route_source: auto
risk: high
review: ''
review_source: ''
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context:
  - AGENTS.md
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
warnings: [multiple-goals, oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** BEN-53, FEN-81, FEN-82; PRD FR-25, FR-26, FR-27, FR-29; AD-1, AD-3, AD-20, AD-21, AD-25, AD-26, AD-35

**Problem:** Images and attachments render only as placeholders: there is no `files` module, no upload or serving endpoint, no `upload_limit` setting, and backup copies an org's whole `files/` folder instead of the blobs its snapshot references.

**Approach:** Add the `internal/files` domain module (content-addressed blobs + an org-file `file` row per upload, owned by a page or issue), an HTTP upload/serve/metadata API and an MCP `file_upload` tool, both going through one upload path that enforces the instance `upload_limit` (default 25 MB, instance only, editable in Settings) while streaming. Serving checks the referencing item with `access`. A scheduled cleanup removes blobs unreferenced for 24 h; backup copies only referenced blobs. The editor uploads images and attachments (slash menu, paste, drop), shows them, and downloads attachments.

## Boundaries & Constraints

**Always:**
- Every write goes through `Dispatch` (AD-1); blob is written to a temp name, fsynced, renamed to `<sha256>` before its row commits (AD-20).
- Upload needs Editor on the live owning item; the actor's access is checked before any byte is written to disk.
- Serving: actor can read the item named in the request, the item is live, and the item references the file (its own upload, or its current content, a retained version, or, for an issue, a comment body mentions the file id). Otherwise `not_found`. Always `X-Content-Type-Options: nosniff`. Only PNG, JPEG, GIF, WebP, AVIF (by sniffed bytes, never the declared type) are served inline with their type; everything else, SVG included, as `application/octet-stream` with `Content-Disposition: attachment`.
- Video files are refused (`validation`, details `reason: video`) by declared type `video/*`, by extension, or by sniffed type.
- Over-limit uploads are refused `too_large` with details `{limit}` (bytes), checked from Content-Length first and enforced while streaming.
- UI keeps DESIGN.md tokens; copy from EXPERIENCE.md ("Videos can't be uploaded. Paste a link instead." / "This file is over the {limit} upload limit.").
- Respect `internal/archtest` (files is already mapped as a domain node).

**Never:**
- No commit, push, deploy, or issue status change.
- No page templates, Home folder purpose, paste-as-Markdown or Mermaid work (later builds in this checkout).
- No theme image uploads, no MCP download tool, no bearer-token auth on `/files`.
- Don't relax `doc` image src validation for stored content; don't fetch external images on the server (AD-35).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| FR-25 | Image upload (HTTP) | Editor POSTs a PNG to a page | 200 `{file:{id,name,size,contentType:"image/png",ref:"nucleus://file/<id>"}}`; blob at `orgs/<org>/files/<sha256>` | — |
| FR-27 | Attachment (MCP) | `file_upload` base64 PDF, `key` of an issue | returns `nucleus://file/<id>`; `issue_update_description` with `:::attachment{id=<id>}` keeps it | — |
| AD-20a | Too large (streamed, no Content-Length) | body > limit | `too_large`, details `limit`; temp file removed, no row | no partial blob |
| AD-20b | Video | `clip.mp4` or `video/*` | `validation` reason `video` | nothing written |
| AD-20c | Serve raster | GET image with readable referencing page | inline `image/png`, nosniff | — |
| AD-20d | Serve SVG / other | GET svg or pdf | `application/octet-stream`, `Content-Disposition: attachment`, nosniff | — |
| AD-4 | No access | user without role on the page; or item that doesn't reference the file | 404 `not_found`, names nothing | — |
| AD-20e | Cleanup | file referenced only by a retained version / trashed page | kept; unreferenced everywhere for > 24 h → row and blob deleted | idempotent |
| AD-21 | Backup | referenced blob missing on disk | backup fails, partial set removed | message names the file |
| FR-27b | Client pre-check | file > limit | UI message with limit, no request sent | — |
| FR-25b | Pasted https image URL | `https://x/y.png` alone in an empty paragraph | image block, `referrerpolicy=no-referrer` | `http://x/y.png` stays a link |

</intent-contract>

## Code Map

- `internal/archtest/arch_test.go` -- `internal/files` already a domain node; add a `forbiddenModuleEdges` entry: files imports none of org, kb, issues, links, history.
- `internal/links/{links.go,reader.go,derive.go}` -- template for a domain module: command names, `Port` via `tx.Port(key)`, `Reader` over a `Store`, access checks with `access.CanRead`.
- `internal/pipeline/{command.go,registry.go}` -- `Command` interface, `pipeline.Register(name, minRole, handler)`.
- `internal/org/auth.go:50` `PrepareNewPassword` -- pattern for adapter-prepared values in ctx (use it for the verified blob so `files.CreateFile` via `/api/v1/cmd` without an upload is `validation`).
- `internal/store/sqlite/ports.go` `RegisterPort`; `manager.go:99-110` org paths and `files/` dir; `history.go:260` `PruneVersions` + `eachOrgWrite` (template for the cleanup job); `migrations/org/` (next is `0019`).
- `internal/store/sqlite/backup.go:145` -- replace `copyTree(.../files)` with copying the shas listed in the snapshot's `file` table (none if the table is absent), each verified (`copyFile(..., want=sha)`), missing → error. Restore already accepts `orgs/<id>/files/<x>`.
- `cmd/nucleus/main.go:317,346,403` -- wire `sqlite.NewFilesStore`, `files.NewReader`, the uploader into HTTP and MCP configs; register job `cleanup_files` (hourly, grace 24 h).
- `internal/settings/keys.go` -- declare `KeyUploadLimit = "upload_limit"`: instance only, integer megabytes 1..1024, default 25; helper `UploadLimitBytes(Effective) int64` (MB × 1,048,576).
- `internal/doc/replace.go:96-110` + `markdown_in.go:26` -- add optional `FileResolver{ KnownFile(id string) bool }`; an attachment not in old is kept when the resolver knows it. `internal/kb/markdown.go` and `internal/issues/markdown.go` refs implement it through a new port method returning the file's owner; known = file exists in the org and the actor can read its owner item.
- `internal/adapter/http/api.go:92` routes, `:762` command handler (session + CSRF pattern), `server.go:240-257` mux, `server.go:280` CSP.
- `internal/adapter/mcp/{tools.go,issues.go:466,kb.go:258,mcp.go:72}` -- `add(...)`, `dispatch`, `issueByKey`; raise `maxBody` to 48 MiB for base64 uploads.
- `internal/adapter/mcp/matrix_test.go:1187` -- every new command, GET route and tool needs a matrix entry.
- `web/src/editor/nodes/{ImageView,AttachmentView}.tsx`, `schema/media.ts`, `schema/model.ts:143 imageSource`, `slash.ts` (SlashItem, `needsLinks` pattern), `links.ts` (host-supplied context pattern), `Editor.tsx` (props, picker positioning), `editor.css:831`.
- `web/src/data/client.ts` (`getJSON`, `command`, CSRF, `ApiError`), `data/settings.ts`; hosts `features/kb/PageScreen.tsx:284`, `features/issues/IssueScreen.tsx:953`, `features/issues/Timeline.tsx:163,222`, `features/history/VersionPreview.tsx`.
- `web/src/features/settings/LevelSettingsScreen.tsx:50,260` -- copy table and per-type controls.
- `web/vite.config.ts:8` -- add `/files` to the dev proxy.
- `web/e2e/{comments.spec.ts,kb-helpers.ts,fresh-server.ts}` -- MCP call helper, `cmd`, fresh server; specs fail on CSP violations.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/store/sqlite/migrations/org/0019_files.sql` -- table `file(file_id PK, org_id, sha256, name, content_type, size, item_kind CHECK page|issue, item_id, created_by, created_at, unreferenced_since NULL)`, indexes on sha256 and (item_kind,item_id).
- [ ] `internal/settings/keys.go` (+ test) -- `upload_limit` def and bytes helper.
- [ ] `internal/files/` -- `files.go` (types, `CmdCreateFile = "files.CreateFile"`, `Store`/`Port`/`BlobStore` interfaces, `IsRaster`, `IsVideo`, `CleanName`), `commands.go` (`CreateFile`: org file, target = item, RoleEditor, no history/inverse/audit; handler requires the ctx-prepared blob, checks item live and blob present, inserts row, returns `File`), `upload.go` (`Uploader.Upload(ctx, d, actor, orgID, item, name, declaredType, contentLength, body)`: access pre-check, video check, limit, `PutBlob`, sniff, dispatch), `reader.go` (`Open`/`Meta` with the serving rule), tests.
- [ ] `internal/store/sqlite/files.go` (+ tests) -- port, `PutBlob` (temp in `files/`, hash, limit, fsync, rename, dir fsync), `OpenBlob`, reference query, `Manager.CleanupFiles(ctx, now, grace)` (Go-side scan of page.content, issue.description, version content, comment.body for `nucleus://file/<uuid>` and `"fileId":"<uuid>"`; set/clear `unreferenced_since`; delete rows past grace; delete blobs no row names; delete orphan blobs and `.tmp-*` older than grace).
- [ ] `internal/store/sqlite/backup.go` (+ `backup_test.go`) -- referenced blobs only; missing fails; restore round trip.
- [ ] `internal/doc/{markdown_in.go,replace.go}` (+ test), `internal/kb/markdown.go`, `internal/issues/markdown.go`, their ports and store impls -- `FileResolver`.
- [ ] `internal/adapter/http/files.go` (+ tests) -- `POST /api/v1/o/{orgId}/files?page=|issue=&name=` (raw body, session + CSRF), `GET /api/v1/o/{orgId}/files/{fileId}?page=|issue=` (metadata), `GET /api/v1/upload-limit` (`{limit}` bytes, any signed-in user), `GET /files/{orgId}/{fileId}?page=|issue=` (session; `http.ServeContent`; nosniff; `Content-Security-Policy: default-src 'none'; sandbox`; `Cache-Control: private, max-age=300`; disposition via `mime.FormatMediaType`).
- [ ] `internal/adapter/mcp/files.go` (+ tests, matrix entries) -- `file_upload(orgId, pageId | key, name, contentBase64, contentType?)` → `{id, name, size, contentType, ref}`; description states the limit, video refusal and how to reference (`![alt](nucleus://file/<id>)`, `:::attachment{id=<id>}`); update `markdownHelp`.
- [ ] `cmd/nucleus/main.go` -- wiring and `cleanup_files` job.
- [ ] `web/src/data/files.ts` (+ test) -- `uploadFile`, `fileUrl`, `useFileMeta`, `useUploadLimit`, `formatBytes`, `isVideoFile`, error-to-copy mapping.
- [ ] `web/src/editor/files.ts`, `nodes/ImageView.tsx`, `nodes/AttachmentView.tsx`, `schema/media.ts`, `slash.ts`, `Editor.tsx`, `editor.css` (+ vitest) -- `EditorFiles` context (`url`, `useFile`, `upload`, `limit`); slash items Image and File (only with files); paste/drop of files; pasted lone https image URL → image; inline refusal message near the caret, also announced; attachment card with name, mono size · type, Download link.
- [ ] Hosts (`PageScreen`, `IssueScreen`, `Timeline`, `VersionPreview`) -- supply `files` for their item.
- [ ] `LevelSettingsScreen.tsx` -- `upload_limit` copy and a megabytes number control.
- [ ] `web/e2e/files.spec.ts` -- upload+reload image, attach+download, pre-check refusal, video refusal, access denial 404, MCP upload + reference.
- [ ] Docs -- README (tools table, upload limit, backup note), spine AD-20/AD-21/AD-6 "Built (BEN-53)" notes, DESIGN.md (attachment card states, refusal message), EXPERIENCE.md (upload flows and copy).

**Acceptance Criteria:**
- WHEN an editor uploads an image into a page and reloads, the system shall display the image from `/files/...`.
- WHEN a user adds an attachment to a page or issue and clicks Download on its card, the system shall deliver the file as a download with its name.
- WHEN the instance admin changes Upload limit in Settings, the system shall apply it to the client pre-check and the server limit.
- WHEN content with images and attachments is read as Markdown and written back, the system shall keep both.

## Implementation Notes

## Plan Change Log

## Review Triage Log

## Design Notes

- One `file` row per upload (id = UUIDv7, the id in `nucleus://file/<id>`); blobs are shared by sha256. A blob is deleted only when no row names it.
- `files.CreateFile` reads sha256/size/contentType only from the ctx value the uploader prepared, never from the payload, so `/api/v1/cmd/files.CreateFile` cannot point a row at another item's blob.
- The handler checks the blob exists under the org writer lock; cleanup deletes blobs under the same lock, so an upload racing a cleanup fails cleanly (`unavailable`, retry) instead of committing a dangling row.
- Item reference check (store, one item): `file.item = item OR instr(item content, id) OR EXISTS version(item) with instr OR (issue) EXISTS comment with instr`.
- Raster detection: `http.DetectContentType` for png/jpeg/gif/webp, `ftypavif`/`ftypavis` at bytes 4..12 for AVIF.
- MCP transport cap 48 MiB: base64 of a 25 MB file fits; larger limits apply to the HTTP API only.

## Verification

**Commands:**
- `go test ./internal/files/... ./internal/store/sqlite/... ./internal/doc/... ./internal/settings/... ./internal/adapter/... ./internal/archtest/... ./internal/kb/... ./internal/issues/... ./cmd/...` -- expected: pass
- `cd web && npx vitest run src/editor src/data/files.test.ts` -- expected: pass
- `cd web && npx tsc -b --noEmit` (or the project's typecheck script) -- expected: no errors
- `scripts/dev.sh e2e files.spec.ts` -- expected: pass
