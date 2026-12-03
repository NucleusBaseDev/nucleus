---
title: 'BEN-8: local administrator sign-in unlock'
type: 'feature'
created: '2026-12-03'
status: 'done'
route: 'dispatch'
review_loop_iteration: 2
baseline_commit: '74e47d9'
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="user selected local administrator unlock">

## Intent

**Problem:** Five failed sign-ins can lock a known account for 15 minutes, allowing someone to deny the owner access.

**Approach:** Provide a local administrator command that unlocks one username in the running server. The user selected this recovery approach and understands that it requires administrator action and does not stop repeated lockouts.

## Boundaries & Constraints

**Always:** Preserve the existing username and IP limits for normal sign-ins. Unlock only the requested username, retain IP locks and in-flight reservations, use the same username normalization as sign-in, and record the local recovery action in the audit log. Keep the administrator control local to the service account or root, with no public HTTP/MCP route. Preserve ordinary service availability, data and existing contracts. No production unlock or credential creation during verification.

**Never:** Silently weaken login throttling, clear all users or IPs, expose the unlock to network clients, or report success if the server did not perform it. Do not claim this prevents future repeated lockouts.

## I/O & Edge-Case Matrix

| Scenario | Input / state | Expected behavior | Error handling |
| --- | --- | --- | --- |
| Locked user | local authorized administrator requests a known username | clear only its username lock and audit the request | IP locks remain; new failures can relock |
| Concurrent sign-in | unlock while attempts are in flight | retain reservation accounting and count later failures | never allow excess concurrent reservations |
| Unavailable control | server stopped, control path unsafe or audit write fails | leave existing locks unchanged | report a clear failure; ordinary server should remain usable |
| Untrusted access | network request or unauthorized local account | no access to unlock control | refuse without weakening limits |

</frozen-after-approval>

## Code Map

- `cmd/nucleus/main.go`, `listen.go` and `main_test.go` own CLI routing, data-dir locking and server lifecycle.
- `internal/adapter/http/server.go`, `api.go` and `ratelimit.go` construct and use the per-process limiter. Username keys use lowercase and trimmed input; IP keys are independent. Retain `inFlight` when clearing a username.
- `internal/org/{org,auth,commands}.go` and `internal/store/sqlite/org.go` provide internal-only commands, account lookup and transactional audit. Do not record arbitrary unverified username text.
- `deploy/nucleus.service` already permits Unix sockets and writes under the data directory. README documents operator procedures.

## Tasks & Acceptance

- [x] Provide a shared limiter handle for the HTTP adapter and a targeted, concurrency-safe username unlock preserving IP and in-flight state.
- [x] Add a private Unix-domain control channel for the running server and a local CLI command. Restrict directory and socket access to the service owner/root; reject unsafe paths, stale non-socket files, oversized input and unavailable servers. Limit request size and time. Start and shut down cleanly under the existing data lock. If the channel cannot be established, keep ordinary service running and report that recovery is unavailable.
- [x] Audit a verified account's local unlock request before clearing; an audit failure must leave the lock intact. Keep the audit command inaccessible to public adapters.
- [x] Document exact local usage and explain that the caller's IP may remain locked and attackers can relock the account.
- [x] Test target isolation, normalized usernames, in-flight and concurrent attempts, IP preservation, authorization boundary, audit failure, lifecycle, unsafe/stale control paths, unavailable server and CLI-to-server behavior. Run appropriate Go tests, lint/build and targeted race checks.
- [x] Preserve secure local recovery when a root-run service uses a data directory owned by its service account; verify the caller is talking to the real service and does not report success from an untrusted substitute. Preserve ordinary service if recovery is unavailable.
- [x] Bound and manage concurrent local requests so a stalled client does not make later requests silently execute well after their caller times out. Surface listener failures and explain any indeterminate outcome without falsely promising failure means no action occurred.
- [x] Add tests through the actual `serve` wiring: the CLI clears the limiter used by its HTTP endpoint, and an unsafe control path logs a warning without stopping normal service. Document relevant socket-path and recovery-availability limitations.
- [x] Use one end-to-end request deadline covering reading and dispatch, and do not begin or continue a new unlock after that deadline; test slow requests and communicate all ambiguous responses as an unknown outcome.
- [x] Make an uncertain request traceable to its audit entry even when there are concurrent or repeated requests. Provide an actionable, safe local audit inspection procedure that explains the audit confirms the request, not completion of the unlock.
- [x] Verify an unlock with both earlier failures and an in-flight attempt clears earlier failures, preserves the reservation and counts its eventual result. Replace timing-dependent saturation-test sleeps with deterministic worker synchronization.

## Implementation Notes

The chosen user-facing tradeoff is a local recovery mechanism, not an automatic anti-denial-of-service solution. A valid pre-existing IP lock can still prevent the administrator from signing in from that IP after the username lock is reset.

The local command uses a private Unix socket and verifies peer credentials on Linux and macOS. A verified-account audit command commits before the username lock is cleared. Tests cover the selected username, IP and other-user isolation, normalization, in-flight attempts, audit failure, a live CLI-to-control exchange, path and socket lifecycle, oversized requests and the public HTTP command boundary. Peer-authorization decisions and same-user socket operation are tested; a separate-UID integration test was unavailable in this environment. Independently run `go test ./...`, targeted race tests for the CLI, HTTP and org packages, `make lint build`, and a Linux ARM64 cross-build all passed. No production unlock has been attempted.

Iteration 1 reimplementation: the stalled-client, saturation, listener-failure, indeterminate-response, and actual serve wiring tests passed locally, including under the race detector. The user reports that the isolated native macOS root-run service test passed. Automatic approval review rejected executing that test over SSH on the VM with sudo, citing the user's earlier no-SSH instruction and the risk of running remote code with elevated privileges. Linux root execution and a separate-UID socket integration remain unverified.

Iteration 2: the reimplementation passes the full Go suite, targeted race checks, lint/build and Linux ARM64 cross-build. The user reports that the updated native macOS root-run test passed. Linux root execution and separate-UID integration remain unverified.

Review follow-up: the user reports that the native macOS test running two root-owned instances passed. The focused CLI package tests passed after the test and documentation changes. Different-UID peer and substitute-server integration remain deferred in `deferred-work.md`.

## Spec Change Log

- Review iteration 1: make the control's path ownership and peer-identity rules coherent for root-run servers and non-root-owned data, prevent delayed queued requests and surface listener failure, and test real server wiring and recovery-unavailable startup. KEEP the user's selected targeted unlock, username normalization, IP locks and in-flight reservations, audit-before-clear behavior, public adapter exclusion, ordinary service availability and existing work. The reviewed snapshot is `/private/tmp/nucleus-ben8-review-u3xci771.diff`.
- Review iteration 2: use a shared end-to-end deadline for request reading and dispatch, make indeterminate outcomes traceable to a specific audited request with an actionable inspection procedure, verify overlapping prior failures and in-flight attempts, and remove a timing-dependent saturation assertion. Avoid resetting the full timeout after a slow read and avoid presenting malformed responses as definite failures. KEEP iteration 1's secure root/service-account paths, UID checks, root-run support with differently owned data, bounded concurrency, actual serve integration, listener warning, graceful recovery failure and all previously stated invariants. The reviewed snapshot is `/private/tmp/nucleus-ben8-review2-tz3290b6.diff`.

## Review Triage Log

| Finding | Verdict and evidence | Route |
| --- | --- | --- |
| Blind: FreeBSD no longer compiles | low: the new peer helper has Linux and Darwin implementations only; FreeBSD is not a documented build target and the extra platform implementation is more than a direct correction. | reject |
| Blind: root-run service cannot use non-root-owned data for recovery | medium: the data path check accepts this configuration, but `startControl` creates a root-owned directory which `safeControlPath` rejects against the data owner's UID. | bad_spec |
| Edge: root-run service recovery unavailable for non-root-owned data | medium: independently confirms the conflicting ownership checks. | bad_spec |
| Edge: attacker-controlled data path can impersonate the service to root CLI | medium: a root caller may use a symlink resolving to a non-root-owned data directory, and the CLI trusts a socket peer matching that directory owner without proving it is the running service. | bad_spec |
| Blind: a stalled local client delays another request beyond its timeout | medium: the single accept loop handles connections serially; the later client's deadline starts before the server begins handling it. The outcome after a lost response needs to be stated honestly. | bad_spec |
| Blind: listener failure is not surfaced | medium: any `AcceptUnix` error exits the worker silently and leaves recovery unavailable while the service continues. | bad_spec |
| Blind: long Unix socket paths make recovery unavailable | low: this is already an explicit fail-safe availability path; document the platform limit without changing ordinary service startup. | patch |
| Blind: separate-UID socket access is not integration-tested | maybe-false (medium if actual isolation fails): UID decision and same-user socket exchange are tested, but this environment cannot run a second UID; a separate-UID integration test would settle it. | defer |
| Blind: README overstates when recovery-unavailable warnings are logged | low: only startup errors are currently logged; clarify the text or log later listener errors. | patch |
| Verification: actual `serve` limiter wiring lacks a test | medium: the integration test constructs the handler and control using the same limiter itself, so incorrect wiring in `serve` could pass. | patch |
| Verification: unavailable control path at server startup is untested | medium: direct `startControl` failure tests do not verify that `serve` remains healthy and warns. | patch |
| Blind iteration 2: request read and dispatch get separate time budgets | medium: a request arriving near the read deadline can enter a fresh five-second dispatch after the caller times out, allowing a materially delayed unlock. | bad_spec |
| Blind iteration 2: incomplete response omits unknown-outcome warning | medium: a sent request followed by valid JSON without success or an error is labeled invalid even though the action may have completed. | bad_spec |
| Blind iteration 2: unknown account and audit failure share an error | low: both fail safely and identify an account lookup or audit failure; distinguishing them needs extra branches and is not required for routine successful recovery. | reject |
| Blind iteration 2: audit inspection procedure is absent | medium: instructions ask an operator to inspect an audit entry but do not explain how to find it. | bad_spec |
| Blind iteration 2: audit entry cannot be matched to a specific uncertain attempt | medium: the client never receives the server-generated command ID, so repeated/concurrent attempts cannot reliably be distinguished. | bad_spec |
| Blind iteration 2: no different-UID peer integration test | carried maybe-false (medium if actual isolation fails): UID decisions and same-user socket operation run; true separate-UID integration requires a suitable test environment. | defer |
| Blind iteration 2: no different-UID substitute-server integration test | maybe-false (medium if identity checks fail): unsafe ownership and peer checks exist, but independent real-UID proof needs a suitable environment. | defer |
| Blind iteration 2: saturation test uses a 100 ms sleep | medium: admission depends on scheduling, so an overloaded runner may test before all slots are occupied. | bad_spec |
| Edge iteration 2: other Unix platforms do not compile | carried low: FreeBSD is not a documented build target; adding platform support is more than a direct correction. | reject |
| Verification iteration 2: prior failures combined with an in-flight reservation are untested | medium: existing assertions test each state separately and would miss retaining pre-unlock failures when the entry has active reservations. | bad_spec |
| Blind iteration 3: other Unix platforms do not compile | carried low: FreeBSD is not a documented build target; adding platform support is more than a direct correction. | reject |
| Blind iteration 3: root service cannot create control under a hardened unit | low: the supplied unit runs as the non-root service account, so this requires an independently customized root service and unit configuration. | reject |
| Blind iteration 3: audit does not distinguish root and service account UID | low: the audit identifies the local recovery and target account; service-account operation is shared among local administrators and UID alone does not identify the human. Adding actor fields is more than a direct correction. | reject |
| Blind iteration 3: deliberate reuse of a request ID can produce duplicate audit rows | low: the CLI generates a fresh UUIDv7 for every invocation; a custom authorized local client must intentionally reuse the ID. A new deduplication mechanism adds complexity for an unlikely situation. | reject |
| Blind iteration 3: README shows service-account audit command for root services | low: the prose specifies root for a root-run service, but the example should show both commands explicitly. | patch |
| Blind iteration 3: account and audit failures are combined | carried low: both fail safely and identify an account lookup or audit failure; distinguishing them needs extra branches and is not required for routine successful recovery. | reject |
| Blind iteration 3: no different-UID peer integration test | carried maybe-false (medium if actual isolation fails): a suitable separate-UID environment is needed to prove it. | defer |
| Blind iteration 3: no different-UID substitute-server integration test | carried maybe-false (medium if identity checks fail): a suitable separate-UID environment is needed to prove it. | defer |
| Blind iteration 3: README lacks detailed path-permission recovery steps | low: startup logs identify the rejected path and the supplied deployment uses a correctly owned data directory; a detailed remediation guide adds scope for an uncommon local misconfiguration. | reject |
| Edge iteration 3: other Unix platforms do not compile | carried low: FreeBSD is not a documented build target; additional implementation is more than a direct correction. | reject |
| Verification iteration 3: separate root-run instances are not tested together | medium: the socket name is derived from the data path and existing tests only start one root service, so a collision regression could direct recovery to the wrong instance. | patch |
