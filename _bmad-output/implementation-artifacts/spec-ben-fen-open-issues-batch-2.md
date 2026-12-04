---
title: 'Open issues batch 2: grants core, trusted proxy, per-item history, Markdown and browser follow-ups'
type: 'feature'
created: '2026-12-04'
status: 'done'
route: 'dispatch'
review_loop_iteration: 1
baseline_commit: '78eb9aba38fe755ff9c8625a1b0e9dae5cc80184'
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
  - '{project-root}/_bmad-output/planning-artifacts/prds/prd-nucleus-2026-11-24/prd.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
  - '{project-root}/DESIGN.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Eight Nucleus issues remain open. BEN-3, BEN-10 and FEN-33 are blocked because v0 has only root (no non-root users or grants). BEN-9 (trusted proxy) was deferred. BEN-13 (multi-item history) is unverified. BEN-7, BEN-14 and FEN-32 have open-ended code and verification gaps.

**Approach (owner decisions, 2026-12-04):**
- **Grants core.** Root and admins create users. Root and admins grant and revoke Admin/Editor/Read-only on an organization, workspace, project or KB; grants inherit downward and only add access. `RoleOn` reads grants. The UI hides mutation controls from read-only users. This unblocks real-revocation tests (BEN-3), role tests (BEN-10) and read-only UI (FEN-33).
- **Trusted proxy (BEN-9).** Implement it, off by default. When enabled, forwarded IP, scheme and host are honoured only from configured CIDRs.
- **History (BEN-13).** Pre-write and resulting history covers every versioned item a command affects, not just one. Owner decision 2026-12-04: make the pre-write hook per item (commands declare every affected item before the handler runs) and test it with commands that touch several items. Folder move adds no page versions, because page snapshots store only the direct `folderId` and a folder move leaves page content unchanged. Trash and restore commands do not exist yet and are not added here.
- **BEN-7.** Move the remaining in-writer conversions out of the org writer, then close with the heuristic limit documented.
- **FEN-32.** Add Firefox and WebKit browser projects.
- **BEN-14.** Record the owner-run checks for the claude.ai custom connector and Cursor desktop, then close.
- **Account visibility (owner decision 2026-12-04, review loop 1).** Root sees every account. A non-root admin sees only the people who hold a grant in an organization they administer, plus the accounts they created themselves (record the creator on the user row from now on). Grant and member pickers use that same scoped list. No username from another organization is ever listed to a non-root user.
- **Delivery.** One batch and one commit. Testing (full Go, frontend, lint, typecheck, build, e2e) happens only after all fixes are in.

## Boundaries & Constraints

**Always:**
- Follow PRD FR-8 and FR-10 (Consequences) and FR-12 (root hidden from member lists and pickers). AD-4: the Actor is built per request from instance.db grants, with no cache. Revocation applies on the next request, including agents and replays.
- Refused or missing items never reveal names (forbidden vs not_found unchanged). A grantor cannot grant above their own role or outside their scope. Editors cannot grant.
- Store grants in instance.db (spine: instance.db owns grants), keyed by org_id plus resource kind and id. Use the next migration, 0005.
- Proxy mode off means byte-identical behaviour to today. Forwarded headers from untrusted peers are ignored.
- Keep existing replay, revision, warning and atomicity semantics. Keep DESIGN.md tokens; the new screens follow the EXPERIENCE.md Members and Instance › Users rows.

**Never:**
- Build deactivate, reset password, the create-organization permission (FR-9, FR-11), folder/page-level grants, live grant push, team-mode settings UI beyond Members and Users, or trash/restore commands.
- Claim a hard wall-time bound for Goldmark.
- Deploy to production or create real credentials.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected | Error |
|---|---|---|---|
| No-role user | New user signs in | Empty state "no access yet" | — |
| Workspace read-only | Reads page; tries UpdatePageContent | Read OK; UI shows no Edit | forbidden |
| Revoked then replay | Editor writes, grant revoked, same command id replayed | Stored result not returned | forbidden/not_found |
| Grant ceiling | Workspace admin grants org Admin | Refused | forbidden |
| Editor creates project | CreateProject | Refused | forbidden |
| Untrusted forwarded | XFF from non-trusted peer | Peer IP used | — |
| Trusted forwarded | XFF/Proto/Host from trusted CIDR | Rightmost untrusted IP; scheme/host from headers for cookies, HSTS, origin | Malformed header → peer values |
| Multi-item agent write | Command affecting 2 existing items | pre_write + agent version for each | — |

</frozen-after-approval>

## Code Map

- `internal/access/access.go` -- `RoleOn` (root-only) becomes grant-aware via an injected resolver. `Target` gains ancestry, or a resolver looks it up (each org.db row has its parent ids: workspace, kb, folder, page, project, issue).
- `internal/pipeline/dispatch.go:286-297` `authorize`, `:211-229` replay rechecked after authorize. Existing test `dispatch_test.go:443` `TestReplayRequiresCurrentAuthorization` (simulated).
- `internal/pipeline/registry.go:32` `Register(name, minRole, h)`. Per-module MinRoles: `kb/commands.go:25-38`, `issues/commands.go:27-32` (CreateProject=Admin), `org/commands.go:15-27`.
- Targets: `issues/commands.go:65,300,380,578,645,689`, `bulk.go:39`, `kb/commands.go:71,273,330,374,442,517,557,613`. MoveFolder and MovePage must also authorize the destination.
- `internal/store/sqlite/migrations/instance/` -- add `0005_grants.sql`. Users table is in `0002_accounts.sql`. User store `store/sqlite/org.go:62-70` (read-only today; add create and list).
- `internal/org/reader.go:51-58` `SessionInfo.Actor`, `org/tokens.go:80-87` `TokenInfo.Actor`. Agents inherit the user's grants.
- `internal/org/org.go:20-30` and `org/commands.go` -- add CreateUser, GrantRole, RevokeRole, plus readers for users and members.
- `internal/adapter/http/api.go:206-217` `getSession`. Extend it so the client knows per-resource roles (or add a roles reader).
- `internal/kb/kb_test.go:475` `TestNonRootWithoutGrantsSeesNothing`, `org/tokens_test.go:44` `addUser`, `access/access_test.go`.
- Web: `data/client.ts:78`, `data/queries.ts:29`, `features/kb/KbRail.tsx:140` (only existing gate), `features/edit/EditButton.tsx`, `features/edit/ItemTitle.tsx`, `features/kb/PageScreen.tsx:188`, `features/kb/KbTree.tsx:460,476`, `features/issues/IssueScreen.tsx:347,580`, `ProjectScreen.tsx:311`, `ProjectDropdown.tsx:92`, `features/settings/SettingsFrame.tsx`, `router.tsx:121`.
- Proxy: `cmd/nucleus/main.go:108-212` config and env (add `NUCLEUS_TRUSTED_PROXIES`). Consumers: `internal/adapter/http/api.go:484` `clientIP`, `:183/:190` Secure cookies, `:463` `sameOrigin`; `server.go:285` HSTS; `internal/adapter/mcp/auth.go:90` `ownOrigin`. README :195-202. `deploy/deploy.sh:56-67` keeps extra env lines.
- History: `internal/history/hook.go:27-37` single `pre` becomes per-item; `:65-90` PreWrite, `:190-209` recordAfter, `:238` setInverse. `pipeline/steps.go:89-93`, `command.go:79-81` `Affects`. Tests `history/history_test.go:276,794,826`.
- BEN-7 (reuse `internal/doc/prepare.go` slots `:11`, `AcquirePreparation` `:81`, the dispatcher prepare/rerun loop `dispatch.go:123-180`):
  - in-tx `CheckJSONStructure` at `kb/markdown.go:68`, `issues/markdown.go:63`
  - JSON writes `canonicalContent` at `kb/commands.go:464,628`, `issues/commands.go:414,704`
  - stale rendering at `kb/commands.go:684-690`, `issues/commands.go:763-769`
  - bulk over 8 MiB at `prepare.go:154`, `bulk.go:115`
  - oversized old at `prepare.go:144`
  - LinkPage at `kb/markdown.go:205-266`
  - `fixFlanking` tail copying at `doc/markdown_out.go:611-650`
- Playwright: `web/playwright.config.ts:23-26`; `Makefile:8,43-46` installs Chromium only. Chromium-only specs: `editing-layout.spec.ts:45,377,406,989`, `managers.spec.ts:127`, `tokens.spec.ts:79`, `kb.spec.ts:~281,352`, `typing-latency.spec.ts:57`.

## Tasks & Acceptance

**Execution:**
- [x] `migrations/instance/0005_grants.sql`, `store/sqlite` -- grants table (user_id, org_id, resource_kind, resource_id, role, granted_by, created_at; unique per user+resource) and a nullable `users.created_by`; user create and a scoped user list -- storage.
- [x] `internal/access`, `internal/org` -- grant-aware `RoleOn` resolving ancestry (issue→project→workspace→org; page/folder→kb→workspace→org; highest wins); CreateUser, GrantRole and RevokeRole commands with ceiling and scope checks; readers for users and members (root hidden); audit entries -- core.
- [x] `kb`, `issues` command targets -- authorize the MoveFolder/MovePage destination; confirm MinRoles match FR-10 (Editor: content; Admin: CreateProject, statuses, members) -- correct mapping.
- [x] Go tests -- non-root read-only, editor and admin matrix across org, workspace, project and KB; real revoke then replay (BEN-3); ceiling; root hidden; agent token inherits -- BEN-3, BEN-10.
- [x] HTTP + web -- session/roles API; `useCan` hook gating every mutation control; no-access empty state; Settings › Users (root/admin: add user) and Members (grant/revoke) screens -- FEN-33.
- [x] Proxy -- `NUCLEUS_TRUSTED_PROXIES` / `--trusted-proxies`; one `requestInfo` helper used by every consumer above; README and tests -- BEN-9.
- [x] `internal/history/hook.go` (+ pipeline declaration of pre-write items) -- per-item pre-write; multi-item tests -- BEN-13.
- [x] `internal/doc`, `kb`, `issues` -- prepare the remaining conversions outside the writer where safe; replace `fixFlanking` whole-string rebuilds with a builder -- BEN-7.
- [x] `web/playwright.config.ts`, `Makefile`, e2e specs -- add Firefox and WebKit projects; skip Chromium-only specs with reasons -- FEN-32.
- [x] README, EXPERIENCE.md/spine notes; Nucleus issue updates -- docs and owner-run checklist (BEN-14 custom connector, Cursor desktop).

**Acceptance Criteria:**
- Given a user granted Read-only on a workspace, when they open a page or issue in it, then they can read it and see no Edit, rename, move, create or status controls, and the server refuses those commands.
- Given an Editor whose grant is revoked, when their next request (web or agent token) runs, then it is refused with no data leak, including replays.
- Given proxy mode unset, when the existing listener and api tests run, then they pass unchanged.
- Given all fixes in, when `make test lint build` and `make e2e` run, then all pass (browser engines that cannot launch locally are recorded, not counted as passing).

## Design Notes

Ancestry lookup: resolve the target's chain with one org.db query per authorize call (rows carry parent ids), then match grants loaded once per request. `Target` keeps Kind/ID/OrgID; the resolver adds the ancestors, so call sites do not change.

XFF: walk right to left, skipping trusted CIDRs; the first untrusted address is the client. Use only `X-Forwarded-Proto` values `https`/`http`. Validate `X-Forwarded-Host` the same way `r.Host` is checked today.


Review-loop-1 rules:
- Grants count only while their resource is live (container found and the grant's own ref present): for roles, `Visible`, and account management alike.
- Precompute runs only for a signed-in actor, never before the anonymous check.
- Each forwarded header is judged on its own: a bad Proto or Host keeps a valid XFF client.
- The client separates "role loading/error" from `none`: no edit-mode decision until access resolves; on a 403 or 404 from a command, invalidate `['access', orgId]`.
- Readers filter before paginating, so cursors never name hidden items.
- Link and unlink need Editor on both the issue and the page.

## Verification

**Commands:**
- `make test lint build` -- expected: Go suite, frontend tests, lint, typecheck and build pass.
- `make e2e` -- expected: desktop, phone, Firefox and WebKit projects pass or are documented skips.

## Implementation Notes

Attempt 2 (review loop 1) started from `batch2-attempt-1` (5c733b8) and patched it:

- **Account visibility (finding 1).** `users.created_by` (migration 0005) is set by `org.CreateUser`. `org.Reader.Users`: root sees all; a non-root admin sees users holding a live grant on a resource where the admin's own role is Admin (`RoleOn` on that grant's resource), plus accounts they created, plus themselves. "An organization they administer" is read as "a resource they administer" so a workspace admin never lists grantees elsewhere in the org; an org admin sees every grantee in the org. Members' person picker uses the same list.
- **Grant liveness (2, 3).** `access.grantSet.live`; `ManagesAccounts`, `Visible` and `Actor.LiveGrants` (used by the access reader) ignore grants on trashed or missing resources. GrantRole refuses deactivated users (4).
- **Lookups (6).** `access.ReadDecided` reports whether a refusal is certain; links `Titles` memoizes only certain answers.
- **Precompute (7)** runs only for a signed-in actor. **Moves (8)**: a malformed destination adds no extra target. **Links (16)**: `pairCmd.MoreTargets` adds the page; the web gates Link page/remove on Editor on the issue and on the page's KB, and the picker offers only editable pages.
- **Proxy (9–11).** Strict `validHost`/`validPort`; zones dropped and mapped prefixes unmapped; each forwarded header judged on its own.
- **Client access (12, 14, 15, 24).** `useRoleState`/`canFrom`: loading is undecided (controls hidden, fresh-page edit decision deferred via `useEditMode` `initial: undefined`), error leaves controls to the server; a 403/404 command invalidates `['access', orgId]` through `setCommandRefusedListener`. NoOrg renders nothing until the session is known; grant announcement names a fallback; revoke has an in-flight guard; Members follows project cursors (13).
- **Readers (20).** `issues.Reader.Projects` filters before paginating.
- **BEN-7 (17, 22).** `fixFlanking` records escapes against the original string and writes once (`writeEscapes`), resuming the leftmost search at the group before each correction; the dense pass is seeded with those escapes. The long-tail test compares against legacy on the head only and averages bytes over calls.
- **Tests (19, 25, 30–36).** Inverse payload asserted; sign-in and session share `sessionUser` (sign-in reads the new session back, logs a failed read); proxy rate-limit, `Config.TrustedProxies` via `New`, serve env wiring, MCP origin via `RequestOrigin`, move into an existing hidden/read-only KB, links Titles via `TestLinkNeedsEditorOnBothEnds`, sign-in `managesUsers` for a workspace admin, issue read-only gating and ⌘S guard.
- **BEN-14.** README "Owner-run client checks" records the claude.ai custom connector and Cursor desktop steps; running them is the owner's.

## Spec Change Log

- **Loop 1 (2026-12-04).** Trigger: finding 1 (instance-wide account list), an intent gap; owner chose the scoped list and a strict revert. Amended: frozen Intent gains the account-visibility decision; Design Notes gain the "Review-loop-1 rules". Known-bad states to avoid: every patch-route row in the Review Triage Log (2–4, 6–17, 19–20, 22, 24–25, 28, 30–36). KEEP from attempt 1 (branch `batch2-attempt-1`): grants table shape and `0005_grants.sql`; `access.Actor.WithGrants` with a per-request container memo; `Visible` for forbidden vs not_found; `MultiTarget` destination authorization; `RoleOn` short-circuit on org grants; per-item `pre` map in `history/hook.go` with primary-only inverse; `proxy.go` right-to-left XFF walk and the `withRequestInfo`/`RequestOrigin` seam; `useCan`/`roleFor` client model; Firefox/WebKit projects with `chromiumOnly`/`skipIn` reasons; e2e `grants.spec.ts`. Reuse that code where it is correct; do not re-derive it from scratch.

## Review Triage Log

Review loop 1 (2026-12-04), attempt kept on branch `batch2-attempt-1` (commit 5c733b8).

| # | Finding | Verdict | Evidence / route |
|---|---|---|---|
| 1 | Any admin lists every account instance-wide (`org.Reader.Users`) | high | Confirmed: `ManagesAccounts` → all rows; conflicts with PRD §2.3. intent_gap → owner chose scoped list; strict revert |
| 2 | Stale admin grant on trashed resource still manages accounts (`access.go` KindAccounts) | medium | Loop counts any admin grant without checking container liveness. patch |
| 3 | `Visible(org)` true via grants on trashed resources | low | Same root cause as 2 (grant liveness ignored). patch |
| 4 | GrantRole accepts a deactivated user | low | `check` tests only `!found \|\| u.Root`. patch |
| 5 | `Ancestry.Containers` ignores ctx; reads outside write tx | low | Short SQLite read; TOCTOU needs a concurrent move by another admin. Fix widens interface → rejected (low, unlikely) |
| 6 | links Titles memoizes a failed ancestry lookup as none | low | Direct fix (don't memo on error). patch |
| 7 | Precompute runs before auth (anonymous can force 4 MiB canonicalization) | medium | Confirmed in `Dispatch` → `decodePrecomputed` before `authorize`. patch |
| 8 | Malformed move destination returns not_found instead of validation | low | Trivial guard. patch |
| 9 | `validHost` accepts `a:b:c`, `..`, `host:`, port > 65535 | low | Direct correction. patch |
| 10 | Zoned IPv6 / mapped CIDR never match | low | Direct correction (`WithZone("")`, unmap prefix). patch |
| 11 | Bad X-Forwarded-Proto/Host drops valid XFF → all clients share proxy's rate-limit bucket | medium | Confirmed: `info` returns `peer` wholesale. patch |
| 12 | Role is 'none' while access loads; fresh page never opens in edit; access error hides controls; no refresh after 403 | medium | Confirmed `PageScreen.tsx:110` `initial: fresh && canEdit` read once. patch |
| 13 | Members level picker reads only first page of projects | low | patch (follow cursor) |
| 14 | NoOrg briefly shows root view to non-root while session loads | low | Trivial guard. patch |
| 15 | Announce reads "undefined is now Editor" | low | Trivial fallback. patch |
| 16 | Link page / unlink controls not gated by canEdit; links commands authorize only the issue | medium | Confirmed `LinkedPages.tsx` has no gate; FR-10 Editor on content. patch (+ page as MoreTargets) |
| 17 | `fixFlanking` still rebuilds whole string; spec said builder | low | Copy capped ~2× len. patch (use builder as specified) |
| 18 | `PreWriteDeclarer` has no production implementer | false | No current command changes more than one existing versioned item; owner decision accepted hook-only scope |
| 19 | Multi-item undo test checks only inverse name | low | patch (assert payload item + version id) |
| 20 | Projects reader filters after slicing; cursor leaks hidden project id, short pages | medium | Confirmed `issues/reader.go:63-76`. patch |
| 21 | Mid-test `chromiumOnly` skips hide earlier assertions; no Chromium-only make target | low | Rejected (low; split is restructuring) |
| 22 | Flanking alloc test uses process-wide TotalAlloc on 2 MiB legacy run (flaky/slow) | medium | Confirmed `flanking_efficiency_test.go:527`. patch |
| 23 | `preparedJSON` duplicated in kb and issues; Precompute repeats on re-decode | low | Rejected (shared helper adds surface; repeat is bounded) |
| 24 | Revoke button lacks busy guard | low | Trivial. patch. Downgrade-without-warning: false (FR-10 allows replacing a role) |
| 25 | `signedInUser` swallows error; differs from `getSession` path; untested | low | patch (one path, log, test) |
| 26 | Grants never cleaned up after trash/org delete/deactivate | false | Access ignores grants on gone resources by design (spine); restore regaining grants is intended |
| 27 | No last-admin guard | false | Root always administers; FR-10 sets no such rule |
| 28 | README proxy text contradictory; users/grants/endpoints undocumented | low | patch |
| 29 | Removed per-child CanRead in kb reader | false | No folder/page grants exist (FR-10 out of scope) |
| 30 | Rate limiter keyed on forwarded client untested | gap | patch (test) |
| 31 | `Config.TrustedProxies` wiring through `New`/serve untested | gap | patch (test) |
| 32 | MCP Origin via `RequestOrigin` untested | gap | patch (test) |
| 33 | `TestMoveAuthorizesTheDestination` passes without MoreTargets | gap | patch (move into an existing folder outside the grant) |
| 34 | links Titles filtering for grantees untested | gap | patch (test) |
| 35 | Sign-in response `managesUsers` for non-root admin untested | gap | patch (test) |
| 36 | Issue screen read-only gating and ⌘S guard untested | gap | patch (test) |

Review loop 2 (2026-12-04), on the uncommitted rebuild.

| # | Finding | Verdict | Evidence / route |
|---|---|---|---|
| 37 | Trusted `X-Forwarded-Proto: http` clears Secure on a direct TLS connection (HSTS, cookie) | medium | Confirmed `proxy.go:130` ignores `r.TLS`. patch |
| 38 | One malformed XFF hop makes `clientFrom` give up → all clients share the proxy bucket | medium | Confirmed `proxy.go:148-150`. patch (walk right-to-left, stop at first malformed) |
| 39 | `/mcp` behind a proxy that keeps the public Host is refused by the SDK rebinding check | medium | Confirmed `mcp.go:109`, `TestForeignHostOnLoopbackIsRefused`. patch (README: proxy sends backend Host, public host in X-Forwarded-Host; serve-level `/mcp` test) |
| 40 | Members lists grants of a trashed project | low | Containers found without the project ref. patch (direct guard) |
| 41 | Editor stays in edit mode after role drops to read-only | low | patch (leave edit when canEdit turns false) |
| 42 | `usePageEditor` says false while org loads (KB-only editor) | medium | Confirmed kbId from `useOrg` data. patch (treat as loading) |
| 43 | Create-user retry reuses userId after password/username change → "Added" with old values | low | patch (reset pending id on field change) |
| 44 | Non-root admin cannot find accounts outside their scope in the picker, no explanation | low | Intended by owner decision; patch (one-line note in Members) |
| 45 | Tests missing: filtered multi-batch Projects; KB-only Tree/HomeFolder; link titles page in ws2; failed lookup not memoized; destination visible but not writable → forbidden; serve-level MCP Origin via proxy | gap | patch (tests) |
| 46 | LinkedPages render test missing | gap | defer (server refusal tested) |
| 47 | Projects filter loop may scan a whole workspace | low | Row-only reads, rare shape. Rejected |
| 48 | Lookup errors in Visible/live become silent false | low | Transient only. Rejected |
| 49 | IPv4-mapped prefix under /96 accepted, never matches | low | Unusual config. Rejected |
| 50 | allProjects error drops levels silently; GrantRole overwrites granted_by; repeated container lookups; `Grow` estimate | low | Rejected (low, not everyday) |
| 51 | Ancestry ignores ctx | carried | as #5 |
| 52 | Last-admin / self-revoke guard | carried | as #27 |
| 53 | Grants return on restore; orphan rows; deactivated users' grants hidden | carried | as #26 (no deactivate/restore feature exists) |
| 54 | Signed-in unauthorized user still triggers Precompute | carried | as #7; spec rule limits it to anonymous |

Final verification (2026-12-04): after the loop-2 patches, `make test lint build` passed (Go suite, 342 frontend tests, lint, typecheck, build). `make e2e` passed 719 with 65 reasoned skips and 0 failures across desktop, phone, Firefox and WebKit, after two test-only follow-ups: the WebKit native arrow-scroll assertion in `focus.spec.ts` is skipped in WebKit only, and the Firefox project's assertion timeout is 10 s (load timing under the full parallel run; each affected test passed alone).
