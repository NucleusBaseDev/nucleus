---
title: FEN-94 installable shell
type: feature
ticket: ''
created: '2026-12-14'
status: built
baseline_revision: '32fb8bab65c2651cd85c50c1de48b1310204f915'
route: full
route_source: auto
risk: medium
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context:
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
warnings: []
deferred: []
---

<intent-contract>

## Intent

FEN-94 provides browser-native installation on Android and iPhone with the usual Nucleus navigation and online session.

## Boundaries & Constraints

**Always** follow AD-21, AD-16 and FR-81. Keep the existing restore fence and the durable queue.
**Never** store private content or commands in the worker, change permissions, add offline editing or add a custom install prompt.

## I/O & Edge-Case Matrix

| ID | Scenario | Input | Expected | Error handling |
| --- | --- | --- | --- | --- |
| FR-81 | Launch | Manifest start URL | Standard session and landing page | Usual sign-in |
| AD-21 | Install | Production build | Precache only exact same-origin hashed shell assets | Unavailable worker leaves network usable |
| AD-21 | Upgrade | Build mismatch | Reload after the outbox drains and durable writes settle | Block reload for unresolved entries or storage errors |
| AD-21 | Restore | Stale epoch | Existing discard and reload wins | Never replay stale commands |

</intent-contract>

## Code Map

- web/index.html and web/public/app-icon.svg supply the shell and DESIGN icon. web/vite.config.ts emits to the embedded dist. Only assets/ has immutable names.
- internal/adapter/http/server.go spa serves no-cache HTML. cmd/nucleus/main.go knows the binary version. No existing build header. Expose a consistent build identity in HTML and API responses.
- web/src/data/client.ts checkEpoch checks all responses. web/src/main.tsx owns restore reload. web/src/data/queue.ts exposes loaded, entries, persistence and subscriptions via kbFor(qc).queue.

## Tasks & Acceptance

- [x] Add manifest and PNG icon exports under web/public, links in web/index.html and production registration in web/src/main.tsx. Generate static shell allowlist via web/vite.config.ts.
- [x] Implement the version signal in internal/adapter/http/server.go and web/src/data/client.ts. Test queue and epoch barriers in web/src/data.
- [x] Add web/e2e/pwa.spec.ts for launch, install metadata and cache boundaries. Update README.md and context docs with browser installation and online-only behavior.

When installed the app shall open / in standalone mode with normal authentication. When dynamic requests are made they shall always reach the server. When a new version is detected the tab shall wait for safe reload. When installation is unsupported browser use shall remain available.

## Implementation Notes
Shared batch checkout contains FEN-92 changes. Preserve them. No commits, issue mutations, deploy, or full gate runs. Use browser-native install instructions from [Apple](https://support.apple.com/guide/iphone/open-as-web-app-iphea86e5236/27/ios/27) and [Google](https://support.google.com/chrome/answer/9658361?co=GENIE.Platform%3DAndroid&hl=en).

## Plan Change Log

## Review Triage Log

## Design Notes

Keep navigation network-only to avoid an old HTML shell after deploy. Use the existing app icon and no new UI. Prefer a generated explicit list of entry resources over broad runtime caching.

## Verification

Run focused Go and Vitest tests for build detection and pending commands, plus scripts/dev.sh e2e web/e2e/pwa.spec.ts on available engines after a build-only gate. Record physical-device limits.

## Auto Run Result

Status: built

Browser-native installation opens the existing online workspace. The worker uses an exact allowlist of hashed entry scripts and styles. A build change waits for queue adoption and durable saves. The restore epoch still fences stale commands.

- web/index.html and web/public/manifest.webmanifest reference app-icon-{180,192,512}.png and the standalone launch URL.
- web/vite.config.ts, web/src/data/shell-worker.js and web/src/main.tsx generate, register and manage the shell cache.
- cmd/nucleus/main.go and internal/adapter/http/server.go bind the binary version and entry HTML to one build digest.
- web/src/data/client.ts and queue.ts schedule the reload after persistence.
- README.md, DESIGN.md, EXPERIENCE.md and ARCHITECTURE-SPINE.md document installation, icons and cache scope.
- internal/adapter/http/server_test.go, web/src/data/epoch.test.ts and web/e2e/pwa.spec.ts cover digest, reload, restore, launch and network boundaries.

Review: none, no lenses launched. Batch review remains with the main session.

Focused Go tests TestShellBuild and TestSPAFallback passed. All 10 epoch tests passed. TypeScript, focused Oxlint, the build-only gate and git diff --check passed. The PWA spec passed all 12 checks on desktop Chromium, phone-touch Chromium, Firefox and WebKit.

Physical Android and iPhone installation remains unverified. A signed-out page can defer the upgrade until the queue starts on sign-in.

### Pre-ship review follow-up

A drained queue alone cannot prove that a local draft is safe to discard. The first session read can trigger an automatic upgrade only in an untouched tab. After activity, the user saves any local drafts and chooses Reload in a notice above the frame. The button checks readiness again at activation. Direct writes, session cleanup and restore prevent a stale reload. App.tsx starts adoption on every signed-in route, including the no-organization screen. The change also touches data/build.ts, data/client.ts, data/queue.ts, main.tsx, KbLayout.tsx and ui/shell.css.

After the change 11 epoch tests, 15 App tests and all 20 PWA browser checks passed, including refused comment recovery, explicit refresh, durable sign-out invalidation and a no-organization startup upgrade. The build-only gate and focused lint checks passed. WebKit service workers are enabled only in the install test so route interception can exercise the version responses.
