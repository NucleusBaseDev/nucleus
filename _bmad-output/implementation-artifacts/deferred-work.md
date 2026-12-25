- source_spec: `_bmad-output/specs/spec-nucleus/stories/3-document-model-and-markdown-converter.md`
  summary: Report content that FromMarkdown/Replace drops (raw HTML, unsafe links, unknown attachment directives) back to the agent as warnings.
  evidence: Drops are silent today; an agent cannot tell its edit lost content. Needs an API surface, best designed with the MCP write tools (story 11).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/3-document-model-and-markdown-converter.md`
  summary: Bound input size and nesting depth for agent Markdown and JSON trees at the MCP/HTTP boundary.
  evidence: Unverified medium. doc recursion and the Replace LCS are unbounded per call; 100k-level `>` nesting could exhaust memory. Settle it by fuzzing deep nesting once the adapters exist (story 10/11).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/4-editor.md`
  summary: Test that edits made just before closing or reloading the tab are saved (pagehide/visibilitychange flush), on the real page save path.
  evidence: The /editor proof page flushes on pagehide, but no test reloads before the 400 ms debounce. Story 6 replaces the proof page with server-backed pages and autosave (FR-66: closing a tab loses no content), so the test belongs there.
- source_spec: `_bmad-output/specs/spec-nucleus/stories/5-install-and-sign-in.md`
  summary: Make sign-in rate limiting resistant to lockout abuse (per-username lock lets anyone keep root out with 5 requests per 15 minutes); consider per (user, IP) locks with backoff.
  evidence: NFR-9 asks for per-username limiting, so the current design matches the spec; it becomes a real availability risk once v0 runs on a public host (story 12).
  follow_up: At revision `94b826427342318fd6842b4e403f08e92254474f`, `internal/adapter/http/ratelimit.go` reserves both username and client-IP keys and locks each for 15 minutes after five failures. An attacker who knows a username can therefore block its legitimate owner. Replacing the username key with only a (username, IP) key would weaken the NFR-9 per-username limit against distributed guessing. Retain the existing control pending a design and tests for a replacement that addresses both abuse cases; do not mark the risk resolved.
  resolved: BEN-67. A browser that has signed in as the user before has its own limit, and every other browser shares the username's, so wrong passwords from elsewhere no longer lock the owner out of a browser they have used, and distributed guessing stays capped at 5 failures per username in 15 minutes (AD-33).
  accepted_risk: During an attack, the owner's sign-in from a new browser can still be locked out, repeatedly. `unlock-signin` or the end of the lock is the recovery.
- source_spec: `_bmad-output/specs/spec-nucleus/stories/5-install-and-sign-in.md`
  summary: Reverse-proxy support (trusted forwarded headers for client IP, scheme and host) if Nucleus is ever deployed behind one.
  evidence: v0 serves HTTPS directly via autocert (story 12); behind a proxy all clients would share one rate-limit key and cookies would lack Secure.
- source_spec: `_bmad-output/specs/spec-nucleus/stories/6-kb-folders-and-pages.md`
  summary: Show pages and the tree read-only for users without an editor role (no editing, rename, move or New menus).
  evidence: The UI never checks the role; harmless while v0 is root-only, needed once grants exist (multi-user milestone).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/7-basic-issues.md`
  summary: Load project issue lists on demand (infinite query or virtualized list) instead of fetching every page before rendering.
  evidence: issueListQuery loops all pages serially; 10k issues means 50 requests before the list shows. Fits the list/board/filter story after v0.
- source_spec: `_bmad-output/specs/spec-nucleus/stories/7-basic-issues.md`
  summary: Test the AD-4 role mapping for issues commands and readers (Editor refused CreateProject; Read-only refused writes) and give targets the workspace id needed for workspace-scoped grants.
  evidence: Every test runs as root, which bypasses access; grants arrive with the multi-user milestone.
- source_spec: `_bmad-output/specs/spec-nucleus/stories/9-basic-versions.md`
  summary: Refresh an open History panel when other tabs or agents record versions.
  evidence: The list is invalidated only by this tab's acks; needs live updates (SSE, CAP-23).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/9-basic-versions.md`
  summary: Version every item an agent write affects (multi-item moves, trash) with a pre_write per item, and record trash writes.
  evidence: Unverified medium; the hook snapshots only itemOf(c) and skips items not found after the write. Settle with the MCP move/trash tools (story 11 and later).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/11-mcp-tools-for-pages-and-issues.md`
  summary: Show Home's purpose in the web UI and let users edit it.
  evidence: Agents can set a purpose on Home, but Home is not a tree row, so users cannot see or change it (owner accepted this for story 11).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/11-mcp-tools-for-pages-and-issues.md`
  summary: Bound the conversion time of hostile Markdown, or convert outside the organization's write transaction.
  evidence: About 1 MiB of unmatched emphasis, repeated `[a](<) ` or many emphasis repairs stays under both limits and takes over 25 s while holding the write lock.
- source_spec: `_bmad-output/specs/spec-nucleus/stories/11-mcp-tools-for-pages-and-issues.md`
  summary: Add cursor pagination for all linked pages returned by issue_get.
  evidence: The MCP response has a 32 KiB link budget and the links reader caps each direction at 1000; truncated results currently have no way to retrieve the remainder.
- source_spec: `_bmad-output/specs/spec-nucleus/stories/11-mcp-tools-for-pages-and-issues.md`
  summary: Define and handle the total request size for bulk issue creation.
  evidence: The 8 MiB MCP transport cap can reject a batch of up to 100 individually valid descriptions before the tool can return a structured result; supporting the full theoretical batch size has resource implications.
  resolved: BEN-68. A bulk create takes at most 8 MiB of Markdown together; the transport cap is 48 MiB.
- source_spec: `_bmad-output/specs/spec-nucleus/stories/12-https-and-vm-deploy.md`
  summary: Bound slow request bodies on the public :443 server without cutting /mcp streams.
  evidence: The :443 server sets only ReadHeaderTimeout and IdleTimeout, so a client can trickle a body up to maxBody for as long as it likes; a server-wide ReadTimeout or WriteTimeout would also end MCP streaming responses, so this needs per-handler deadlines (http.ResponseController).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/12-https-and-vm-deploy.md`
  summary: Pin the CSP frame-src hosts to the hosts videoTarget emits.
  evidence: internal/adapter/http/server.go and web/src/editor/schema/model.ts list the video hosts independently and no test plays a video; unverified drift, settled by a shared fixture checked from both Go and vitest.
- source_spec: none
  summary: Add `nucleus backup` (and a matching restore) that takes a consistent online copy of every SQLite file and the certificate cache while the service runs.
  evidence: Owner decision 2026-11-28: production backups start only once this command exists. Plain cp of WAL-mode SQLite needs the service stopped, and the VM must not get new packages (dnf froze it).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/13-backup-and-restore-commands.md`
  summary: Make `nucleus restore` crash-safe: stage the set, rename it into place and fsync, or leave a marker that `serve` refuses.
  evidence: Restore copies straight into the data folder; a crash or power loss mid-copy leaves a partial folder that the next `serve` opens without warning (unverified severity: medium).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/13-backup-and-restore-commands.md`
  summary: Test restore's cleanup after a copy fails partway.
  evidence: Every restore test is refused before the first write; settling it needs a test hook such as an injectable opener.
- source_spec: `_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md`
  summary: Bring the backup and restore code up to the tightened AD-21: `.restoring` marker refused by serve and backup, data epoch plus `restored_at` written by restore and carried on responses and SSE, `manifest_version`, `synchronous(FULL)` on the snapshot connection.
  evidence: Spine update 2026-11-29 (adversary and tech-currency reviews); story 13's code predates these rules. The marker also closes the deferred crash-safe restore item.
- source_spec: `_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md`
  summary: When attachments and org trash are built, use `OrgFilePath(row)` everywhere, temp-then-rename blobs, `unreferenced_since` cleanup, and back up only referenced blobs checked against their hash.
  evidence: AD-2, AD-20 and AD-21 now require these; today backup copies `orgs/<id>/files/` wholesale and reads `orgs/<id>.db` directly, which is safe only while no attachments or org trash exist.
- source_spec: `_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md`
  summary: Count version pruning age from the later of `created_at` and `restored_at`.
  evidence: Owner decision 2026-11-29 (AD-11); without it, restoring a set older than 3 days prunes its history on the next run.
- source_spec: `_bmad-output/implementation-artifacts/spec-fen-8-16-editing-layout-history.md`
  summary: Refresh a page reopened from cache, with the same held-base rule as issues.
  evidence: `pageQuery` has `staleTime: Infinity`, so a page changed elsewhere shows old text until a write is refused as stale; predates FEN-10, which makes reading the default.
- source_spec: `_bmad-output/implementation-artifacts/spec-fen-8-16-editing-layout-history.md`
  summary: Remember whether the side panel and the rail are hidden across items and reloads.
  evidence: Both are local `useState(true)` since FEN-4, so J/K or opening another page shows the panel again.
- source_spec: `_bmad-output/implementation-artifacts/spec-fen-8-16-editing-layout-history.md`
  summary: Include task ticks, link chip labels and attachment names in the compared lines of the version diff.
  evidence: `docText` omits them: a tick-only change reads "Document structure changed." and a chip leaves a gap in its line.
- source_spec: `_bmad-output/implementation-artifacts/spec-fen-19-24-inline-diff-top-row.md`
  summary: The personal "Single-key shortcuts" switch that EXPERIENCE.md promises (WCAG 2.1.4) does not exist, and `L`/`R` add two more keys that cannot be turned off.
  evidence: No such preference in `web/src` before or after this change; C, E, S, J and K already lacked it.
- source_spec: `_bmad-output/implementation-artifacts/spec-fen-19-24-inline-diff-top-row.md`
  summary: The item meta line ("Created … · @name") overflows the content box by a few pixels at about 600px viewport width, where the desktop content column is under 200px.
  evidence: Measured 24px of horizontal overflow on a page and an issue at 600px; the meta line predates this change (FEN-16).
- source_spec: `_bmad-output/implementation-artifacts/spec-fen-25-29-focus-dot-login-fields.md`
  summary: Add forced-colors browser checks for the selected theme and view-switch segments.
  evidence: Their selected state moved from an outline to a Highlight fill with no test under `forcedColors: 'active'`.
- source_spec: `_bmad-output/implementation-artifacts/spec-nucleus-open-issues.md`
  summary: A failed outbox clear on sign-out can leave an old queued command available for a later session to adopt.
  evidence: The baseline and current `CommandQueue.clear` both route the outbox clear through a persistence helper that catches write errors; a failed delete is therefore not propagated to the caller.
- source_spec: `_bmad-output/implementation-artifacts/spec-ben-8-local-signin-unlock.md`
  summary: Verify the recovery socket rejects a real local process running under a different UID.
  evidence: Unverified medium if isolation fails; the UID authorization rule and same-user socket integration pass, but a second OS user is needed to exercise the kernel peer-credential boundary end to end.
- source_spec: `_bmad-output/implementation-artifacts/spec-ben-8-local-signin-unlock.md`
  summary: Verify the CLI rejects a real substitute server running under a different UID before sending a username.
  evidence: Unverified medium if server identity checks fail; ownership checks and same-user cases are covered, but a second OS user is required for the different-UID integration.
- source_spec: `_bmad-output/implementation-artifacts/spec-ben-7-prepare-old-tree.md`
  summary: Assess whether structural validation needs a separate cross-organization concurrency bound.
  evidence: Unverified medium if resource exhaustion is possible; first-pass stored-tree validation predates this change and still occurs before the preparation permit. A multi-organization concurrency benchmark and threat model would settle it.
  resolved: BEN-70. Sixteen 2 MiB trees of small nodes peaked at 318 to 516 MiB of heap, over half the 600 MiB limit, so trees over 256 KiB validated before the writer take one of four slots (under 100 MiB at 32 at once).

- source_spec: `_bmad-output/implementation-artifacts/spec-ben-7-efficient-flanking.md`
  summary: Reduce flanking correction copying further for large documents with many corrections and long plain-text tails.
  evidence: A fixture with 400 transitions and a 2 MiB tail still allocated approximately 146 MB in the bounded initial correction phase; this is an existing cost reduced but not eliminated by the change and remains within open issue BEN-7.
  resolved: BEN-72. 400 transitions with a 2 MiB tail now allocate 2.4 MB, about 1.1 times the input; no change.

- source_spec: `_bmad-output/implementation-artifacts/spec-ben-7-efficient-flanking.md`
  summary: Verify correction-work CPU scaling with a deterministic processing-work check.
  evidence: Unverified medium if a regression occurs; allocation checks and benchmarks exist, but operation-count instrumentation would detect repeated rescanning with little allocation.
  resolved: BEN-72. TestFlankingWorkScalesLinearly counts the delimiter runs examined and bytes written.
- source_spec: `_bmad-output/implementation-artifacts/spec-ben-fen-open-issues-batch-2.md`
  summary: Add a LinkedPages render test for project editors without KB editor (picker offers no pages, no remove control).
  evidence: Review loop 2 finding 46; server-side refusal is covered by TestLinkNeedsEditorOnBothEnds, only the UI affordance is untested.
